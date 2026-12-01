package cue

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/flac"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/mp3"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/mpg123"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/resample"
	"github.com/cockroachdb/errors"
)

type collectionJob struct {
	Grid    [][2]int         `json:"grid"`
	ID      string           `json:"id"`
	KBase   int              `json:"kbase"`
	Mood    int              `json:"mood"`
	Path    string           `json:"path"`
	Phrases [][2]int         `json:"phrases"`
	Want    []map[string]any `json:"want"`
}

func decodeLegacy(path string) (L, R []float32, sr int, err error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3":
		d, err := mp3.DecodeFile(path, mpg123.Open)
		if err != nil {
			return nil, nil, 0, err
		}
		L, R, sr = d.L, d.R, d.Info.SampleRate
	case ".flac":
		if L, R, sr, err = flac.DecodeFile(path); err != nil {
			return nil, nil, 0, err
		}
	default:
		return nil, nil, 0, errors.Newf("%s: not MP3 or FLAC", path)
	}
	if t := resample.DecodeRate(sr); t != sr {
		L, R, err = resample.Track(L, R, sr, t)
		sr = t
	}
	return L, R, sr, err
}

func (j collectionJob) want() string {
	var rows []Row
	for _, w := range j.Want {
		i := func(k string) int { return int(w[k].(float64)) }
		rows = append(rows, Row{Color: i("Color"), ColorTableIndex: i("ColorTableIndex"), Comment: w["Comment"].(string),
			InFrame: i("InFrame"), InMpegAbs: i("InMpegAbs"), InMpegFrame: i("InMpegFrame"), InMsec: i("InMsec"),
			Kind: i("Kind"), OutMsec: i("OutMsec")})
	}
	return rowsString(rows)
}

func TestCollection(t *testing.T) {
	if testing.Short() {
		t.Skip("decodes and analyses every track of the job list")
	}
	t.Run("db", func(t *testing.T) {
		for _, tc := range []struct{ env, name string }{{env: "RB_CUE_COLLECTION", name: "latest-generation"}} {
			t.Run(tc.name, func(t *testing.T) {
				jf := os.Getenv(tc.env)
				if jf == "" {
					t.Skipf("set %s to a job list of the collection's auto cues (doc/spec/11-autocue.md §10)", tc.env)
				}
				b, err := os.ReadFile(jf)
				if err != nil {
					t.Fatal(err)
				}
				var jobs []collectionJob
				if err := json.Unmarshal(b, &jobs); err != nil {
					t.Fatal(err)
				}
				m := openModels(t)
				var ok, windows atomic.Int64
				ch := make(chan collectionJob)
				var wg sync.WaitGroup
				for range 4 {
					wg.Go(func() {
						for j := range ch {
							L, R, sr, err := decodeLegacy(j.Path)
							if err != nil {
								t.Errorf("%s: %v", j.ID, err)
								continue
							}
							in := Input{KBase: j.KBase, L: Fed(L), Mood: j.Mood, Path: j.Path, R: Fed(R), SR: sr}
							for _, g := range j.Grid {
								in.Grid = append(in.Grid, BeatRef{Ms: g[1], Num: g[0]})
							}
							for _, p := range j.Phrases {
								in.Phrases = append(in.Phrases, Phrase{Beat: p[0], Kind: p[1]})
							}
							r, err := Analyze(m, in)
							if err != nil {
								t.Errorf("%s: %v", j.ID, err)
								continue
							}
							if got, want := rowsString(r.Rows), j.want(); got != want {
								t.Errorf("%s: rows %s, DB %s", j.ID, got, want)
								continue
							}
							ok.Add(1)
							windows.Add(int64(len(r.Detail.Features)))
						}
					})
				}
				for _, j := range jobs {
					ch <- j
				}
				close(ch)
				wg.Wait()
				t.Logf("rows = DB %d/%d (%d phrase windows)", ok.Load(), len(jobs), windows.Load())
			})
		}
	})
}
