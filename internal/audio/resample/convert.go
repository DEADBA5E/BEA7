package resample

import (
	"github.com/DEADBA5E/DEADBEA7/internal/fp"
	"github.com/cockroachdb/errors"
)

const (
	histInit = 0x1c
	histLen  = 0x11c
)

type Converter struct {
	base, p int
	f       *Filter
	hl, hr  [histLen]float32
	w       int
}

func NewConverter(f *Filter) *Converter {
	c := &Converter{f: f}
	c.Reset()
	return c
}

// ! SamplingFunctionSRC::resetConvert @0x1028b0774
func (c *Converter) Reset() {
	c.hl, c.hr = [histLen]float32{}, [histLen]float32{}
	c.p, c.base, c.w = 0, 0, histInit
}

func (c *Converter) ready() bool { return c.f.Phase[c.p]-int32(c.base)+Taps <= int32(c.w) }

// ! c_src<Float2>::convolute_fine @0x1028b2000: float32 FMLA, taps paired from both ends.
func (c *Converter) conv() (float32, float32) {
	s := int(c.f.Phase[c.p]) - c.base
	x, y := c.hl[s:s+Taps], c.hr[s:s+Taps]
	k := c.f.Coef[c.p*Taps : c.p*Taps+Taps]
	var l, r float32
	for i := 0; i < Taps/2; i++ {
		j := Taps - 1 - i
		l = fp.FMA32(k[i], x[i], l)
		r = fp.FMA32(k[i], y[i], r)
		l = fp.FMA32(k[j], x[j], l)
		r = fp.FMA32(k[j], y[j], r)
	}
	l = fp.FMA32(k[Taps/2], x[Taps/2], l)
	r = fp.FMA32(k[Taps/2], y[Taps/2], r)
	return l, r
}

func (c *Converter) advance() {
	c.p++
	if c.p >= c.f.Up {
		c.p = 0
		c.base -= c.f.Down
	}
}

// ! convertSpecifyingOutputNum @0x1028b0800
func (c *Converter) ConvertOut(inL, inR, outL, outR []float32) int {
	n := len(outL)
	if n < 1 {
		return 0
	}
	o := 0
	emit := func() {
		outL[o], outR[o] = c.conv()
		o++
		c.advance()
	}
	for n > 0 && c.ready() {
		emit()
		n--
	}
	used := 0
	for n > 0 {
		c.push(inL[used], inR[used])
		for n > 0 && c.ready() {
			emit()
			n--
		}
		used++
	}
	return used
}

func (c *Converter) push(l, r float32) {
	c.hl[c.w], c.hr[c.w] = l, r
	c.w++
	if c.w-1 >= 0x11b {
		copy(c.hl[:29], c.hl[255:284])
		copy(c.hr[:29], c.hr[255:284])
		c.w = 29
		c.base += 0xff
	}
}

// ! calcInputNum @0x1028b0ae0
func (c *Converter) CalcInputNum(n int) int {
	f := c.f
	p, base, w := c.p, c.base, c.w
	rdy := func(b, w int) bool { return int(f.Phase[p])-b+Taps <= w }
	adv := func(b *int) {
		p++
		if p >= f.Up {
			p = 0
			*b -= f.Down
		}
	}
	if n > 0 && rdy(base, w) {
		for {
			adv(&base)
			un := n
			n--
			if !(rdy(base, w) && un > 1) {
				break
			}
		}
	}
	if n <= 0 {
		return 0
	}
	cnt := 0
	for n > 0 {
		nb, nw := base, w+1
		if w >= 0x11b {
			nb, nw = base+0xff, 29
		}
		if !rdy(nb, nw) {
			base = nb
		} else {
			for {
				adv(&nb)
				un := n
				n--
				base = nb
				if !(rdy(nb, nw) && un != 1) {
					break
				}
			}
		}
		cnt++
		w = nw
	}
	return cnt
}

// ! calcOutputNum @0x1028b0eb8
func (c *Converter) CalcOutputNum(n int) int {
	f := c.f
	p, base, w := c.p, c.base, c.w
	ph := func() int { return int(f.Phase[p]) }
	adv := func() {
		p++
		if p >= f.Up {
			p = 0
			base -= f.Down
		}
	}
	cnt := 0
	if n >= 1 {
	outer:
		for {
			for {
				un := n
				n--
				if w < 0x11b {
					w++
					if un > 1 {
						continue outer
					}
					break outer
				}
				for ph()-base+0x1c <= w {
					adv()
					cnt++
				}
				base += 0x100
				w = 0x1c
				if un < 2 {
					break outer
				}
			}
		}
	}
	if w < ph()-base+Taps {
		return cnt
	}
	for {
		adv()
		cnt++
		if !(ph()-base+Taps <= w) {
			break
		}
	}
	return cnt
}

// ! rbxfrm::SampleRateConverter::Init @0x10286f5b0, prepareSRCProcessing(0) @0x10286fbb4 and
// ! fileRead @0x10286f8fc, reading the whole track sequentially from 0 in blocks of 0x800.
func Track(L, R []float32, in, out int) ([]float32, []float32, error) {
	f, err := NewFilter(in, out)
	if err != nil {
		return nil, nil, err
	}
	n := NewConverter(f).CalcOutputNum(len(L))
	c := NewConverter(f)
	src := func(pos, cnt int) ([]float32, []float32) {
		a, b := make([]float32, cnt), make([]float32, cnt)
		for i := range cnt {
			if q := pos + i; q >= 0 && q < len(L) {
				a[i], b[i] = L[q], R[q]
			}
		}
		return a, b
	}

	g := gcd(in, out)
	step := max(in/g, 1)
	ipos := c.CalcInputNum(0)
	start := (ipos - 0x1e) / step * step
	prime := ipos - start
	no := c.CalcOutputNum(prime)
	if no > 0x800 {
		return nil, nil, errors.Newf("resample: priming produces %d > 2048 outputs", no)
	}

	a, b := src(start, prime)
	tl, tr := make([]float32, no), make([]float32, no)
	got := c.ConvertOut(a, b, tl, tr)
	// ! The app ends up with every priming input in the history, also those the call left
	// ! unconsumed when downsampling; mechanism not traced (doc/spec/13-aac.md §6.3).
	for k := got; k < prime; k++ {
		c.push(a[k], b[k])
	}
	oL, oR := make([]float32, n), make([]float32, n)
	for o := 0; o < n; {
		k := min(n-o, 0x800)
		ni := c.CalcInputNum(k)
		a, b := src(ipos, ni)
		c.ConvertOut(a, b, oL[o:o+k], oR[o:o+k])
		ipos += ni
		o += k
	}
	return oL, oR, nil
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func DecodeRate(fileSR int) int {
	if fileSR == 44100 || fileSR == 48000 {
		return fileSR
	}
	if fileSR%8000 == 0 {
		return 48000
	}
	return 44100
}
