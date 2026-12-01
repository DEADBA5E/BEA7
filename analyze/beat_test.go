package analyze

import (
	"testing"

	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/grid"
)

func TestNewResult(t *testing.T) {
	t.Run("microseconds", func(t *testing.T) {
		for name, tc := range map[string]struct {
			beat grid.DetailedBeatInfo
			want int64
		}{
			"past-2^32µs": {beat: grid.DetailedBeatInfo{BPM: 12800, Frac: 7, Ms: 5_000_000, Num: 2}, want: 5_000_000_007},
			"start":       {beat: grid.DetailedBeatInfo{BPM: 12800, Frac: 582, Ms: 423, Num: 1}, want: 423582},
		} {
			t.Run(name, func(t *testing.T) {
				if got := newResult("", 12800, []grid.DetailedBeatInfo{tc.beat}).Beats[0].Us; got != tc.want {
					t.Fatalf("Us = %d, want %d", got, tc.want)
				}
			})
		}
	})
}
