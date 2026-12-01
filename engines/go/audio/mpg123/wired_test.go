package mpg123_test

import (
	"path/filepath"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/mp3"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/mpg123"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/pcm"
	"github.com/DEADBA5E/DEADBEA7/internal/fixture"
	"github.com/DEADBA5E/DEADBEA7/internal/golden"
)

func TestWired(t *testing.T) {
	if testing.Short() {
		t.Skip("decodes 16 whole tracks")
	}
	dir := fixture.Wired(t)
	t.Run("reader", func(t *testing.T) {
		for _, id := range []string{
			"110014017", "15495181", "17765000", "186220684", "209453219", "230060979", "241389004", "258455905",
			"2905472", "3151758", "64852368", "69443345", "72790926", "75837571", "76160460", "79570927",
		} {
			t.Run(id, func(t *testing.T) {
				t.Parallel()
				g, _ := golden.WiredTrack(id)
				want, _ := golden.WiredStages(id)
				d, err := mp3.DecodeFile(filepath.Join(dir, g.File), mpg123.Open)
				if err != nil {
					t.Fatal(err)
				}
				if got := fixture.SHA256(pcmBytes(pcm.Interleave(d.L, d.R))); got != want.PCM || len(d.L) != want.Samples {
					t.Errorf("PCM sha256 %s (%d samples), want %s (%d)", got, len(d.L), want.PCM, want.Samples)
				}
			})
		}
	})
}

func pcmBytes(v []int16) []byte {
	b := make([]byte, 2*len(v))
	for i, s := range v {
		b[2*i], b[2*i+1] = byte(s), byte(s>>8)
	}
	return b
}
