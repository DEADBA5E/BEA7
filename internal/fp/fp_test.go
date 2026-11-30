package fp

import (
	"math"
	"math/big"
	"math/rand/v2"
	"testing"
)

type bitsCase struct {
	name      string
	out, want uint64
}

func (c bitsCase) check(t *testing.T) {
	if c.out != c.want {
		t.Errorf("got %#x, want %#x", c.out, c.want)
	}
}

func f32(b uint32) float32 { return math.Float32frombits(b) }

func b64(v float64) uint64 { return math.Float64bits(v) }

func b32(v float32) uint64 { return uint64(math.Float32bits(v)) }

func i64(v int64) uint64 { return uint64(v) }

func i32(v int32) uint64 { return uint64(uint32(v)) }

func pair(s, c float32) uint64 { return b32(s)<<32 | b32(c) }

func try(r float32, ok bool) uint64 {
	if ok {
		return b32(r) | 1<<32
	}
	return b32(r)
}

func TestInstructions(t *testing.T) {
	t.Run("Fcvtzs32", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"nan", i32(Fcvtzs32(math.NaN())), 0},
			{"+inf", i32(Fcvtzs32(math.Inf(1))), 0x7fffffff},
			{"-inf", i32(Fcvtzs32(math.Inf(-1))), 0x80000000},
			{"3e9", i32(Fcvtzs32(3e9)), 0x7fffffff},
			{"-3e9", i32(Fcvtzs32(-3e9)), 0x80000000},
			{"max+0.9", i32(Fcvtzs32(2147483647.9)), 0x7fffffff},
			{"min-0.9", i32(Fcvtzs32(-2147483648.9)), 0x80000000},
			{"-1.9", i32(Fcvtzs32(-1.9)), 0xffffffff},
			{"1.9", i32(Fcvtzs32(1.9)), 0x1},
			{"-0.5", i32(Fcvtzs32(-0.5)), 0},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("Fcvtzs64", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"nan", i64(Fcvtzs64(math.NaN())), 0},
			{"+inf", i64(Fcvtzs64(math.Inf(1))), 0x7fffffffffffffff},
			{"-inf", i64(Fcvtzs64(math.Inf(-1))), 0x8000000000000000},
			{"1e19", i64(Fcvtzs64(1e19)), 0x7fffffffffffffff},
			{"-1e19", i64(Fcvtzs64(-1e19)), 0x8000000000000000},
			{"9.2e18", i64(Fcvtzs64(9.2e18)), 0x7facf7419d980000},
			{"-2.9", i64(Fcvtzs64(-2.9)), 0xfffffffffffffffe},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("Fcvtas32", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"2.5", i32(Fcvtas32(2.5)), 0x3},
			{"-2.5", i32(Fcvtas32(-2.5)), 0xfffffffd},
			{"1e10", i32(Fcvtas32(1e10)), 0x7fffffff},
			{"nan", i32(Fcvtas32(math.NaN())), 0},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("Fcvtas64", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"2.5", i64(Fcvtas64(2.5)), 0x3},
			{"-2.5", i64(Fcvtas64(-2.5)), 0xfffffffffffffffd},
			{"below-half", i64(Fcvtas64(0.49999999999999994)), 0},
			{"1e19", i64(Fcvtas64(1e19)), 0x7fffffffffffffff},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("Fcvtms64", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"-0.5", i64(Fcvtms64(-0.5)), 0xffffffffffffffff},
			{"1.5", i64(Fcvtms64(1.5)), 0x1},
			{"-1e19", i64(Fcvtms64(-1e19)), 0x8000000000000000},
			{"nan", i64(Fcvtms64(math.NaN())), 0},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("Frint", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"z-2.7", b64(Frintz(-2.7)), 0xc000000000000000},
			{"a2.5", b64(Frinta(2.5)), 0x4008000000000000},
			{"a-2.5", b64(Frinta(-2.5)), 0xc008000000000000},
			{"a-0.4", b64(Frinta(-0.4)), 0x8000000000000000},
			{"n2.5", b64(Frintn(2.5)), 0x4000000000000000},
			{"n-3.5", b64(Frintn(-3.5)), 0xc010000000000000},
			{"a32-1.5", b32(Frinta32(-1.5)), 0xc0000000},
			{"a32-0.25", b32(Frinta32(-0.25)), 0x80000000},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("minmax", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"nan-first", b64(Fmaxnm(math.NaN(), 1)), 0x3ff0000000000000},
			{"nan-second", b64(Fmaxnm(1, math.NaN())), 0x3ff0000000000000},
			{"zero-tie", b64(Fmaxnm(math.Copysign(0, -1), 0)), 0x8000000000000000},
			{"ordered", b64(Fmaxnm(-3, 2)), 0x4000000000000000},
			{"min-nan", b64(Fminnm(2, math.NaN())), 0x4000000000000000},
			{"min-zero-tie", b64(Fminnm(0, math.Copysign(0, -1))), 0},
			{"min-ordered", b64(Fminnm(-3, 2)), 0xc008000000000000},
			{"max32", b32(Fmaxnm32(f32(0x7fc00000), -1.5)), 0xbfc00000},
			{"min32", b32(Fminnm32(0.25, -1.5)), 0xbfc00000},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("FMA", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"fused", b64(FMA(1+0x1p-52, 1-0x1p-52, -1)), 0xb970000000000000},
			{"fmsub", b64(Fmsub(1+0x1p-52, 1-0x1p-52, 1)), 0x3970000000000000},
			{"fnmsub", b64(Fnmsub(1+0x1p-52, 1+0x1p-52, 1)), 0x3cc0000000000000},
			{"fma32-midpoint", b32(FMA32(1+0x1p-23, 1+0x1p-23, -0x1p-23-0x1p-46+0x1p-24)), 0x3f800002},
			{"fma32-cancel", b32(FMA32(1.1, 3.3, -3.63)), 0xb3bd70a4},
			{"fma32-overflow", b32(FMA32(3e38, 2, -3e38)), 0x7f61b1e6},
			{"fma32-overflow-midpoint", b32(FMA32(18631*0x1p60, 1801*0x1p43, -1)), 0x7f7fffff},
			{"fma32-overflow-midpoint-neg", b32(FMA32(-18631*0x1p60, 1801*0x1p43, 1)), 0xff7fffff},
			{"fma32-subnormal", b32(FMA32(0x1p-75, 0x1p-75, 0x1p-149)), 0x2},
			{"fmsub32", b32(Fmsub32(1.1, 3.3, 3.63)), 0x33bd70a4},
			{"try-fast", try(FMA32Try(1.5, 2.5, 0.125)), 0x140780000},
			{"try-midpoint", try(FMA32Try(1+0x1p-23, 1+0x1p-23, -0x1p-23-0x1p-46+0x1p-24)), 0x3f800002},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("integer", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"sxth", i32(Sxth(0x18000)), 0xffff8000},
			{"sxth-positive", i32(Sxth(0x12345)), 0x2345},
			{"wrap32", i32(Wrap32(1 << 31)), 0x80000000},
			{"wrap32-negative", i32(Wrap32(-1<<32 - 5)), 0xfffffffb},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
}

func exactFMA32(a, b, c float32) float32 {
	x := new(big.Float).SetPrec(400).SetMode(big.ToNearestEven)
	x.Mul(big.NewFloat(float64(a)).SetPrec(400), big.NewFloat(float64(b)).SetPrec(400))
	x.Add(x, big.NewFloat(float64(c)).SetPrec(400))
	f, _ := x.Float32()
	return f
}

func checkFMA32(t *testing.T, n int) {
	r := rand.New(rand.NewPCG(1, 2))
	rnd := func() float32 {
		for {
			f := math.Float32frombits(r.Uint32())
			if a := math.Abs(float64(f)); a < 1e18 && a > 1e-18 {
				return f
			}
		}
	}
	for i := range n {
		a, b := rnd(), rnd()
		var c float32
		switch i % 3 {
		case 0:
			c = rnd()
		case 1:
			c = -float32(float64(a) * float64(b))
		default:
			c = -float32(float64(a)*float64(b)) * (1 + float32(r.IntN(5))*1e-7)
		}
		if got, want := FMA32(a, b, c), exactFMA32(a, b, c); math.Float32bits(got) != math.Float32bits(want) && !(got == 0 && want == 0) {
			t.Fatalf("FMA32(%g, %g, %g) = %g, want %g", a, b, c, got, want)
		}
	}
}

func TestFMA32(t *testing.T) {
	t.Run("sample", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			size int
		}{{"pcg", 20_000}} {
			t.Run(tc.name, func(t *testing.T) { checkFMA32(t, tc.size) })
		}
	})
	t.Run("full", func(t *testing.T) {
		if testing.Short() {
			t.Skip("2M big.Float comparisons")
		}
		for _, tc := range []struct {
			name string
			size int
		}{{"pcg", 2_000_000}} {
			t.Run(tc.name, func(t *testing.T) { checkFMA32(t, tc.size) })
		}
	})
}
