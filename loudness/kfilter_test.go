package loudness

import (
	"math"
	"testing"
)

func TestKWeighting(t *testing.T) {
	t.Run("bits", func(t *testing.T) {
		for _, tc := range []struct {
			a, b [5]uint64
			name string
			sr   int
		}{
			{a: [5]uint64{0x3ff0000000000000, 0xc00d38fc33ad8ac0, 0x40140b5a5409e8f5, 0xc0088159a2e7597d, 0x3fe68e87bd7f216b},
				b: [5]uint64{0x3ff87e535fa6f45a, 0xc016d9c42fc9a2ef, 0x402000f674686e35, 0xc013f4e0a1ebc460, 0x3ff2b48c43eb373d}, name: "44100", sr: 44100},
			{a: [5]uint64{0x3ff0000000000000, 0xc00d721661272cde, 0x4014592263b53b9d, 0xc0090d682c6af982, 0x3fe734e94558fdaa},
				b: [5]uint64{0x3ff88fdf15b33df8, 0xc0170c3b8c5ab1a6, 0x40203bdba24c3a28, 0xc0145a9af9d411a6, 0x3ff32c9df0a5fdf9}, name: "48000", sr: 48000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				k, err := kWeighting(tc.sr)
				if err != nil {
					t.Fatal(err)
				}
				for i := range 5 {
					if math.Float64bits(k.a[i]) != tc.a[i] || math.Float64bits(k.b[i]) != tc.b[i] {
						t.Errorf("a[%d], b[%d] = %#x, %#x, want %#x, %#x", i, i, math.Float64bits(k.a[i]), math.Float64bits(k.b[i]), tc.a[i], tc.b[i])
					}
				}
			})
		}
	})
	t.Run("bs1770", func(t *testing.T) {
		for _, tc := range []struct {
			name       string
			preA, preB [3]float64
			rlbA, rlbB [3]float64
			sr         int
		}{
			{name: "48000", preA: [3]float64{1, -1.69065929318241, 0.73248077421585}, preB: [3]float64{1.53512485958697, -2.69169618940638, 1.19839281085285},
				rlbA: [3]float64{1, -1.99004745483398, 0.99007225036621}, rlbB: [3]float64{1, -2, 1}, sr: 48000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				k, err := kWeighting(tc.sr)
				if err != nil {
					t.Fatal(err)
				}
				var a, b [5]float64
				for i := range 3 {
					for j := range 3 {
						a[i+j] += tc.preA[i] * tc.rlbA[j]
						b[i+j] += tc.preB[i] * tc.rlbB[j]
					}
				}
				for i := range 5 {
					if math.Abs(a[i]-k.a[i]) > 1e-12 || math.Abs(b[i]-k.b[i]) > 1e-12 {
						t.Errorf("tap %d: a %v b %v, ITU-R BS.1770 cascade a %v b %v", i, k.a[i], k.b[i], a[i], b[i])
					}
				}
			})
		}
	})
	t.Run("unsupported", func(t *testing.T) {
		if _, err := kWeighting(96000); err == nil {
			t.Error("kWeighting(96000) succeeded")
		}
	})
}
