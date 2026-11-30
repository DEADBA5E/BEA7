//go:build darwin && arm64 && cgo

package phrase

import (
	"bytes"
	"os"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/internal/fp/applelibm"
)

type appleLibm struct{}

func (appleLibm) Cos(x float64) float64               { return applelibm.Cos(x) }
func (appleLibm) Exp2(x float64) float64              { return applelibm.Exp2(x) }
func (appleLibm) Sin(x float64) float64               { return applelibm.Sin(x) }
func (appleLibm) Sincos(x float64) (float64, float64) { return applelibm.Sincos(x) }
func (appleLibm) Tan(x float64) float64               { return applelibm.Tan(x) }

func recordLibm() map[int]libmStream {
	m := map[int]libmStream{}
	for _, sr := range supportedRates {
		lm := &libm{live: appleLibm{}}
		buildConsts(float64(sr), lm)
		m[sr] = libmStream{hash: lm.h.s, res: lm.rec}
	}
	return m
}

func TestAppleLibm(t *testing.T) {
	t.Run("table", func(t *testing.T) {
		live := recordLibm()
		for _, tc := range []struct {
			name string
			sr   int
		}{{"44100", 44100}, {"48000", 48000}} {
			t.Run(tc.name, func(t *testing.T) {
				s, err := loadStreams()
				if err != nil {
					t.Fatal(err)
				}
				got, want := s[tc.sr], live[tc.sr]
				if got.hash != want.hash || got.len() != want.len() {
					t.Fatalf("embedded hash %x, %d values; Apple libm %x, %d values", got.hash, got.len(), want.hash, want.len())
				}
				if !bytes.Equal(got.res, want.res) {
					t.Fatal("embedded values differ from Apple libm")
				}
			})
		}
	})
	t.Run("dump", func(t *testing.T) {
		for _, tc := range []struct{ env, name string }{{"RB_DUMP", "libm_phrase.bin"}} {
			t.Run(tc.name, func(t *testing.T) {
				path := os.Getenv(tc.env)
				if path == "" {
					t.Skip("set RB_DUMP=<path> to write the fixed-input libm table")
				}
				if err := os.WriteFile(path, encodeStreams(recordLibm()), 0o644); err != nil {
					t.Fatal(err)
				}
			})
		}
	})
}
