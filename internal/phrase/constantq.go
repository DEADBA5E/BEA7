package phrase

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

type ieKernel struct {
	K  [][]float64
	N  [72]int
	h0 int
	w  [72]float64
}

func hanningEx(lm *libm, n int) []float64 {
	w := make([]float64, n)
	if n%2 == 0 {
		if n >= 2 {
			inv := 1.0 / float64(n+1)
			for i := 0; i < n/2; i++ {
				v := fp.FMA(-lm.cos(float64(float64(i+1)*twoPi)*inv), 0.5, 0.5)
				w[i], w[n-1-i] = v, v
			}
		}
		return w
	}
	h := (n + 1) >> 1
	fn := float64(n + 1)
	if n >= 3 {
		inv := 1.0 / fn
		m := h
		if m < 2 {
			m = 2
		}
		for i := 0; i < m-1; i++ {
			v := fp.FMA(-lm.cos(float64(float64(i+1)*twoPi)*inv), 0.5, 0.5)
			w[i], w[n-1-i] = v, v
		}
	}
	w[h-1] = fp.FMA(-lm.cos(float64(float64(h)*twoPi)/fn), 0.5, 0.5)
	return w
}

func buildIEKernel(lm *libm, fs float64) ieKernel {
	var f [73]float64
	f[0] = 27.5
	for k := 1; k < 73; k++ {
		f[k] = float64(lm.exp2(float64(float64(k)*dbits(0x3FB5555555555555))) * 27.5)
	}
	fsx2 := fs + fs
	var ie ieKernel
	ie.N[0] = cvt(fsx2 / (f[1] - f[0]))
	N0 := ie.N[0]
	inv := 1.0 / fs
	t := make([]float64, N0)
	for i := range t {
		t[i] = float64(float64(i+1) * inv)
	}
	K := make([][]float64, 72)
	for r := range K {
		K[r] = make([]float64, 2*N0)
	}
	pairs := N0 &^ 1
	for r := 0; r < 12; r++ {
		fw := float64(f[r] * twoPi)
		for i := 0; i < N0; i++ {
			if i < pairs {
				s, c := lm.sincos(float64(t[i] * fw))
				K[r][2*i], K[r][2*i+1] = c, s
			} else {
				K[r][2*i] = lm.cos(float64(fw * t[i]))
				K[r][2*i+1] = lm.sin(float64(fw * t[i]))
			}
		}
	}
	for r := 12; r < 72; r++ {
		src, dst := K[r-12], K[r]
		for i := 0; i < N0; i++ {
			a, b := src[2*i], src[2*i+1]
			// ! The vector loop squares with FMUL then FMLS, the scalar tail with FMUL then FNMSUB.
			if i < pairs {
				dst[2*i] = fp.FMA(-b, b, float64(a*a))
			} else {
				dst[2*i] = fp.FMA(a, a, -float64(b*b))
			}
			dst[2*i+1] = float64(a * (b + b))
		}
	}
	ie.w[0] = 1
	h := hanningEx(lm, N0)
	for i := 0; i < N0; i++ {
		K[0][2*i] = float64(K[0][2*i] * h[i])
		K[0][2*i+1] = float64(K[0][2*i+1] * h[i])
	}
	for k := 1; k < 72; k++ {
		ie.N[k] = cvt(fsx2 / (f[k+1] - f[k]))
		nk := ie.N[k]
		h := hanningEx(lm, nk)
		for i := 0; i < nk; i++ {
			K[k][2*i] = float64(K[k][2*i] * h[i])
			K[k][2*i+1] = float64(K[k][2*i+1] * h[i])
		}
		ie.w[k] = float64(N0) / float64(nk)
	}
	ie.K = K
	ie.h0 = cvt(float64(N0) * 0.5)
	return ie
}

func (ie *ieKernel) frames(x []float64, nfr int, out [][]float64) {
	for j := 0; j < nfr; j++ {
		for r := 23; r < 72; r++ {
			k := ie.K[r]
			nk := ie.N[r]
			re, im := 0.0, 0.0
			if nk >= 1 {
				hk := cvt(float64(nk) * 0.5)
				xp := x[j*256+ie.h0-hk:]
				i := 0
				if nk >= 8 {
					var ar, ai [8]float64
					m := nk &^ 7
					for ; i < m; i += 8 {
						kk := k[2*i : 2*i+16]
						xx := xp[i : i+8]
						for q := 0; q < 8; q++ {
							ar[q] = fp.FMA(kk[2*q], xx[q], ar[q])
							ai[q] = fp.FMA(kk[2*q+1], xx[q], ai[q])
						}
					}
					re = (((ar[2] + ar[0]) + ar[4]) + ar[6]) + (((ar[3] + ar[1]) + ar[5]) + ar[7])
					im = (((ai[2] + ai[0]) + ai[4]) + ai[6]) + (((ai[3] + ai[1]) + ai[5]) + ai[7])
				}
				for ; i < nk; i++ {
					re = fp.FMA(k[2*i], xp[i], re)
					im = fp.FMA(k[2*i+1], xp[i], im)
				}
			}
			out[r][j] = float64(ie.w[r] * math.Sqrt(fp.FMA(im, im, float64(re*re))))
		}
	}
}

type ieState struct{ carry []float64 }

func introEndFindA(ie *ieKernel, s *ieState, x []float64, firstms, b90, b38 int, bpm, fs float64) ([][]float64, int, int) {
	v := float64(fs*dbits(0x3F70000000000000)) * fp.FMA(float64(firstms), dbits(0x3F50624DD2F1A9FC), float64(float64(b90-1)*60.0)/bpm)
	first := int(fp.Fcvtzs32(math.Ceil(v)))
	buf := x
	if len(s.carry) > 0 {
		buf = append(append(make([]float64, 0, len(s.carry)+len(x)), s.carry...), x...)
	}
	nfr := cvt(float64(len(buf)-ie.N[0]) * dbits(0x3F70000000000000))
	out := make([][]float64, 72)
	n := nfr
	if n < 0 {
		n = 0
	}
	for r := range out {
		out[r] = make([]float64, n)
	}
	ie.frames(buf, n, out)
	if b38 <= 1 {
		lo := nfr * 256
		if lo < 0 {
			lo = 0
		}
		if lo > len(buf) {
			lo = len(buf)
		}
		s.carry = append([]float64(nil), buf[lo:]...)
	}
	return out, nfr, first
}
