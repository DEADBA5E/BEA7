package uba

import (
	"fmt"
	"math"

	"github.com/cockroachdb/errors"
)

// ! The binary's 2π constant, 7 ulps below 2*math.Pi.
var TwoPiRB = math.Float64frombits(0x401921FB54442D11)

var Ln2Half = math.Float64frombits(0x3fd62e42fefa39ef)

func Omega(fc, fs float64) float64 { return float64(fc*TwoPiRB) / fs }

func SupportedRate(sr int32) bool { return sr == 44100 || sr == 48000 }

func checkRate(sr int32) error {
	if !SupportedRate(sr) {
		return errors.Newf("uba: unsupported sample rate %d: rekordbox analyzes only 44100 and 48000 Hz", sr)
	}
	return nil
}

func AppleSincos(x float64) (s, c float64) {
	v, ok := sincosTab[math.Float64bits(x)]
	if !ok {
		panic(fmt.Sprintf("uba: __sincos_stret(%v) (bits %#x) not tabulated", x, math.Float64bits(x)))
	}
	return math.Float64frombits(v[0]), math.Float64frombits(v[1])
}

func AppleSinh(x float64) float64 {
	v, ok := sinhTab[math.Float64bits(x)]
	if !ok {
		panic(fmt.Sprintf("uba: sinh(%v) (bits %#x) not tabulated", x, math.Float64bits(x)))
	}
	return math.Float64frombits(v)
}

func LibmInputs(sr int32, sincos func(float64) (float64, float64)) (sc, sh []float64) {
	fs4 := float64(sr / 4)
	fs := float64(sr)
	fsb := float64(fs / 128.0)
	for _, fc := range []float64{2000, 1000, 100, 25} {
		sc = append(sc, Omega(fc, fs4))
	}
	for _, fc := range []float64{150, 283, 7900} {
		sc = append(sc, Omega(fc, fs))
	}
	sc = append(sc, Omega(5, fsb))
	w := Omega(150, fs)
	s, _ := sincos(w)
	sh = append(sh, BandPassSinhArg(1.5, w, s))
	return
}

func BandPassSinhArg(bw, w, s float64) float64 { return float64(float64(bw*Ln2Half)*w) / s }
