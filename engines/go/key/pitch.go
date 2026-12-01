package key

import "github.com/DEADBA5E/DEADBEA7/fp"

// ! @0x1037e6c10
var semi24 = [24]uint32{
	0x3f879c7d, 0x3f8facd6, 0x3f9837f0, 0x3fa14518, 0x3faadc08, 0x3fb504f3, 0x3fbfc887, 0x3fcb2ff5,
	0x3fd744fd, 0x3fe411f1, 0x3ff1a1bf, 0x40000000, 0x40079c7d, 0x400facd7, 0x401837f0, 0x40214518,
	0x402adc09, 0x403504f3, 0x403fc887, 0x404b2ff6, 0x405744fd, 0x406411f1, 0x4071a1c0, 0x40800000}

const twoPiF = 0x40c90fdb

// ! BeatAnalyzer_2_0::PitchDetect @10115b9b0 (dec 8). The short-track refinement branch (0x10115c248..)
// ! is not reproduced: tracks under 30 s of key PCM return pitch -1.
func PitchDetect(in []float32, sr8 float32) (int, [13]float32) {
	const dec = 8
	n := len(in)
	short := mul(sr8, 30) > float32(n)
	k0, kstep, klim, hop := 0, 1, 13, 3072/dec
	if short {
		k0, kstep, klim, hop = 2, 2, 11, 2048/dec
	}
	var acc [13]float32
	two := add(sr8, sr8)
	isr := div(1, sr8)
	w19 := 0
	for k := k0; k < klim; k += kstep {
		var Fr [25]float32
		Fr[0] = add(float32(k), 434)
		for j := 0; j < 24; j++ {
			Fr[j+1] = mul(f32bits(semi24[j]), Fr[0])
		}
		var N [24]int
		var scale [24]float32
		N[0] = int(trunc32(div(two, mul(Fr[0], f32bits(0x3d738fa0)))))
		N0 := N[0]
		sz := N0
		if sz < 1 {
			sz = 1
		}
		t := make([]float32, sz)
		kc := make([]float32, 24*sz)
		ks := make([]float32, 24*sz)
		win := make([]float32, sz)
		hanning(N0, win)
		w := mul(Fr[0], f32bits(twoPiF))
		for i := 0; i < N0; i++ {
			t[i] = mul(float32(i+1), isr)
			s, c := fp.Sincosf(mul(t[i], w))
			kc[i] = mul(win[i], c)
			ks[i] = mul(win[i], s)
		}
		scale[0] = 1
		fN0 := float32(N0)
		for j := 1; j < 24; j++ {
			N[j] = int(trunc32(div(two, sub(Fr[j+1], Fr[j]))))
			if N[j] > len(win) {
				win = make([]float32, N[j])
			}
			hanning(N[j], win)
			w := mul(Fr[j], f32bits(twoPiF))
			off := j * N0
			for i := 0; i < N[j]; i++ {
				s, c := fp.Sincosf(mul(t[i], w))
				kc[off+i] = mul(c, win[i])
				ks[off+i] = mul(s, win[i])
			}
			scale[j] = div(fN0, float32(N[j]))
		}
		npos := 0
		if n-N0 > 0 {
			npos = (n - N0 + hop - 1) / hop
		}
		ms := make([]float32, 24*npos)
		parallel(npos, func(p0, p1 int) {
			for p := p0; p < p1; p++ {
				for j := 0; j < 24; j++ {
					var c, s float32
					if N[j] >= 1 {
						c, s = dot16x2(kc[j*N0:], ks[j*N0:], in[p*hop:], N[j])
					}
					ms[p*24+j] = mul(scale[j], sqrt32(fma32(s, s, mul(c, c))))
				}
			}
		})
		for p := 0; p < npos; p++ {
			pos := p * hop
			mx := f32bits(0x00800000)
			w1 := w19
			w19 = 0
			for j := 0; j < 24; j++ {
				m := ms[p*24+j]
				if mx < m {
					w19 = j
				}
				if pos == 0 && mx < m {
					w1 = j
				}
				mx = fmaxnm(mx, m)
			}
			if w19 == w1 {
				acc[k] = add(acc[k], mx)
			}
		}
	}
	if short {
		return -1, acc
	}
	idx, m := 0, acc[0]
	for i := 1; i < 13; i++ {
		if m < acc[i] {
			idx = i
		}
		m = fmaxnm(m, acc[i])
	}
	return 434 + idx, acc
}
