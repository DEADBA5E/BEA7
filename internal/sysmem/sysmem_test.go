package sysmem

import (
	"runtime"
	"testing"
)

func TestAvailable(t *testing.T) {
	t.Run("plausible", func(t *testing.T) {
		if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
			t.Skip("memory is unknown on", runtime.GOOS)
		}
		if got := Available(); got < 64<<20 || got > 1<<50 {
			t.Errorf("Available() = %d, want a plausible number of bytes", got)
		}
	})
}
