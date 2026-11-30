package beatnet

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

// ! An Eigen TensorExecutor runs [0, n-n%4) on the Packet4f path and the n%4 tail on the scalar
// ! functor, and the two round differently. doc/spec/12-model-numerics.md §2.
func fma(a, b, c float32) float32 { return fp.FMA32(a, b, c) }

func abs32(x float32) float32 { return math.Float32frombits(math.Float32bits(x) &^ (1 << 31)) }

func vmin(a, b float32) float32 {
	if a != a || b != b {
		return float32(math.NaN())
	}
	if a < b || (a == b && math.Signbit(float64(a))) {
		return a
	}
	return b
}

func vmax(a, b float32) float32 {
	if a != a || b != b {
		return float32(math.NaN())
	}
	if a > b || (a == b && !math.Signbit(float64(a))) {
		return a
	}
	return b
}

func vcvts32(x float32) int32 {
	switch {
	case x != x:
		return 0
	case x >= 2147483648:
		return math.MaxInt32
	case x <= -2147483648:
		return math.MinInt32
	}
	return int32(x)
}

func pfrexpGeneric(a float32) (m, e float32) {
	isDen := abs32(a) < 0x1p-126
	na := a
	off := float32(-126)
	if isDen {
		na = a * 0x1p24
		off = -126 - 24
	}
	be := float32(int32(math.Float32bits(abs32(na)) >> 23))
	if a == 0 || be == 255 {
		return a, 0
	}
	return math.Float32frombits(math.Float32bits(na)&0x807fffff | 0x3f000000), be + off
}

func pldexpGeneric(a, exponent float32) float32 {
	e := vcvts32(vmin(vmax(exponent, -278), 278))
	b := e >> 2
	c := math.Float32frombits(uint32(b+127) << 23)
	out := a * c * c * c
	b = e - b - b - b
	c = math.Float32frombits(uint32(b+127) << 23)
	return mulz(out, c)
}

func plogf(x0 float32) float32 {
	x0 = ftz(x0)
	const (
		sqrthf = float32(0.707106781186547524)
		p1     = float32(1.0000000190281136)
		p2     = float32(1.0000000190281063)
		p3     = float32(0.18256296349849254)
		q1     = float32(1.4999999999999927)
		q2     = float32(0.59923249590823520)
		q3     = float32(0.049616247954120038)
		ln2    = float32(0.693147180559945309417232121458176568)
	)
	x, e := pfrexpGeneric(x0)
	var tmp float32
	mask := x < sqrthf
	if mask {
		tmp = x
	}
	x = x - 1
	if mask {
		e = e - 1
	} else {
		e = e - 0
	}
	x = x + tmp
	p := fma(x, p3, p2)
	p = fma(x, p, p1)
	p = x * p
	q := fma(x, q3, q2)
	q = fma(x, q, q1)
	q = fma(x, q, 1)
	x = p / q
	x = fma(e, ln2, x)
	switch {
	case x0 == 0:
		return float32(math.Inf(-1))
	case !(x0 >= 0):
		return math.Float32frombits(0xffffffff)
	case math.IsInf(float64(x0), 1):
		return x0
	}
	return x
}

func pexpf(x0 float32) float32 {
	x0 = ftz(x0)
	const (
		half   = float32(0.5)
		expHi  = float32(88.723)
		expLo  = float32(-104)
		log2ef = float32(1.44269504088896341)
		c1     = float32(-0.693359375)
		c2     = float32(2.12194440e-4)
		ep2    = float32(0.49999988079071044921875)
		ep3    = float32(0.16666518151760101318359375)
		ep4    = float32(4.166965186595916748046875e-2)
		ep5    = float32(8.36894474923610687255859375e-3)
		ep6    = float32(1.37449637986719608306884765625e-3)
	)
	zero := x0 < expLo
	x := vmin(x0, expHi)
	m := float32(math.Floor(float64(fma(x, log2ef, half))))
	r := fma(m, c1, x)
	r = fma(m, c2, r)
	r2 := r * r
	pe := fma(r2, ep6, ep4)
	po := fma(r2, ep5, ep3)
	pe = fma(r2, pe, ep2)
	pl := r + 1
	y := fma(r, po, pe)
	y = fma(r2, y, pl)
	if zero {
		return 0
	}
	return vmax(pldexpGeneric(y, m), x0)
}

const (
	tanhA1    = float32(4.89352455891786e-03)
	tanhA11   = float32(2.00018790482477e-13)
	tanhA13   = float32(-2.76076847742355e-16)
	tanhA3    = float32(6.37261928875436e-04)
	tanhA5    = float32(1.48572235717979e-05)
	tanhA7    = float32(5.12229709037114e-08)
	tanhA9    = float32(-8.60467152213735e-11)
	tanhB0    = float32(4.89352518554385e-03)
	tanhB2    = float32(2.26843463243900e-03)
	tanhB4    = float32(1.18534705686654e-04)
	tanhB6    = float32(1.19825839466702e-06)
	tanhClamp = float32(7.90531110763549805)
)

func ptanhf(a float32) float32 {
	a = ftz(a)
	x := vmax(vmin(a, tanhClamp), -tanhClamp)
	tiny := abs32(a) < 0.0004
	x2 := x * x
	p := fma(x2, tanhA13, tanhA11)
	p = fma(x2, p, tanhA9)
	p = fma(x2, p, tanhA7)
	p = fma(x2, p, tanhA5)
	p = fma(x2, p, tanhA3)
	p = fma(x2, p, tanhA1)
	p = x * p
	q := fma(x2, tanhB6, tanhB4)
	q = fma(x2, q, tanhB2)
	q = fma(x2, q, tanhB0)
	if tiny {
		return x
	}
	return p / q
}

// ! The scalar pmadd is padd(pmul(a, b), c): unfused.
func stanhf(a float32) float32 {
	smin := func(a, b float32) float32 {
		if b < a {
			return b
		}
		return a
	}
	smax := func(a, b float32) float32 {
		if a < b {
			return b
		}
		return a
	}
	a = ftz(a)
	x := smax(smin(a, tanhClamp), -tanhClamp)
	tiny := abs32(a) < 0.0004
	x2 := x * x
	p := float32(x2*tanhA13) + tanhA11
	p = float32(x2*p) + tanhA9
	p = float32(x2*p) + tanhA7
	p = float32(x2*p) + tanhA5
	p = float32(x2*p) + tanhA3
	p = float32(x2*p) + tanhA1
	p = x * p
	q := float32(x2*tanhB6) + tanhB4
	q = float32(x2*q) + tanhB2
	q = float32(x2*q) + tanhB0
	if tiny {
		return x
	}
	return p / q
}

// ! TF 2.16's Eigen specialises scalar_logistic_op<float> only on GPU: e = exp(x);
// ! e == inf ? 1 : e/(1+e).
func psigmoidf(x float32) float32 {
	e := pexpf(x)
	if math.IsInf(float64(e), 1) {
		return 1
	}
	return divz(e, 1+e)
}

func ssigmoidf(x float32) float32 {
	e := fp.ExpfFTZ(x)
	if math.IsInf(float64(e), 1) {
		return 1
	}
	return divz(e, 1+e)
}

func slogf(x float32) float32 { return fp.LogfFTZ(x) }
func sexpf(x float32) float32 { return fp.ExpfFTZ(x) }

func cwise(dst, src []float32, packet, scalar func(float32) float32) {
	n := len(src)
	k := n - n%4
	for i := 0; i < k; i++ {
		dst[i] = packet(src[i])
	}
	for i := k; i < n; i++ {
		dst[i] = scalar(src[i])
	}
}

// ! AArch64 FRECPE (FPCR.FZ=1) per the Arm ARM RecipEstimate pseudocode: an 8-bit estimate.
func frecpe(x float32) float32 {
	x = ftz(x)
	b := math.Float32bits(x)
	sign := b & 0x80000000
	switch {
	case x != x:
		return math.Float32frombits(b | 0x00400000)
	case math.IsInf(float64(x), 0):
		return math.Float32frombits(sign)
	case x == 0:
		return math.Float32frombits(sign | 0x7f800000)
	case abs32(x) >= 0x1p126:
		return math.Float32frombits(sign)
	}
	exp := int((b >> 23) & 0xff)
	frac := uint64(b&0x7fffff) << 29
	scaled := 256 | int(frac>>44)
	a := scaled*2 + 1
	bq := (1 << 19) / a
	r := (bq + 1) / 2
	resExp := 253 - exp
	f := uint64(r&0xff) << 44
	if resExp == 0 {
		f = 1<<51 | f>>1
	} else if resExp == -1 {
		f = 1<<50 | f>>2
		resExp = 0
	}
	return math.Float32frombits(sign | uint32(resExp)<<23 | uint32(f>>29))
}

func frecps(a, b float32) float32 {
	if (math.IsInf(float64(a), 0) && b == 0) || (a == 0 && math.IsInf(float64(b), 0)) {
		return 2
	}
	return fmaz(-a, b, 2)
}

func precip(a float32) float32 {
	a = ftz(a)
	r := frecpe(a)
	r = mulz(frecps(a, r), r)
	r = mulz(frecps(a, r), r)
	return r
}
