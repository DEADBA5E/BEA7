//go:build darwin && arm64 && cgo

package loudness

import (
	"math"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/fp/applelibm"
)

func TestKTanApple(t *testing.T) {
	t.Run("rates", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			sr   int
		}{{name: "44100", sr: 44100}, {name: "48000", sr: 48000}} {
			t.Run(tc.name, func(t *testing.T) {
				want := [2]uint64{
					math.Float64bits(applelibm.Tan(kShelfArg / float64(tc.sr))),
					math.Float64bits(applelibm.Tan(kHighArg / float64(tc.sr))),
				}
				if got := kTan[tc.sr]; got != want {
					t.Errorf("kTan[%d] = %#x, Apple tan %#x", tc.sr, got, want)
				}
			})
		}
	})
}
