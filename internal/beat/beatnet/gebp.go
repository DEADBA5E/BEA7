package beatnet

import (
	"math"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

const (
	actualL2    = 1572864
	blockingMR  = 12
	blockingNR  = 4
	eigenL1     = 16 * 1024
	eigenL2     = 512 * 1024
	eigenL3     = 512 * 1024
	gebpMR      = 12
	gebpNR      = 8
	packetFloat = 4
)

type contractPlan struct {
	bk, bm, bn int
	inner      []innerBlock
	k, m, n    int
	threads    int
}

type innerBlock struct {
	bk, bm, bn int
	k0, k1     int
}

type opCost struct{ compute, loaded, stored float64 }

func newCost(l, s, c float64, vectorized bool, packet float64) opCost {
	if vectorized {
		// ! c/4 is rounded on its own, not folded into later adds.
		c = float64(c / packet)
	}
	return opCost{compute: c, loaded: l, stored: s}
}
func (a opCost) add(b opCost) opCost {
	return opCost{compute: a.compute + b.compute, loaded: a.loaded + b.loaded, stored: a.stored + b.stored}
}
func (a opCost) mul(x float64) opCost {
	return opCost{compute: float64(a.compute * x), loaded: float64(a.loaded * x), stored: float64(a.stored * x)}
}

// ! clang contracts the cost sum into fma(c, cc, fma(l, ll, s*ss)).
func totalCost(outputSize float64, c opCost) float64 {
	const kLoad, kStore = 1.0 / 64 * 11, 1.0 / 64 * 11
	t := fp.FMA(1, c.compute, fp.FMA(kLoad, c.loaded, float64(kStore*c.stored)))
	return float64(outputSize * t)
}

func costNumThreads(outputSize float64, c opCost, maxThreads int) int {
	cost := totalCost(outputSize, c)
	threads := (cost-100000)/100000 + 0.9
	if threads > math.MaxInt32 {
		threads = math.MaxInt32
	}
	t := int(threads)
	if t < 1 {
		t = 1
	}
	if maxThreads < t {
		t = maxThreads
	}
	return t
}

func computeBandwidth(shardByCol bool, bm, bn, bk int) float64 {
	a, b := bm, bn
	if shardByCol {
		a, b = bn, bm
	}
	bw := 0.5
	if bk == 1 {
		bw = 4
	} else if a < gebpNR || b < gebpMR {
		bw = 2
	}
	if bw == 0.5 {
		bw = 1
	}
	return bw
}

func shardByCol(m, n, t int) bool {
	if m/t >= gebpNR && (n/t < gebpNR || (n/t < 4*gebpNR && n%(t*gebpNR) != 0 && (m%(t*gebpNR) == 0 || m/n >= 6))) {
		return false
	}
	if n/t < 16*gebpNR && m > n*32 {
		return false
	}
	return true
}

func contractionCost(m, n, bm, bn, bk int, byCol bool) opCost {
	kd := float64(bk)
	cost := newCost(0, 0, float64(kd*computeBandwidth(false, bm, bn, bk)), true, packetFloat)
	cost = cost.add(newCost(0, 4, 0, true, packetFloat))
	lhs := newCost(4, 0, 0, true, packetFloat).mul(kd / float64(n))
	rhs := newCost(4, 0, 0, true, packetFloat).mul(kd / float64(m))
	if byCol {
		lhs.loaded, lhs.stored = 0, 0
	} else {
		rhs.loaded, rhs.stored = 0, 0
	}
	return cost.add(lhs).add(rhs)
}

func numThreadsInnerDim(m, n, k, devThreads int) int {
	cost := newCost(0, 0, float64(float64(computeBandwidth(true, m, n, k)*float64(m))*float64(n)), true, packetFloat)
	cost = cost.add(newCost(0, 4, 0, true, packetFloat))
	rhs := newCost(4, 0, 0, true, packetFloat).mul(float64(n))
	cost = cost.add(rhs)
	par := totalCost(float64(k), cost)
	red := totalCost(float64(m*n), newCost(2, 1, 1, true, packetFloat))
	best, minCost := 1, par
	for nt := 2; nt <= devThreads; nt += 2 {
		// ! clang contracts kFixed + nt*(red+kPerThread).
		seq := fp.FMA(float64(nt), red+3000, 100000)
		pc := par/float64(nt) + seq
		if pc < minCost {
			best, minCost = nt, pc
		}
	}
	return best
}

func shardByInnerDim(m, n, k, t, tk int) bool {
	bufsize := m * n * 4
	if n == 1 || tk < 2 || tk < t || bufsize > eigenL3/tk || k/tk < 2*gebpNR {
		return false
	}
	return max(m, n)/t < gebpNR || (k/tk > 8*gebpNR && (min(m, n) < 2*gebpNR || tk > t))
}

// ! evaluateProductBlockingSizesHeuristic with the generic gebp_traits (nr=4) TF's kernel was
// ! compiled with, not the NEON ones (nr=8) the micro-kernel uses.
func blockingSizes(k, m, n, t int) (int, int, int) {
	const mr, nr = blockingMR, blockingNR
	l1, l2, l3 := eigenL1, eigenL2, eigenL3
	if t > 1 {
		kdiv := 1 * (mr*4 + nr*4)
		ksub := mr * nr * 4
		const kr = 8
		kCache := max(kr, min((l1-ksub)/kdiv, 320))
		if kCache < k {
			k = kCache - kCache%kr
		}
		nCache := (l2 - l1) / (nr * 4 * k)
		nPer := (n + t - 1) / t
		if nCache <= nPer {
			n = nCache - nCache%nr
		} else {
			n = min(n, (nPer+nr-1)-((nPer+nr-1)%nr))
		}
		if l3 > l2 {
			mCache := (l3 - l2) / (4 * k * t)
			mPer := (m + t - 1) / t
			if mCache < mPer && mCache >= mr {
				m = mCache - mCache%mr
			} else {
				m = min(m, (mPer+mr-1)-((mPer+mr-1)%mr))
			}
		}
		return k, m, n
	}
	if max(k, max(m, n)) < 48 {
		return k, m, n
	}
	const kPeeling = 8
	kDiv := 1 * (mr*4 + nr*4)
	kSub := mr * nr * 4
	maxKc := max(((l1-kSub)/kDiv)&^(kPeeling-1), 1)
	oldK := k
	if k > maxKc {
		if k%maxKc == 0 {
			k = maxKc
		} else {
			k = maxKc - kPeeling*((maxKc-1-(k%maxKc))/(kPeeling*(k/maxKc+1)))
		}
	}
	var maxNc int
	lhsBytes := m * k * 4
	remL1 := l1 - kSub - lhsBytes
	if remL1 >= nr*4*k {
		maxNc = remL1 / (k * 4)
	} else {
		maxNc = (3 * actualL2) / (2 * 2 * maxKc * 4)
	}
	nc := min(actualL2/(2*k*4), maxNc) &^ (nr - 1)
	if n > nc {
		if n%nc == 0 {
			n = nc
		} else {
			n = nc - nr*((nc-(n%nc))/(nr*(n/nc+1)))
		}
	} else if oldK == k {
		problem := k * n * 4
		actualLm := actualL2
		maxMc := m
		if problem <= 1024 {
			actualLm = l1
		} else if l3 != 0 && problem <= 32768 {
			actualLm = l2
			maxMc = min(576, maxMc)
		}
		mc := min(actualLm/(3*k*4), maxMc)
		if mc > mr {
			mc -= mc % mr
		} else if mc == 0 {
			return k, m, n
		}
		if m%mc == 0 {
			m = mc
		} else {
			m = mc - mr*((mc-(m%mc))/(mr*(m/mc+1)))
		}
	}
	return k, m, n
}

func planContraction(m, n, k, devThreads int) (contractPlan, error) {
	p := contractPlan{k: k, m: m, n: n}
	if n < 2 {
		return p, errors.New("beatnet: matrix-vector contraction (1 frame) not modelled")
	}
	byCol := shardByCol(m, n, 2)
	var bm, bn, bk int
	if byCol {
		bk, bm, bn = blockingSizes(k, m, n, 2)
	} else {
		bk, bn, bm = blockingSizes(k, n, m, 2)
	}
	t := costNumThreads(float64(n)*float64(m), contractionCost(m, n, bm, bn, bk, byCol), devThreads)
	tk := numThreadsInnerDim(m, n, k, devThreads)
	if shardByInnerDim(m, n, k, t, tk) {
		p.threads = tk
		bs := innerBlockSize(k, tk)
		nb := (k + bs - 1) / bs
		for b := 0; b < nb; b++ {
			ib := innerBlock{k0: b * bs, k1: min(k, (b+1)*bs)}
			ib.bk, ib.bm, ib.bn = blockingSizes(ib.k1-ib.k0, m, n, nb)
			p.inner = append(p.inner, ib)
		}
		return p, nil
	}
	p.threads = t
	if t == 1 {
		p.bk, p.bm, p.bn = blockingSizes(k, m, n, 1)
		return p, nil
	}
	if shardByCol(m, n, t) {
		p.bk, p.bm, p.bn = blockingSizes(k, m, n, t)
	} else {
		p.bk, p.bn, p.bm = blockingSizes(k, n, m, t)
	}
	return p, nil
}

func innerBlockSize(k, threads int) int {
	target := ((k+threads-1)/threads + 7) / 8 * 8
	return min(k, max(12*packetFloat, target))
}

const (
	accSeq = iota
	accUnf
	accCD
	accTree4
)

func gebpPath(ii, rows, jj, cols int) int {
	const lp = 4
	mc3 := rows / (3 * lp) * (3 * lp)
	mc2 := mc3 + (rows-mc3)/(2*lp)*(2*lp)
	mc1 := mc2 + (rows-mc2)/lp*lp
	mcHalf := mc1 + (rows-mc1)/2*2
	c8 := cols / 8 * 8
	c4 := cols / 4 * 4
	switch {
	case ii < mc2:
		return accSeq
	case ii < mcHalf:
		if jj >= c8 && jj < c4 {
			return accCD
		}
		return accSeq
	default:
		if jj >= c8 && jj < c4 {
			return accTree4
		}
		return accUnf
	}
}

func blockSum(path int, ks []int32, ws []float32, a []float32, k0, depth int) float32 {
	switch path {
	case accSeq:
		var c float32
		for t, k := range ks {
			c = fmaz(a[k], ws[t], c)
		}
		return c
	case accUnf:
		var c float32
		for t, k := range ks {
			c = addz(c, mulz(a[k], ws[t]))
		}
		return c
	case accCD:
		peeled := depth &^ 7
		var c, d float32
		t := 0
		for ; t < len(ks) && int(ks[t])-k0 < peeled; t++ {
			if (int(ks[t])-k0)&1 == 0 {
				c = fmaz(a[ks[t]], ws[t], c)
			} else {
				d = fmaz(a[ks[t]], ws[t], d)
			}
		}
		c = addz(c, d)
		for ; t < len(ks); t++ {
			c = fmaz(a[ks[t]], ws[t], c)
		}
		return c
	default:
		end4 := depth / 4 * 4
		var c [4]float32
		t := 0
		for ; t < len(ks) && int(ks[t])-k0 < end4; t++ {
			r := (int(ks[t]) - k0) & 3
			c[r] = fmaz(a[ks[t]], ws[t], c[r])
		}
		s := addz(addz(c[0], c[1]), addz(c[2], c[3]))
		for ; t < len(ks); t++ {
			s = fmaz(a[ks[t]], ws[t], s)
		}
		return s
	}
}

// ! Skipping zero weights is exact for finite data: every accumulator starts at +0.
type sparseRow struct {
	ks []int32
	ws []float32
}

func sparseRows(w []float32, k, m int, dense bool) []sparseRow {
	rows := make([]sparseRow, m)
	for i := 0; i < m; i++ {
		for kk := 0; kk < k; kk++ {
			if v := w[kk*m+i]; v != 0 || dense {
				rows[i].ks = append(rows[i].ks, int32(kk))
				rows[i].ws = append(rows[i].ws, v)
			}
		}
	}
	return rows
}

func (p *contractPlan) contractCol(rows []sparseRow, a []float32, j int, out []float32) {
	if p.inner != nil {
		p.contractInner(rows, a, j, out)
		return
	}
	for i := 0; i < p.m; i++ {
		out[i] = gebpElem(rows[i], a, i, j, 0, p.k, p.m, p.n, p.bm, p.bn, p.bk)
	}
}

func gebpElem(r sparseRow, a []float32, i, j, k0, k1, m, n, bm, bn, bk int) float32 {
	nb := j / bn
	jj := j - nb*bn
	cols := min(bn, n-nb*bn)
	mb := i / bm
	ii := i - mb*bm
	path := gebpPath(ii, min(bm, m-mb*bm), jj, cols)
	ks, ws := r.ks, r.ws
	for len(ks) > 0 && int(ks[0]) < k0 {
		ks, ws = ks[1:], ws[1:]
	}
	var res float32
	for c0 := k0; c0 < k1 && len(ks) > 0; c0 += bk {
		depth := min(bk, k1-c0)
		t := 0
		for t < len(ks) && int(ks[t]) < c0+depth {
			t++
		}
		if t > 0 {
			res = addz(res, blockSum(path, ks[:t], ws[:t], a, c0, depth))
		}
		ks, ws = ks[t:], ws[t:]
	}
	return res
}

func (p *contractPlan) contractInner(rows []sparseRow, a []float32, j int, out []float32) {
	nb := len(p.inner)
	part := make([]float32, nb)
	ranges := (nb + 3) / 4
	mn := p.m * p.n
	for i := 0; i < p.m; i++ {
		for b, ib := range p.inner {
			part[b] = gebpElem(rows[i], a, i, j, ib.k0, ib.k1, p.m, p.n, ib.bm, ib.bn, ib.bk)
		}
		packet := i+j*p.m < mn-mn%4
		addAll := func(d, s0, s1, s2 float32) float32 {
			if packet {
				return addz(addz(d, s0), addz(s1, s2))
			}
			return addz(d, addz(addz(s0, s1), s2))
		}
		for r := 0; r < ranges; r++ {
			size := 4
			if r+1 == ranges {
				size = nb - 4*r
			}
			d := 4 * r
			if size == 4 {
				part[d] = addAll(part[d], part[d+1], part[d+2], part[d+3])
			} else {
				for q := 1; q < size; q++ {
					part[d] = addz(part[d], part[d+q])
				}
			}
		}
		l := 1
		for ; l+2 < ranges; l += 3 {
			part[0] = addAll(part[0], part[4*l], part[4*(l+1)], part[4*(l+2)])
		}
		for ; l < ranges; l++ {
			part[0] = addz(part[0], part[4*l])
		}
		out[i] = part[0]
	}
}
