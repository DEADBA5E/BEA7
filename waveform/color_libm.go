package waveform

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/fp"
)

// ! cos and __sincos_stret transcribe Apple libsystem_m (arm64, macOS 26) for |x| < 0x1.00013be57ap+19:
// ! no reduction up to pi/4, Cody-Waite with a three-part pi/2 above, then the shared kernels.
var (
	cosKernelPoly = [7]uint64{0xbda8fa49a0861a9b, 0x3e21ee9d7b4e3f05, 0xbe927e4f7eac4bc6, 0x3efa01a019c844f5, 0xbf56c16c16c14f91, 0x3fa555555555554b, 0xbfe0000000000000}
	sinKernelPoly = [6]uint64{0x3de5d8fd1fd19ccd, 0xbe5ae5e5a9291f5d, 0x3ec71de3567d48a1, 0xbf2a01a019bfdf03, 0x3f8111111110f7d0, 0xbfc5555555555548}
)

const (
	libmPiOver4   = 0x3fe921fb54442d18
	libmPio2Hi    = 0x3ff921fb54440000
	libmPio2Lo    = 0x3b298a2e03707345
	libmPio2Mid   = 0x3d868c234c4c0000
	libmReduceMax = 0x412000013be57a40
	libmTwoOverPi = 0x3fe45f306dc9c883
)

func f64(b uint64) float64 { return math.Float64frombits(b) }

func cosKernel(hi, lo float64, sign uint64) float64 {
	t := float64(hi * lo)
	z := fp.FMA(hi, hi, t+t)
	p := cosKernelPoly
	d3 := fp.FMA(z, f64(p[0]), f64(p[1]))
	d4 := fp.FMA(z, d3, f64(p[2]))
	d5 := fp.FMA(z, d4, f64(p[3]))
	d2 := fp.FMA(z, d5, f64(p[4]))
	d3 = fp.FMA(z, d2, f64(p[5]))
	d2 = fp.FMA(z, d3, f64(p[6]))
	return f64(math.Float64bits(fp.FMA(z, d2, 1)) + sign)
}

func sinKernel(hi, lo float64, sign uint64) float64 {
	r := hi + lo
	z := float64(r * r)
	p := sinKernelPoly
	d3 := fp.FMA(z, f64(p[0]), f64(p[1]))
	d4 := fp.FMA(z, d3, f64(p[2]))
	d5 := fp.FMA(z, d4, f64(p[3]))
	d2 := fp.FMA(z, d5, f64(p[4]))
	d3 = fp.FMA(z, d2, f64(p[5]))
	s := float64(z * d3)
	return f64(math.Float64bits(fp.FMA(r, s, lo)+hi) ^ sign)
}

func reduce(x float64) (n int64, hi, lo float64) {
	d1 := float64(x * f64(libmTwoOverPi))
	nf := fp.Frintn(d1)
	n = fp.Fcvtzs64(nf)
	d5 := float64(nf * f64(libmPio2Hi))
	m := float64(nf * f64(libmPio2Mid))
	l := float64(nf * f64(libmPio2Lo))
	d0 := x - d5
	hi = d0 - m
	lo = (d0 - hi) - m - l
	return n, hi, lo
}

func libmCos(x float64) float64 {
	a := math.Abs(x)
	if a <= f64(libmPiOver4) {
		return cosKernel(a, 0, 0)
	}
	if !(a < f64(libmReduceMax)) {
		return math.NaN()
	}
	n, hi, lo := reduce(a)
	sign := uint64(n^int64(uint64(n)>>1)) << 63
	if n&1 != 0 {
		return sinKernel(hi, lo, sign)
	}
	return cosKernel(hi, lo, sign)
}

func libmSincos(x float64) (sin, cos float64) {
	if x == 0 {
		return x, 1
	}
	a := math.Abs(x)
	if a <= f64(libmPiOver4) {
		return sinKernel(x, 0, 0), cosKernel(x, 0, 0)
	}
	if !(a < f64(libmReduceMax)) {
		return math.NaN(), math.NaN()
	}
	n, hi, lo := reduce(x)
	if n&1 == 0 {
		sign := uint64(n<<62) & (1 << 63)
		return sinKernel(hi, lo, sign), cosKernel(hi, lo, sign)
	}
	sign := uint64(n^int64(uint64(n)>>1)) << 63
	return cosKernel(hi, lo, sign^1<<63), sinKernel(hi, lo, sign)
}
