package phrase

import "github.com/DEADBA5E/DEADBEA7/internal/fp"

var (
	kL = dbits(0x3EFFAE147AE147AE)
	kR = dbits(0x3E947AE147AE147B)
)

func mix(L, R []float32, n int) []float64 {
	x := make([]float64, n)
	for i := 0; i < n; i++ {
		x[i] = fp.FMA(float64(R[i]), kR, float64(float64(L[i])*kL))
	}
	return x
}

func blockSize(fs float64) int { return cvt(fp.FMA(fs, dbits(0x3FFB4E81B4E81B4F), 0.5)) }

type decimator struct {
	M int
	f [4]cfilter
}

func (d *decimator) resample(x []float64) []float64 {
	k := len(x) / d.M
	out := make([]float64, k)
	f0, f1, f2, f3 := d.f[0], d.f[1], d.f[2], d.f[3]
	p0, q0, p1, q1, p2, q2, p3, q3 := f0.s1, f0.s2, f1.s1, f1.s2, f2.s1, f2.s2, f3.s1, f3.s2
	M, c, o := d.M, 0, 0
	for _, x0 := range x {
		y0 := fp.FMA(x0, f0.b0, p0)
		t0 := fp.FMA(x0, f0.b1, q0)
		p0 = fp.FMA(-y0, f0.a1, t0)
		q0 = fp.FMA(x0, f0.b2, -float64(y0*f0.a2))
		x1 := y0
		y1 := fp.FMA(x1, f1.b0, p1)
		t1 := fp.FMA(x1, f1.b1, q1)
		p1 = fp.FMA(-y1, f1.a1, t1)
		q1 = fp.FMA(x1, f1.b2, -float64(y1*f1.a2))
		x2 := y1
		y2 := fp.FMA(x2, f2.b0, p2)
		t2 := fp.FMA(x2, f2.b1, q2)
		p2 = fp.FMA(-y2, f2.a1, t2)
		q2 = fp.FMA(x2, f2.b2, -float64(y2*f2.a2))
		x3 := y2
		y3 := fp.FMA(x3, f3.b0, p3)
		t3 := fp.FMA(x3, f3.b1, q3)
		p3 = fp.FMA(-y3, f3.a1, t3)
		q3 = fp.FMA(x3, f3.b2, -float64(y3*f3.a2))
		c++
		if c == M {
			c = 0
			if o < k {
				out[o] = y3
				o++
			}
		}
	}
	d.f[0].s1, d.f[0].s2, d.f[1].s1, d.f[1].s2 = p0, q0, p1, q1
	d.f[2].s1, d.f[2].s2, d.f[3].s1, d.f[3].s2 = p2, q2, p3, q3
	return out
}

func stageA(c *consts, mono []float64, total, block int) []float64 {
	fs8 := c.fs8
	capn := cvt(float64(fs8 * 210.0))
	if total/8 < capn {
		capn = total / 8
	}
	d := decimator{M: 8, f: c.rs8}
	var buf []float64
	consumed := 0
	for pos := 0; pos < len(mono); pos += block {
		end := pos + block
		if end > len(mono) {
			end = len(mono)
		}
		consumed += end - pos
		buf = append(buf, d.resample(mono[pos:end])...)
		if len(buf) >= capn || consumed >= total {
			break
		}
	}
	if len(buf) > capn {
		buf = buf[:capn]
	}
	return buf
}
