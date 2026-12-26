// ! SPDX-License-Identifier: LGPL-2.1-only

package mpg123

import (
	"math"
	"testing"
)

func TestIStereo(t *testing.T) {
	t.Run("lsf positions", func(t *testing.T) {
		const sfreq, isP = 3, 17
		cases := map[string]struct {
			compress uint32
			ms       int
			want0    float32
			want1    float32
		}{
			"ms row 0 reads on into row 1": {compress: 0, ms: 1, want0: 1, want1: float32(math.Sqrt2)},
			"ms row 1 reads zeros past it": {compress: 1, ms: 1, want0: 0, want1: 0},
			"row 0 reads on into row 1":    {compress: 0, want0: float32(1 / math.Sqrt2), want1: 1},
			"row 1 reads zeros past it":    {compress: 1, want0: 0, want1: 0},
		}
		for name, c := range cases {
			t.Run(name, func(t *testing.T) {
				xr0, xr1 := make([]float32, sslimit*sblimit), make([]float32, sslimit*sblimit)
				for i := range xr0 {
					xr0[i] = 1
				}
				scalefac := make([]int, 39)
				for i := range scalefac {
					scalefac[i] = 7
				}
				scalefac[0] = isP
				iStereo(xr0, xr1, scalefac, &grInfo{scalefacCompress: c.compress}, sfreq, c.ms, 1)
				n := bandInfo[sfreq].longDiff[0]
				for i := range n {
					if xr0[i] != c.want0 || xr1[i] != c.want1 {
						t.Fatalf("line %d: %v, %v; want %v, %v", i, xr0[i], xr1[i], c.want0, c.want1)
					}
				}
				if xr0[n] != 1 || xr1[n] != 0 {
					t.Errorf("line %d: %v, %v; want the next band untouched", n, xr0[n], xr1[n])
				}
			})
		}
	})
}
