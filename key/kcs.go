package key

import "github.com/DEADBA5E/DEADBEA7/fp"

type kcsKernels struct {
	A, B, C, D []float32
	hop        int
}

func newKcsKernels() *kcsKernels {
	const n = 1500000
	return &kcsKernels{A: make([]float32, n), B: make([]float32, n), C: make([]float32, n), D: make([]float32, n), hop: 2048}
}

// ! getKey's four KeyCodeScale buffers: A sin kernels, B cos kernels, C window lengths, D scales
func (st *kcsKernels) build(sr8 float32, pitch float32) {
	var Fq [73]float32
	for i := 0; i < 72; i++ {
		Fq[i] = mul(f32bits(exp2fTab[i]), mul(pitch, f32bits(0x3d800000)))
	}
	Fq[72] = mul(pitch, 4)
	two := add(sr8, sr8)
	isr := div(1, sr8)
	s0 := div(two, sub(Fq[1], Fq[0]))
	st.C[0] = truncF(s0)
	N0 := int(trunc32(st.C[0]))
	sz := N0
	if sz < 1 {
		sz = 1
	}
	t := make([]float32, sz)
	win := make([]float32, sz)
	hanning(int(trunc32(s0)), win)
	w := mul(Fq[0], f32bits(twoPiF))
	for i := 0; i < N0; i++ {
		t[i] = mul(float32(i+1), isr)
		s, c := fp.Sincosf(mul(t[i], w))
		st.B[i] = mul(win[i], c)
		st.A[i] = mul(win[i], s)
	}
	st.D[0] = 1
	for j := 1; j < 72; j++ {
		v := div(two, sub(Fq[j+1], Fq[j]))
		st.C[j] = truncF(v)
		if nv := int(trunc32(v)); nv > len(win) {
			win = make([]float32, nv)
		}
		hanning(int(trunc32(v)), win)
		Nj := int(trunc32(st.C[j]))
		if Nj >= 1 {
			w := mul(Fq[j], f32bits(twoPiF))
			off := int(trunc32(mul(st.C[0], float32(j))))
			for i := 0; i < Nj; i++ {
				s, c := fp.Sincosf(mul(t[i], w))
				st.B[off+i] = mul(c, win[i])
				st.A[off+i] = mul(s, win[i])
			}
		}
		st.D[j] = div(st.C[0], st.C[j])
	}
}

func truncF(x float32) float32 {
	if x != x {
		return x
	}
	return float32(int64Trunc(float64(x)))
}

func int64Trunc(x float64) float64 {
	if x >= 0x1p23 || x <= -0x1p23 {
		return x
	}
	return float64(int64(x))
}

func kcsHop(n int, sr8 float32, seg int) int {
	const dec = 8
	hop := 2048
	if mul(sr8, 30) > float32(n) {
		if seg != 1 {
			hop = 2048 / dec
		} else if trunc32(sr8) == 4000 {
			hop = 512
		}
	} else if trunc32(sr8) == 4000 {
		hop = 1024
	}
	return hop
}

var octW = [6]float32{f32bits(0x3f266666), 0.5, 1, 1, 1, 1}

func (st *kcsKernels) chroma(in []float32, sr int, sr8 float32, hop int) (ch [12]float32, X2 []float32, nfr int) {
	n := len(in)
	C0 := st.C[0]
	nfr = int(trunc32(div(sub(float32(n), C0), float32(hop))))
	sz := nfr
	if sz < 0 {
		sz = 0
	}
	X := make([]float32, 72*sz)
	var gmax float32
	if nfr >= 1 {
		half0 := int(trunc32(mul(C0, 0.5)))
		parallel(nfr, func(f0, f1 int) {
			for f := f0; f < f1; f++ {
				base := f*hop + half0
				off := 0
				for j := 0; j < 72; j++ {
					var c, s float32
					Cj := st.C[j]
					hj := int(trunc32(mul(Cj, 0.5)))
					if !(base-hj < 0) {
						if L := int(trunc32(Cj)); L >= 1 {
							c, s = dot16x2(st.B[off:], st.A[off:], in[base-hj:], L)
						}
					}
					X[j*nfr+f] = mul(sqrt32(fma32(c, c, mul(s, s))), st.D[j])
					off = int(trunc32(add(C0, float32(off))))
				}
			}
		})
		for f := 0; f < nfr; f++ {
			for j := 0; j < 72; j++ {
				gmax = fmaxnm(gmax, X[j*nfr+f])
			}
		}
	}
	X2 = append([]float32(nil), X...)
	if abs32(gmax) >= f32bits(0x34000000) && nfr >= 1 {
		inv := div(1, gmax)
		for i := range X {
			X[i] = mul(X[i], inv)
		}
	}
	t := f32bits(lpf1Tab[lpfKey{div: hop, sr: sr}])
	p := add(t, 1)
	b0 := div(t, p)
	b1 := b0
	a1 := div(add(t, -1), p)
	tmp := make([]float32, sz)
	for j := 0; j < 72; j++ {
		row := X[j*sz : j*sz+sz]
		copy(tmp, row)
		var w float32
		for f := 0; f < nfr; f++ {
			pw := w
			m1 := mul(b1, pw)
			w = fma32(-a1, pw, tmp[f])
			row[f] = fma32(w, b0, m1)
		}
	}
	ch = octaveSum(X, sz, 0, nfr)
	return ch, X2, nfr
}

func octaveSum(X []float32, nfr, start, L int) (ch [12]float32) {
	for p := 0; p < 12; p++ {
		var o [6]float32
		for k := 0; k < 6; k++ {
			row := X[(p+12*k)*nfr+start:]
			var s float32
			f := 0
			if L >= 4 {
				var l [4]float32
				nb := L &^ 3
				for ; f < nb; f += 4 {
					for q := 0; q < 4; q++ {
						l[q] = add(l[q], row[f+q])
					}
				}
				s = add(add(l[0], l[1]), add(l[2], l[3]))
			}
			for ; f < L; f++ {
				s = add(s, row[f])
			}
			o[k] = s
		}
		c := mul(o[0], octW[0])
		for k := 1; k < 6; k++ {
			c = fma32(o[k], octW[k], c)
		}
		ch[p] = mul(c, c)
	}
	return
}

func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}
