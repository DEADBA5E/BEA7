package cli

import (
	"testing"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/library"
)

func TestLimits(t *testing.T) {
	const gb = 1 << 30
	track := library.TrackMemory(0)
	t.Run("jobs", func(t *testing.T) {
		for _, tc := range []struct {
			cores  int
			env    string
			flag   int
			jobs   int
			memory int64
			name   string
			per    int
		}{
			{cores: 10, jobs: 10, memory: 24 * gb, name: "cores"},
			{cores: 10, jobs: 3, memory: 24 * gb, name: "rekordbox-engine", per: 3},
			{cores: 2, jobs: 1, memory: 24 * gb, name: "rekordbox-engine-few-cores", per: 3},
			{cores: 12, jobs: 2, memory: 2 * track, name: "memory"},
			{cores: 12, jobs: 1, memory: track / 2, name: "little-memory"},
			{cores: 1, jobs: 1, memory: 24 * gb, name: "one-core"},
			{cores: 9, jobs: 9, name: "unknown-memory"},
			{cores: 1, env: "7", jobs: 7, memory: track / 2, name: "env"},
			{cores: 1, env: "7", flag: 5, jobs: 5, name: "flag-over-env"},
		} {
			l, err := limitsFor(tc.flag, tc.env, tc.cores, max(tc.per, 1), tc.memory)
			if err != nil || l.jobs != tc.jobs || l.memory != tc.memory {
				t.Errorf("%s: limits %+v, %v; want %d jobs, %d bytes", tc.name, l, err, tc.jobs, tc.memory)
			}
		}
	})
	t.Run("cores-per-track", func(t *testing.T) {
		for _, tc := range []struct {
			engines []analyze.Backend
			want    int
		}{
			{[]analyze.Backend{analyze.Go}, 1},
			{[]analyze.Backend{analyze.Rekordbox}, 3},
			{[]analyze.Backend{analyze.Go, analyze.Backend("ml")}, 3},
		} {
			if got := coresPerTrack(tc.engines); got != tc.want {
				t.Errorf("%v: %d cores per track, want %d", tc.engines, got, tc.want)
			}
		}
	})
	t.Run("go-memory-limit", func(t *testing.T) {
		for _, tc := range []struct {
			memory, want int64
		}{
			{track / 4, track},
			{24 * gb, 24 * gb},
		} {
			if got := (limits{memory: tc.memory}).goMemoryLimit(); got != tc.want {
				t.Errorf("%d bytes free: Go memory limit %d, want %d", tc.memory, got, tc.want)
			}
		}
	})
	t.Run("usage", func(t *testing.T) {
		for _, tc := range []struct {
			env  string
			flag int
		}{
			{env: "lots"},
			{env: "0"},
			{flag: -1},
		} {
			if l, err := limitsFor(tc.flag, tc.env, 4, 1, 4*gb); err == nil {
				t.Errorf("-jobs %d, %s=%q: limits %+v, want a usage error", tc.flag, EnvJobs, tc.env, l)
			}
		}
	})
}
