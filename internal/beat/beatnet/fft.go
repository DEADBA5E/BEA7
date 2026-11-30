package beatnet

import (
	_ "embed"
	"encoding/binary"
	"fmt"
	"math"
)

//go:embed data/ducc_roots.bin
var duccRootsRaw []byte

type cpx struct{ i, r float32 }

func duccRoots(n int) []cpx {
	off := 0
	for m := 1024; m < n; m <<= 1 {
		off += m * 8
	}
	if n < 1024 || n > 4096 || n&(n-1) != 0 {
		panic(fmt.Sprintf("beatnet: no DUCC roots for N=%d", n))
	}
	out := make([]cpx, n)
	for k := range out {
		out[k].r = math.Float32frombits(binary.LittleEndian.Uint32(duccRootsRaw[off+8*k:]))
		out[k].i = math.Float32frombits(binary.LittleEndian.Uint32(duccRootsRaw[off+8*k+4:]))
	}
	return out
}

type rpass struct {
	ido, ip, l1 int
	wa          []float32
}

type rfftPlan struct {
	n      int
	passes []rpass
}

func rfactorize(n int) []int {
	var f []int
	for n&3 == 0 {
		f = append(f, 4)
		n >>= 2
	}
	if n&1 == 0 {
		n >>= 1
		f = append(f, 2)
		f[0], f[len(f)-1] = f[len(f)-1], f[0]
	}
	if n != 1 {
		panic("beatnet: only 2^k FFT sizes are supported")
	}
	return f
}

func newRFFT(n int) *rfftPlan {
	roots := duccRoots(n)
	p := &rfftPlan{n: n}
	l1 := 1
	for _, ip := range rfactorize(n) {
		ido := n / (ip * l1)
		wa := make([]float32, (ip-1)*(ido-1))
		for j := 1; j < ip; j++ {
			for i := 1; i <= (ido-1)/2; i++ {
				v := roots[j*l1*i]
				wa[(j-1)*(ido-1)+2*i-2] = v.r
				wa[(j-1)*(ido-1)+2*i-1] = v.i
			}
		}
		p.passes = append(p.passes, rpass{ido: ido, ip: ip, l1: l1, wa: wa})
		l1 *= ip
	}
	return p
}

func (p *rfftPlan) forward(x, buf []float32) []float32 {
	p1, p2 := x, buf
	for k := len(p.passes) - 1; k >= 0; k-- {
		ps := &p.passes[k]
		switch ps.ip {
		case 4:
			radf4(ps.l1, ps.ido, ps.wa, p1, p2)
		case 2:
			radf2(ps.l1, ps.ido, ps.wa, p1, p2)
		}
		p1, p2 = p2, p1
	}
	return p1
}

// ! DUCC0 pocketfft_r<float> as clang compiled it (-ffp-contract=fast): MULPM fuses one product,
// ! a = fma(c, e, round(d*f)), b = fma(c, f, -round(d*e)). doc/spec/12-model-numerics.md §3.
func mulpm(c, d, e, f float32) (a, b float32) {
	return fmaz(c, e, mulz(d, f)), fmaz(c, f, -mulz(d, e))
}

func radf4(l1, ido int, wa []float32, cc, ch []float32) {
	const hsqt2 = float32(0.707106781186547524400844362104849)
	CC := func(a, b, c int) float32 { return cc[a+ido*(b+l1*c)] }
	CH := func(a, b, c int) *float32 { return &ch[a+ido*(b+4*c)] }
	WA := func(x, i int) float32 { return wa[i+x*(ido-1)] }
	for k := 0; k < l1; k++ {
		tr1 := addz(CC(0, k, 3), CC(0, k, 1))
		*CH(0, 2, k) = subz(CC(0, k, 3), CC(0, k, 1))
		tr2 := addz(CC(0, k, 0), CC(0, k, 2))
		*CH(ido-1, 1, k) = subz(CC(0, k, 0), CC(0, k, 2))
		*CH(0, 0, k) = addz(tr2, tr1)
		*CH(ido-1, 3, k) = subz(tr2, tr1)
	}
	if ido&1 == 0 {
		for k := 0; k < l1; k++ {
			s := addz(CC(ido-1, k, 1), CC(ido-1, k, 3))
			d := subz(CC(ido-1, k, 1), CC(ido-1, k, 3))
			c0, c2 := CC(ido-1, k, 0), CC(ido-1, k, 2)
			// ! hsqt2*(x±y) is fused into both of its PM uses.
			*CH(ido-1, 0, k) = fmaz(d, hsqt2, c0)
			*CH(ido-1, 2, k) = fmaz(d, -hsqt2, c0)
			*CH(0, 3, k) = fmaz(s, -hsqt2, c2)
			*CH(0, 1, k) = fmaz(s, -hsqt2, -c2)
		}
	}
	if ido <= 2 {
		return
	}
	for k := 0; k < l1; k++ {
		for i := 2; i < ido; i += 2 {
			ic := ido - i
			cr2, ci2 := mulpm(WA(0, i-2), WA(0, i-1), CC(i-1, k, 1), CC(i, k, 1))
			cr3, ci3 := mulpm(WA(1, i-2), WA(1, i-1), CC(i-1, k, 2), CC(i, k, 2))
			cr4, ci4 := mulpm(WA(2, i-2), WA(2, i-1), CC(i-1, k, 3), CC(i, k, 3))
			tr1, tr4 := addz(cr4, cr2), subz(cr4, cr2)
			ti1, ti4 := addz(ci2, ci4), subz(ci2, ci4)
			tr2, tr3 := addz(CC(i-1, k, 0), cr3), subz(CC(i-1, k, 0), cr3)
			ti2, ti3 := addz(CC(i, k, 0), ci3), subz(CC(i, k, 0), ci3)
			*CH(i-1, 0, k), *CH(ic-1, 3, k) = addz(tr2, tr1), subz(tr2, tr1)
			*CH(i, 0, k), *CH(ic, 3, k) = addz(ti1, ti2), subz(ti1, ti2)
			*CH(i-1, 2, k), *CH(ic-1, 1, k) = addz(tr3, ti4), subz(tr3, ti4)
			*CH(i, 2, k), *CH(ic, 1, k) = addz(tr4, ti3), subz(tr4, ti3)
		}
	}
}

func radf2(l1, ido int, wa []float32, cc, ch []float32) {
	CC := func(a, b, c int) float32 { return cc[a+ido*(b+l1*c)] }
	CH := func(a, b, c int) *float32 { return &ch[a+ido*(b+2*c)] }
	for k := 0; k < l1; k++ {
		*CH(0, 0, k) = addz(CC(0, k, 0), CC(0, k, 1))
		*CH(ido-1, 1, k) = subz(CC(0, k, 0), CC(0, k, 1))
	}
	if ido&1 == 0 {
		for k := 0; k < l1; k++ {
			*CH(0, 1, k) = -CC(ido-1, k, 1)
			*CH(ido-1, 0, k) = CC(ido-1, k, 0)
		}
	}
	if ido <= 2 {
		return
	}
	for k := 0; k < l1; k++ {
		for i := 2; i < ido; i += 2 {
			ic := ido - i
			tr2, ti2 := mulpm(wa[i-2], wa[i-1], CC(i-1, k, 1), CC(i, k, 1))
			*CH(i-1, 0, k), *CH(ic-1, 1, k) = addz(CC(i-1, k, 0), tr2), subz(CC(i-1, k, 0), tr2)
			*CH(i, 0, k), *CH(ic, 1, k) = addz(ti2, CC(i, k, 0)), subz(ti2, CC(i, k, 0))
		}
	}
}
