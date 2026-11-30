package key

import "math"

// ! make_sintbl @10118b72c
func makeSintbl(n int, t []float32) {
	n4, n8, n2 := n/4, n/8, n/2
	s0 := f32bits(sinPi512)
	if n != 512 {
		panic("key: make_sintbl only tabulated for n = 512")
	}
	t[n4] = 1
	t[0] = 0
	if n >= 16 {
		tt := mul(s0, s0)
		t4 := mul(tt, 4)
		dc := add(tt, tt)
		d2 := float64(dc)
		ds := c32(sqrtF64(float64((2.0 - d2) * d2)))
		c, s := float32(1), float32(0)
		it := n8
		if it < 2 {
			it = 2
		}
		it--
		for i := 1; i <= it; i++ {
			c = sub(c, dc)
			dc = fma32(c, t4, dc)
			s = add(s, ds)
			ds = fma32(-s, t4, ds)
			t[i] = s
			t[n4-i] = c
		}
	}
	if n+7 >= 15 {
		t[n8] = f32bits(0x3f3504f3)
	}
	if n >= 4 {
		for i := 0; i < n4; i++ {
			t[n2-i] = t[i]
		}
	}
	for i := 0; i < n2+n4; i++ {
		t[i+n2] = -t[i]
	}
}

// ! make_bitrev @10118b8fc
func makeBitrev(n int, br []int) {
	br[0] = 0
	j := 0
	for i := 1; i < n; i++ {
		k := n
		for {
			k /= 2
			if t := j - k; t >= 0 {
				j = t
			} else {
				break
			}
		}
		j += k
		br[i] = j
	}
}

// ! fft_less_normalize @10118b94c
func fftLN(n0 int, x, y, st []float32, br []int) {
	n := n0
	if n < 0 {
		n = -n
	}
	n4 := n >> 2
	if n0 != 0 {
		m := n
		if m < 1 {
			m = 1
		}
		for i := 0; i < m; i++ {
			if j := br[i]; i < j {
				x[i], x[j] = x[j], x[i]
				y[i], y[j] = y[j], y[i]
			}
		}
	}
	for k := 1; k < n; k *= 2 {
		k2 := k * 2
		d := n / k2
		h := 0
		for j := 0; j < k; j, h = j+1, h+d {
			if n <= j {
				continue
			}
			c, s := st[h+n4], st[h]
			for i := j; i < n; i += k2 {
				ik := i + k
				var dx, dy float32
				if n0 >= 0 {
					dx = fma32(x[ik], c, mul(y[ik], s))
					dy = fma32(y[ik], c, -mul(x[ik], s))
				} else {
					dx = fma32(x[ik], c, -mul(s, y[ik]))
					dy = fma32(y[ik], c, mul(s, x[ik]))
				}
				x[ik] = sub(x[i], dx)
				x[i] = add(dx, x[i])
				y[ik] = sub(y[i], dy)
				y[i] = add(y[i], dy)
			}
		}
	}
}

// ! NEON order: 4 accumulators x 4 lanes over blocks of 16, ((a0+a1)+a2)+a3 per lane, (l0+l1)+(l2+l3), scalar tail
func sum16(v []float32) float32 {
	n := len(v)
	var s float32
	j := 0
	if n >= 16 {
		var a [4][4]float32
		nb := n &^ 15
		for ; j < nb; j += 16 {
			for q := 0; q < 4; q++ {
				for l := 0; l < 4; l++ {
					a[q][l] = add(a[q][l], v[j+4*q+l])
				}
			}
		}
		var t [4]float32
		for l := 0; l < 4; l++ {
			t[l] = add(add(add(a[0][l], a[1][l]), a[2][l]), a[3][l])
		}
		s = add(add(t[0], t[1]), add(t[2], t[3]))
	}
	for ; j < n; j++ {
		s = add(s, v[j])
	}
	return s
}

// ! FMLA lanes over blocks of 16 (fma32 inlined: fast path, ties and tiny results via fma32), FMADD tail
func dot16x2(kc, ks, x []float32, n int) (sc, ss float32) {
	kc, ks, x = kc[:n], ks[:n], x[:n]
	var c, s float32
	j := 0
	if n >= 16 {
		var a, b [16]float32
		nb := n &^ 15
		for ; j < nb; j += 16 {
			k1, k2, xx := kc[j:j+16], ks[j:j+16], x[j:j+16]
			for l := 0; l < 16; l++ {
				xv := float64(xx[l])
				p := float64(float64(k1[l])*xv) + float64(a[l])
				if u := math.Float64bits(p); u&0x1fffffff != 0x10000000 && u&0x7fffffffffffffff >= fltMinBits {
					a[l] = float32(p)
				} else {
					a[l] = fma32(k1[l], xx[l], a[l])
				}
				q := float64(float64(k2[l])*xv) + float64(b[l])
				if u := math.Float64bits(q); u&0x1fffffff != 0x10000000 && u&0x7fffffffffffffff >= fltMinBits {
					b[l] = float32(q)
				} else {
					b[l] = fma32(k2[l], xx[l], b[l])
				}
			}
		}
		var t, u [4]float32
		for l := 0; l < 4; l++ {
			t[l] = add(add(add(a[l], a[4+l]), a[8+l]), a[12+l])
			u[l] = add(add(add(b[l], b[4+l]), b[8+l]), b[12+l])
		}
		c = add(add(t[0], t[1]), add(t[2], t[3]))
		s = add(add(u[0], u[1]), add(u[2], u[3]))
	}
	for ; j < n; j++ {
		c = fma32(kc[j], x[j], c)
		s = fma32(ks[j], x[j], s)
	}
	return c, s
}

// ! BeatAnalyzer_2_0::CutBeats @10118947c (dec 8, mode 1)
func CutBeats(out, in []float32, sr int) {
	const dec = 8
	n := len(in)
	sr8 := mul(float32(sr), 0.125)
	N := 4096 / dec
	hn := N / 2
	hop0 := 1024
	if mul(sr8, 30) > float32(n) {
		hop0 = 512
	}
	hop := hop0 / dec
	nfr := (n - N) / hop
	for i := range out[:n] {
		out[i] = 0
	}
	if nfr < 0 {
		nfr = 0
	}
	lo, hi := make([]int, hn), make([]int, hn)
	wg := make([]float32, hn)
	for k := 0; k < hn; k++ {
		fk := float32(k)
		l := int(trunc32(mul(fk, f32bits(0x3f350565))))
		h := int(trunc32(mul(fk, f32bits(0x3fb50481))))
		if !(hn > h) {
			h = hn - 1
		}
		lo[k], hi[k] = l, h
		num := f32bits(log10fTab[k])
		if h-l == 0 {
			wg[k] = num
		} else {
			wg[k] = div(num, float32(h-l))
		}
	}
	win := make([]float32, N)
	hanning(N, win)
	st := make([]float32, N+N/4)
	br := make([]int, N)
	makeSintbl(N, st)
	makeBitrev(N, br)
	mag := make([]float32, nfr*hn+1)
	ps := make([]float32, nfr*hn+1)
	pc := make([]float32, nfr*hn+1)
	K := hn
	if K < 5 {
		K = 5
	}
	parallel(nfr, func(f0, f1 int) {
		re, im, bs := make([]float32, N), make([]float32, N), make([]float32, hn)
		for f := f0; f < f1; f++ {
			pos := f * hop
			for i := 0; i < N; i++ {
				re[i] = mul(win[i], in[pos+i])
				im[i] = 0
			}
			fftLN(N, re, im, st, br)
			m, s1, c1 := mag[f*hn:], ps[f*hn:], pc[f*hn:]
			for k := 0; k < hn; k++ {
				m[k] = sqrt32(fma32(im[k], im[k], mul(re[k], re[k])))
			}
			for k := 0; k < hn; k++ {
				r := re[k]
				q, d := float32(0), float32(1)
				if !(r <= f32bits(0x34000000) && r >= f32bits(0xb4000000)) {
					q = div(im[k], r)
					d = sqrt32(fma32(q, q, 1))
				}
				if r < 0 {
					s1[k] = div(-q, d)
					c1[k] = div(-1, d)
				} else {
					s1[k] = div(q, d)
					c1[k] = div(1, d)
				}
			}
			if N > 9 {
				for k := 4; k < K; k++ {
					bs[k] = 0
					if hi[k] >= lo[k] {
						bs[k] = sum16(m[lo[k] : hi[k]+1])
					}
				}
				for k := 4; k < K; k++ {
					if m[k] < mul(wg[k], bs[k]) {
						m[k] = 0
					}
				}
			}
		}
	})
	b := f32bits(lpf0Tab[lpfKey{div: N / hop, sr: sr}])
	a := sub(1, b)
	tmp, flt := make([]float32, nfr+1), make([]float32, nfr+1)
	for bin := 0; bin < 20; bin++ {
		for f := 0; f < nfr; f++ {
			tmp[f] = mag[f*hn+bin]
		}
		var y float32
		for f := 0; f < nfr; f++ {
			v := fma32(tmp[f], a, y)
			y = mul(v, b)
			flt[f] = v
		}
		for f := 0; f < nfr; f++ {
			if mag[f*hn+bin] > flt[f] {
				mag[f*hn+bin] = flt[f]
			}
		}
	}
	NN := mul(float32(N), float32(N))
	inv := div(1, NN)
	sc := mul(float32(hop), f32bits(0x402aaaab))
	const chunk = 1024
	frames := make([]float32, min(nfr, chunk)*N)
	for c0 := 0; c0 < nfr; c0 += chunk {
		cEnd := min(c0+chunk, nfr)
		parallel(cEnd-c0, func(f0, f1 int) {
			r2, i2 := make([]float32, N+1), make([]float32, N+1)
			for f := c0 + f0; f < c0+f1; f++ {
				clear(r2)
				clear(i2)
				m, s1, c1 := mag[f*hn:], ps[f*hn:], pc[f*hn:]
				for k := 0; k < hn; k++ {
					rr, ii := mul(c1[k], m[k]), mul(s1[k], m[k])
					r2[k], i2[k] = rr, ii
					r2[N-k], i2[N-k] = rr, -mul(s1[k], m[k])
				}
				fftLN(-N, r2, i2, st, br)
				fr := frames[(f-c0)*N:]
				for i := 0; i < N; i++ {
					fr[i] = mul(mul(sc, r2[i]), win[i])
				}
			}
		})
		for f := c0; f < cEnd; f++ {
			o, fr := out[f*hop:], frames[(f-c0)*N:]
			for i := 0; i < N; i++ {
				o[i] = fma32(fr[i], inv, o[i])
			}
		}
	}
}
