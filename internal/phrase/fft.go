package phrase

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

type fftTables struct {
	N        int
	perm     []int
	tab, win []float64
}

func buildFFT(lm *libm, N int) fftTables {
	t := fftTables{N: N, perm: make([]int, N), tab: make([]float64, N+N/4), win: make([]float64, N)}
	st := twoPi / float64(N)
	for i := range t.tab {
		t.tab[i] = lm.sin(float64(float64(i) * st))
	}
	h := float64(float64(N-1) * 0.5)
	wst := 3.141592653589793 / (h + 1.0)
	for i := range t.win {
		t.win[i] = fp.FMA(lm.cos(float64((float64(i)-h)*wst)), 0.5, 0.5)
	}
	j, half := 0, N/2
	for i := 0; i < N; i++ {
		t.perm[i] = j
		m := half
		for m >= 1 && m <= j {
			j -= m
			m /= 2
		}
		j += m
	}
	return t
}

func (t *fftTables) dbFrame(x []float64, re, im, out []float64) {
	N := t.N
	for i := 0; i < N; i++ {
		v := 0.0
		if i < len(x) {
			v = x[i]
		}
		re[i] = float64(v * t.win[i])
		im[i] = 0
	}
	for i := 0; i < N; i++ {
		if k := t.perm[i]; i < k {
			re[i], re[k] = re[k], re[i]
			im[i], im[k] = im[k], im[i]
		}
	}
	q := N / 4
	for h, step := 1, N/2; h < N; h, step = h*2, step/2 {
		for k, tw := 0, 0; k < h; k, tw = k+1, tw+step {
			c, s := t.tab[tw+q], t.tab[tw]
			for jj := k; jj < N; jj += 2 * h {
				qr, qi := re[jj+h], im[jj+h]
				tr := fp.FMA(qr, c, float64(qi*s))
				ti := fp.FMA(qi, c, -float64(qr*s))
				pr, pi := re[jj], im[jj]
				re[jj+h], im[jj+h] = pr-tr, pi-ti
				re[jj], im[jj] = tr+pr, pi+ti
			}
		}
	}
	for i := 0; i < N/2; i++ {
		m := math.Sqrt(fp.FMA(im[i], im[i], float64(re[i]*re[i])))
		if m < 1e-10 {
			out[i] = -200
		} else {
			out[i] = float64(fp.Log10(m) * 20.0)
		}
	}
}

func fftCalc(t *fftTables, x []float64, b90 int, beats []int, cnt int, bpm, fs float64, perBar int) matrix {
	N := t.N
	nx := len(x)
	nbars := sdiv(cnt-b90+1, 4)
	rows := perBar * nbars
	if rows < 0 {
		rows = 0
	}
	out := newMatrix(rows, N/2)
	if cnt-b90+1 < 4 {
		return out
	}
	per := float64(fs*60.0) / bpm
	cp := cvt(per)
	if per-math.Trunc(per) > 0 {
		cp++
	}
	nbuf := N + 1 + 4*cp
	re, im := make([]float64, N), make([]float64, N)
	step := 4 / perBar
	for u := 1; u <= nbars; u++ {
		i0 := (b90 - 1) + 4*(u-1)
		b := beats[i0]
		e := nbuf + b
		if u < nbars {
			e = beats[i0+4]
		}
		e1 := e - 1
		if nx < e1 {
			e1 = nx
		}
		c := e1 - b
		L := nbuf
		if c+1 > L {
			L = c + 1
		}
		buf := make([]float64, L)
		if c >= 0 {
			copy(buf, x[b-1:b+c])
		}
		for j := 0; j < perBar; j++ {
			s := beats[i0+step*j] - b
			t.dbFrame(buf[s:], re, im, out.Row(perBar*(u-1)+j))
		}
	}
	return out
}
