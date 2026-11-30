package key

import (
	"math"
	"math/rand"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/fp"
)

func fma32Ref(a, b, c float32) float32 {
	r := fp.FMA32(a, b, c)
	if d := fp.FMA(float64(a), float64(b), float64(c)); d < fltMin && d > -fltMin {
		return float32(math.Copysign(0, float64(r)))
	}
	return r
}

func checkFma32(t *testing.T, seed int64, n int) {
	rng := rand.New(rand.NewSource(seed))
	rf := func() float32 {
		switch rng.Intn(4) {
		case 0:
			return float32(rng.NormFloat64() * 1e4)
		case 1:
			return float32(rng.Intn(65536) - 32768)
		case 2:
			return math.Float32frombits(rng.Uint32()&0x807fffff | uint32(rng.Intn(60)+97)<<23)
		}
		return float32(rng.NormFloat64())
	}
	for i := range n {
		a, b, c := rf(), rf(), rf()
		if i%3 == 0 {
			p := float64(a) * float64(b)
			c = float32(-p + float64(rng.Intn(3)-1)*math.Ldexp(1, math.Ilogb(p)-24))
		}
		if g, w := fma32(a, b, c), fma32Ref(a, b, c); math.Float32bits(g) != math.Float32bits(w) {
			t.Fatalf("fma32(%g, %g, %g) = %08x, want %08x", a, b, c, math.Float32bits(g), math.Float32bits(w))
		}
	}
}

func TestFma32(t *testing.T) {
	t.Run("sample", func(t *testing.T) {
		for _, tc := range []struct {
			n    int
			name string
			seed int64
		}{{n: 20000, name: "seed-2", seed: 2}} {
			t.Run(tc.name, func(t *testing.T) { checkFma32(t, tc.seed, tc.n) })
		}
	})
	t.Run("random", func(t *testing.T) {
		if testing.Short() {
			t.Skip("20M random and near-tie operands")
		}
		for _, tc := range []struct {
			n    int
			name string
			seed int64
		}{{n: 20000000, name: "seed-1", seed: 1}} {
			t.Run(tc.name, func(t *testing.T) { checkFma32(t, tc.seed, tc.n) })
		}
	})
}

func checkArith(t *testing.T, seed int64, n int) {
	rng := rand.New(rand.NewSource(seed))
	rf := func() float32 {
		switch rng.Intn(5) {
		case 0:
			return math.Float32frombits(rng.Uint32())
		case 1:
			return math.Float32frombits(rng.Uint32()&0x807fffff | uint32(rng.Intn(4))<<23)
		case 2:
			return math.Float32frombits(rng.Uint32()&0x807fffff | uint32(rng.Intn(40)+44)<<23)
		case 3:
			return math.Float32frombits(rng.Uint32()&0x807fffff | uint32(rng.Intn(40)+170)<<23)
		}
		return float32(rng.NormFloat64())
	}
	same := func(a, b float32) bool { return math.Float32bits(a) == math.Float32bits(b) || a != a && b != b }
	for range n {
		a, b := rf(), rf()
		if g, w := add(a, b), c32(float64(a)+float64(b)); !same(g, w) {
			t.Fatalf("add(%08x, %08x) = %08x, want %08x", math.Float32bits(a), math.Float32bits(b), math.Float32bits(g), math.Float32bits(w))
		}
		if g, w := sub(a, b), c32(float64(a)-float64(b)); !same(g, w) {
			t.Fatalf("sub(%08x, %08x) = %08x, want %08x", math.Float32bits(a), math.Float32bits(b), math.Float32bits(g), math.Float32bits(w))
		}
		if g, w := mul(a, b), c32(float64(a)*float64(b)); !same(g, w) {
			t.Fatalf("mul(%08x, %08x) = %08x, want %08x", math.Float32bits(a), math.Float32bits(b), math.Float32bits(g), math.Float32bits(w))
		}
	}
}

func TestArith(t *testing.T) {
	t.Run("sample", func(t *testing.T) { checkArith(t, 2, 20000) })
	t.Run("random", func(t *testing.T) {
		if testing.Short() {
			t.Skip("50M random operands")
		}
		checkArith(t, 1, 50000000)
	})
}
