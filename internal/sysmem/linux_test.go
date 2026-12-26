package sysmem

import (
	"path/filepath"
	"testing"
)

func TestLinuxAvailable(t *testing.T) {
	const mb = 1 << 20
	t.Run("fixtures", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			want uint64
		}{
			{"unlimited", 8 << 30},
			{"v2-root", 512 * mb},
			{"v2-nested", 1024 * mb},
			{"v2-host-path", 512 * mb},
			{"v1", 524 * mb},
			{"meminfo-less", 256 * mb},
			{"absent", 0},
		} {
			if got := linuxAvailable(filepath.Join("testdata", tc.name)); got != tc.want {
				t.Errorf("%s: %d MB, want %d MB", tc.name, got/mb, tc.want/mb)
			}
		}
	})
}
