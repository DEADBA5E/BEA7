package phrase

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

type peaksOut struct {
	locs   []int
	pks    []float64
	proms  []float64
	widths []float64
}

func findpeaksEx(y []float64) peaksOut {
	n := len(y)
	zero := peaksOut{locs: []int{0}, pks: []float64{0}, proms: []float64{0}, widths: []float64{0}}
	if n < 2 {
		return zero
	}
	var locs []int
	var pks []float64
	prev := 0
	for i := 0; i < n-1; i++ {
		dd := y[i] - y[i+1]
		s := 0
		if dd < 0 {
			s = 1
		} else {
			if dd > 0 {
				s = 2
			}
			if prev == 1 {
				locs = append(locs, i+1)
				pks = append(pks, y[i])
			}
		}
		prev = s
	}
	c := len(locs)
	if c == 0 {
		return zero
	}
	proms := make([]float64, c)
	widths := make([]float64, c)
	w28, w25 := 0, 0
	minR := func(a, b int) float64 {
		m := y[a]
		for _, v := range y[a+1 : b] {
			if v < m {
				m = v
			}
		}
		return m
	}
	for k := 0; k < c; k++ {
		v, L := pks[k], locs[k]
		for j := L - 1; j >= 0; j-- {
			if v < y[j] {
				w28 = j + 1
				break
			}
			if j == 0 {
				w28 = 1
			}
		}
		lmin := minR(w28-1, L)
		if L <= n {
			for j := L - 1; j < n; j++ {
				if v < y[j] {
					w25 = j + 1
					break
				}
				if j == n-1 {
					w25 = n
				}
			}
		}
		rmin := minR(L-1, w25)
		proms[k] = v - fp.Fmaxnm(lmin, rmin)
	}
	for k := 0; k < c; k++ {
		h := fp.FMA(proms[k], -0.5, pks[k])
		L := locs[k]
		for j := L - 1; j >= 0; j-- {
			if h > y[j] {
				w28 = j + 1
				break
			}
			if j == 0 {
				w28 = 1
			}
		}
		if L <= n {
			for j := L - 1; j < n; j++ {
				if h > y[j] {
					w25 = j + 1
					break
				}
				if j == n-1 {
					w25 = n
				}
			}
		}
		yl0, yl1 := y[w28-1], y[w28]
		yr1, yr0 := y[w25-1], y[w25-2]
		r5 := (h - yr0) / (yr1 - yr0)
		w := ((yl0-h)/(yl1-yl0) - float64(w28)) + float64(w25-1)
		widths[k] = w + r5
	}
	return peaksOut{locs: locs, pks: pks, proms: proms, widths: widths}
}

// ! Apple tan(75 Hz·2π / 11025)·11025: the prewarped corner of UtaUmuAnalyze_a's 75 Hz low-pass at 5512.5 Hz.
var utaPrewarp = math.Float64frombits(0x407d786ad68595cb)

func utaumuA(F *matrix) []float64 {
	R, C := F.Rows, F.Cols
	w := utaPrewarp
	f := make2(0, 0, float64(w*w), 1.0, float64(w*sqrt2), float64(w*w), 5512.5)
	Y := make([]float64, R*C)
	P := make([]float64, R*C)
	WP := make([]float64, R*C)
	PR := make([]float64, R*C)
	for r := 0; r < R; r++ {
		f.s1, f.s2 = 0, 0
		yr := Y[r*C : (r+1)*C]
		f.filter2(F.Row(r), yr)
		po := findpeaksEx(yr)
		for k := range po.locs {
			if po.locs[k] < 0x70 {
				continue
			}
			P[r*C+k] = po.pks[k]
			if po.locs[k] != 0 {
				WP[r*C+k] = po.widths[k] / float64(po.locs[k])
			}
			PR[r*C+k] = po.proms[k]
		}
	}
	db := make([]float64, R)
	for r := 0; r < R; r++ {
		s := 0.0
		for i := 0x6F; i < 0x2E7; i++ {
			s = fp.Exp10(Y[r*C+i]*0.05) + s
		}
		db[r] = fp.Log10(s*0.0015822784810126582) * 20.0
	}
	s := 0.0
	for r := 0; r < R; r++ {
		s = fp.Exp10(db[r]*0.05) + s
	}
	var g float64
	if R >= 1 {
		g = fp.Log10(s / float64(R))
	}
	thr := g * 38.8
	out := make([]float64, R)
	for r := 0; r < R; r++ {
		if C == 0 {
			continue
		}
		m := math.Inf(-1)
		for k := 0; k < C; k++ {
			v := 0.0
			i := r*C + k
			if !(P[i] <= thr || WP[i] <= 0.11 || PR[i] <= 10.0) {
				v = P[i]
			}
			if v > m {
				m = v
			}
		}
		out[r] = m
	}
	return out
}
