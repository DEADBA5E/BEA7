package fp

import "math"

// ! Transcribed from Apple libsystem_m __sincosf_stret (arm64, macOS 26); not correctly rounded.
func Sincosf(x float32) (s, c float32) {
	ax := math.Float32bits(x) & 0x7fffffff
	var r float64
	var n int64
	switch {
	case ax >= 0x42f00000:
		// ! Inf-Inf yields the default NaN, which is positive on arm64 and negative on amd64.
		if ax == 0x7f800000 {
			v := math.Float32frombits(0x7fc00000)
			return v, v
		}
		if ax > 0x7f800000 {
			v := x - x
			return v, v
		}
		d := float64(x)
		d = d + d
		e := sincosfRed[(ax>>24)-0x40]
		d4 := float64(d * math.Float64frombits(e[0]))
		d5 := float64(d * math.Float64frombits(e[1]))
		rn := math.RoundToEven(d4)
		n = int64(rn)
		r = (d4 - rn) + d5
	case ax < 0x39800000:
		const p26, m26 = float32(1 << 26), float32(1.0 / (1 << 26))
		ab := math.Float32frombits(ax)
		return float32(FMA32(x, p26, x) * m26), float32(float32(p26-ab) * m26)
	default:
		d2 := float64(float64(x) * math.Float64frombits(0x3fe45f306dc9c883))
		rn := math.RoundToEven(d2)
		n = int64(rn)
		r = d2 - rn
	}
	p := &sincosfPoly
	z := float64(r * r)
	sv := float64(float64(float64(r*p[4])*FMA(z, z+p[0], p[6])) * FMA(z, z+p[2], p[8]))
	cv := float64(float64(p[5]*FMA(z, z+p[1], p[7])) * FMA(z, z+p[3], p[9]))
	s, c = float32(sv), float32(cv)
	if n&2 != 0 {
		s, c = -s, -c
	}
	if n&1 != 0 {
		return c, -s
	}
	return s, c
}

var sincosfPoly = func() (p [10]float64) {
	for i, b := range [10]uint64{0xc02c3d3ee4f8713f, 0xc020bc0396540c13, 0xc02ef09ab49e3a5b, 0xc02d6f5ade6c8c37,
		0x3f24bc899499342c, 0x3f4d9c364e9721d5, 0x40444921a30f0d80, 0x401d78212789bc11, 0x406e97264e36bd93,
		0x4062c6b9c7f88fa0} {
		p[i] = math.Float64frombits(b)
	}
	return
}()

// ! (hi, lo) bits of 2/pi for |x| with exponent byte e+0x40, from __sincosf_stret+0x1bc.
var sincosfRed = [64][2]uint64{
	{0x3fd45f306e000000, 0xbdeb1bbead603d8b},
	{0x3fd45f306e000000, 0xbdeb1bbead603d8b},
	{0x3fd45f306e000000, 0xbdeb1bbead603d8b},
	{0x3fd45f306e000000, 0xbdeb1bbead603d8b},
	{0x3fd45f306e000000, 0xbdeb1bbead603d8b},
	{0x3fd45f306e000000, 0xbdeb1bbead603d8b},
	{0x3fd45f306e000000, 0xbdeb1bbead603d8b},
	{0x3fd45f306e000000, 0xbdeb1bbead603d8b},
	{0x3fd45f306e000000, 0xbdeb1bbead603d8b},
	{0x3fd45f306e000000, 0xbdeb1bbead603d8b},
	{0x3fd45f306e000000, 0xbdeb1bbead603d8b},
	{0x3fd45f306e000000, 0xbdeb1bbead603d8b},
	{0xbfc7419f24000000, 0xbdeb1bbead603d8b},
	{0xbfad067c92000000, 0x3dc391054a7f09d6},
	{0x3f77cc1b72000000, 0x3d9c882a53f84eb0},
	{0xbf6067c91b000000, 0xbd6bbead603d8a83},
	{0xbf09f246c7000000, 0x3d0054a7f09d5f48},
	{0xbf09f246c7000000, 0x3d0054a7f09d5f48},
	{0xbf09f246c7000000, 0x3d0054a7f09d5f48},
	{0x3ee836e4e4000000, 0x3d0054a7f09d5f48},
	{0xbecf246c6f000000, 0x3ca529fc2757d1f5},
	{0x3e7b727221000000, 0xbc95ac07b1505c16},
	{0x3e7b727221000000, 0xbc95ac07b1505c16},
	{0xbe5236377d000000, 0xbc76b01ec5417056},
	{0x3e4b939105000000, 0x3c629fc2757d1f53},
	{0xbe21b1bbeb000000, 0x3c34fe13abe8fa9a},
	{0xbdeb1bbead000000, 0xbc080f62a0b82b2d},
	{0xbdeb1bbead000000, 0xbc080f62a0b82b2d},
	{0x3dc391054a000000, 0x3befc2757d1f534e},
	{0x3d9c882a54000000, 0xbb7ec54170565912},
	{0xbd6bbead60000000, 0xbb7ec54170565912},
	{0xbd6bbead60000000, 0xbb7ec54170565912},
	{0x3d41054a7f000000, 0x3b33abe8fa9a6ee0},
	{0x3d0054a7f1000000, 0xbb28a82e0acb223f},
	{0x3d0054a7f1000000, 0xbb28a82e0acb223f},
	{0x3ca529fc27000000, 0x3ac5f47d4d377037},
	{0x3ca529fc27000000, 0x3ac5f47d4d377037},
	{0x3ca529fc27000000, 0x3ac5f47d4d377037},
	{0x3c84a7f09d000000, 0x3aa7d1f534ddc0db},
	{0x3c629fc275000000, 0x3a8f47d4d377036e},
	{0x3c34fe13ac000000, 0xba370565911f924f},
	{0xbc2603d8a8000000, 0xba370565911f924f},
	{0xbc080f62a1000000, 0x3a21f534ddc0db63},
	{0x3befc2757d000000, 0x39ef534ddc0db629},
	{0xbb7ec54170000000, 0xb99596447e493ad5},
	{0xbb7ec54170000000, 0xb99596447e493ad5},
	{0xbb7ec54170000000, 0xb99596447e493ad5},
	{0x3b33abe8fb000000, 0xb9596447e493ad4d},
	{0x3b33abe8fb000000, 0xb9596447e493ad4d},
	{0xbb28a82e0b000000, 0x393a6ee06db14acd},
	{0x3b0d5f47d5000000, 0xb916447e493ad4ce},
	{0xbad505c159000000, 0xb8f911f924eb5336},
	{0x3ac5f47d4d000000, 0x38dbb81b6c52b328},
	{0x3aa7d1f535000000, 0xb8b11f924eb53362},
	{0x3a8f47d4d3000000, 0x38adc0db6295993c},
	{0xba37056591000000, 0xb83f924eb53361de},
	{0xba37056591000000, 0xb83f924eb53361de},
	{0x3a21f534de000000, 0xb83f924eb53361de},
	{0x39ef534ddc000000, 0x37db6c52b3278872},
	{0x39ef534ddc000000, 0x37db6c52b3278872},
	{0xb99596447e000000, 0xb7b24eb53361de38},
	{0xb99596447e000000, 0xb7b24eb53361de38},
	{0x3984d37703000000, 0x37ab6295993c4390},
	{0x39634ddc0e000000, 0xb78275a99b0ef1bf},
}
