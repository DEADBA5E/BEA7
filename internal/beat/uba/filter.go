package uba

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

var sqrt1_2 = math.Float64frombits(0x3FE6A09E667F3BCD)

type Biquad2D struct {
	A0, A1, A2, B0, B1, B2 float64
	X1, X2, Y1, Y2         float64
}

func (f *Biquad2D) Step(x float64) float64 {
	t := float64(x * f.B0)
	t = fp.FMA(f.X1, f.B1, t)
	t = fp.FMA(f.X2, f.B2, t)
	u := float64(f.Y1 * f.A1)
	u = fp.FMA(f.Y2, f.A2, u)
	y := t - u
	f.X2, f.X1, f.Y2, f.Y1 = f.X1, x, f.Y1, y
	return y
}

func (f *Biquad2D) Operate(x, y []float64) {
	b0, b1, b2, a1, a2 := f.B0, f.B1, f.B2, f.A1, f.A2
	x2, x1, y2, y1 := f.X2, f.X1, f.Y2, f.Y1
	for i, xi := range x {
		t := float64(xi * b0)
		t = fp.FMA(x1, b1, t)
		t = fp.FMA(x2, b2, t)
		u := float64(y1 * a1)
		u = fp.FMA(y2, a2, u)
		yy := t - u
		x2, x1, y2, y1 = x1, xi, y1, yy
		y[i] = yy
	}
	f.X2, f.X1, f.Y2, f.Y1 = x2, x1, y2, y1
}

// ! HighPathFilter2D::create @10114726c
func NewHighPass2D(fc, fs float64) *Biquad2D {
	s, c := AppleSincos(Omega(fc, fs))
	alpha := float64(s * sqrt1_2)
	inv := 1.0 / (alpha + 1.0)
	b0 := float64(fp.FMA(c, 0.5, 0.5) * inv)
	return &Biquad2D{
		A0: 1.0,
		A1: float64(float64(c*-2.0) * inv),
		A2: fp.Fmsub(alpha, inv, inv),
		B0: b0,
		B1: float64(-(c + 1.0) * inv),
		B2: b0,
	}
}

// ! LowPathFilter2D::create @101147048
func NewLowPass2D(fc, fs float64) *Biquad2D {
	s, c := AppleSincos(Omega(fc, fs))
	alpha := float64(s * sqrt1_2)
	inv := 1.0 / (alpha + 1.0)
	b0 := float64(fp.Fmsub(c, 0.5, 0.5) * inv)
	return &Biquad2D{
		A0: 1.0,
		A1: float64(float64(c*-2.0) * inv),
		A2: fp.Fmsub(alpha, inv, inv),
		B0: b0,
		B1: fp.Fmsub(c, inv, inv),
		B2: b0,
	}
}

type HighPass1D struct {
	A0, A1, B0, B1 float64
	X1, Y1         float64
}

// ! HighPathFilter1D::create @101147494
func NewHighPass1D(fc, fs float64) *HighPass1D {
	w := Omega(fc, fs)
	d2 := w + 2.0
	b0 := 2.0 / d2
	return &HighPass1D{A0: 1.0, A1: (w + -2.0) / d2, B0: b0, B1: -b0}
}

// ! HighPathFilter1D::operate @1011474e0
func (f *HighPass1D) Step(x float64) float64 {
	t := float64(x * f.B0)
	t = fp.FMA(f.X1, f.B1, t)
	y := fp.Fmsub(f.Y1, f.A1, t)
	f.X1, f.Y1 = x, y
	return y
}
