package rekordbox

import (
	"bytes"
	"encoding/hex"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DEADBA5E/DEADBEA7/internal/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/internal/phrase"
)

const sampleOutput = `{"sr": 44100, "file_sr": 44100, "length": 8467200, "channels": 2, "bitrate": 0,
 "legacy_bpm": 9199, "bpm": 9200, "key": 19, "key_name": "Em",
 "beats": [[3,9200,423,582],[4,9200,1075,799],[1,9200,1727,17]],
 "phrase_state": 5, "pssi": "505353490000002000000038000000180001000200000000000000c901130000000100010001000000000000000100020003000000000000",
 "cues": [{"Kind": 1, "InMsec": 1727, "InFrame": 259, "InMpegFrame": 129, "InMpegAbs": 20309}],
 "time": {"load": 0.5, "decode": 0.25, "feed": 1, "beat": 2, "key": 0.125, "phrase": 0.75, "cue": 0.5, "total": 5.125}}
`

func TestOutput(t *testing.T) {
	t.Run("parse", func(t *testing.T) {
		for _, tc := range []struct {
			in   string
			name string
		}{
			{sampleOutput, "full"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				r, err := ParseOutput([]byte(tc.in))
				if err != nil {
					t.Fatal(err)
				}
				pssi, _ := hex.DecodeString("505353490000002000000038000000180001000200000000000000c901130000000100010001000000000000000100020003000000000000")
				want := &Result{
					BPM: 9200,
					Beats: []grid.DetailedBeatInfo{
						{BPM: 9200, Frac: 582, Ms: 423, Num: 3}, {BPM: 9200, Frac: 799, Ms: 1075, Num: 4}, {BPM: 9200, Frac: 17, Ms: 1727, Num: 1},
					},
					Channels:       2,
					Cues:           []Cue{{InFrame: 259, InMpegAbs: 20309, InMpegFrame: 129, InMsec: 1727, Kind: 1}},
					FileSampleRate: 44100,
					Key:            19,
					KeyName:        "Em",
					LegacyBPM:      9199,
					Length:         8467200,
					PSSI:           pssi,
					PhraseState:    5,
					SampleRate:     44100,
					Timings: Timings{
						Beat:   2 * time.Second,
						Cue:    500 * time.Millisecond,
						Decode: 250 * time.Millisecond,
						Feed:   time.Second,
						Key:    125 * time.Millisecond,
						Load:   500 * time.Millisecond,
						Phrase: 750 * time.Millisecond,
						Total:  5125 * time.Millisecond,
					},
				}
				if !reflect.DeepEqual(r, want) {
					t.Errorf("got %+v\nwant %+v", r, want)
				}
				if r.Beats[1].Us() != 1075799 {
					t.Errorf("beat 1 at %d µs", r.Beats[1].Us())
				}
				if p, err := r.Phrase(); err != nil || p.EndBeat != 201 || p.Header1D != 0x13 || len(p.Phrases) != 1 || p.Phrases[0].Pos16 != 3 {
					t.Errorf("phrase %+v, %v", p, err)
				}
				if !bytes.Equal(r.PQTZ()[24:32], []byte{0, 3, 0x23, 0xf0, 0, 0, 1, 0xa7}) {
					t.Errorf("PQTZ entry 0 %x", r.PQTZ()[24:32])
				}
			})
		}
	})
	t.Run("reject", func(t *testing.T) {
		for _, tc := range []struct {
			in   string
			name string
			want string
		}{
			{`{"sr": 44100`, "truncated", "parse"},
			{`{"sr": 44100, "beats": []}`, "no-beats", "no sample rate"},
			{`{"sr": 44100, "beats": [[1,9200,0,0]], "pssi": "zz"}`, "bad-pssi", "hex"},
			{`{"sr": 44100, "beats": [[1,9200,0,1000]]}`, "bad-us", "out of range"},
			{`{"sr": 44100, "beats": [[70000,9200,0,0]]}`, "bad-num", "out of range"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := ParseOutput([]byte(tc.in)); err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("error %v, want %q", err, tc.want)
				}
			})
		}
	})
	t.Run("no-phrase", func(t *testing.T) {
		for _, tc := range []struct{ in, name string }{
			{`{"sr": 48000, "beats": [[1,12800,100,0]], "key": -1, "pssi": "", "phrase_state": -1}`, "disabled"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				r, err := ParseOutput([]byte(tc.in))
				if err != nil {
					t.Fatal(err)
				}
				p, err := r.Phrase()
				if r.PSSI != nil || p != nil || err != nil || r.Key != -1 {
					t.Errorf("PSSI %x, phrase %v, err %v, key %d", r.PSSI, p, err, r.Key)
				}
			})
		}
	})
}

func TestPSSI(t *testing.T) {
	t.Run("roundtrip", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			r    phrase.Result
		}{
			{"empty", phrase.Result{EndBeat: 1, Header1C: 1, Mood: 3}},
			{"two", phrase.Result{EndBeat: 401, Header1C: 2, Header1D: 19, Mood: 1, Phrases: []phrase.Phrase{
				{Beat: 1, Kind: 1, Pos16: 3, Pos4: 1, Pos8: 2},
				{Aori: 1, Beat: 65, Beat4: 1, FillIn: 1, FillPos: 377, Judge: 2, Kind: 5, Moriage: 1, Pos16: 6, Pos4: 4, Pos8: 5},
			}}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				b := tc.r.PSSI()
				got, err := ParsePSSI(b)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got.PSSI(), b) {
					t.Errorf("re-packed PSSI %x, want %x", got.PSSI(), b)
				}
				if !reflect.DeepEqual(got.Phrases, tc.r.Phrases) && len(tc.r.Phrases) > 0 {
					t.Errorf("phrases %+v, want %+v", got.Phrases, tc.r.Phrases)
				}
			})
		}
	})
	t.Run("reject", func(t *testing.T) {
		good := (&phrase.Result{Phrases: make([]phrase.Phrase, 2)}).PSSI()
		for _, tc := range []struct {
			b    []byte
			name string
		}{
			{good[:0x10], "short"},
			{good[:len(good)-1], "truncated"},
			{append([]byte("PQTZ"), good[4:]...), "fourcc"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := ParsePSSI(tc.b); err == nil {
					t.Error("accepted")
				}
			})
		}
	})
}

func TestConfig(t *testing.T) {
	t.Run("env", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			o    Options
			want []string
		}{
			{"default", Options{BPMRange: 1}, []string{"FULLH_APP=/A.app/Contents", "FULLH_PRIORKEY=0", "FULLH_RANGE=1"}},
			{"all-off", Options{BPMRange: 4, NoCue: true, NoKey: true, NoPhrase: true, PriorKey: 7}, []string{
				"FULLH_APP=/A.app/Contents", "FULLH_PRIORKEY=7", "FULLH_RANGE=4", "FULLH_NOCUE=1", "FULLH_NOKEY=1", "FULLH_NOPHRASE=1",
			}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got := driverEnv([]string{"HOME=/h", "FULLH_NOKEY=1", "LIBRB=/x.dylib"}, "/A.app", tc.o)
				if want := append([]string{"HOME=/h"}, tc.want...); !slices.Equal(got, want) {
					t.Errorf("env %q, want %q", got, want)
				}
			})
		}
	})
	t.Run("cache", func(t *testing.T) {
		for _, tc := range []struct {
			dir  string
			name string
			ok   bool
		}{
			{"/tmp/deadbea7-cache", "plain", true},
			{"/tmp/rb.app/Contents/cache", "in-bundle", false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				c, err := Config{App: "/A.app", CacheDir: tc.dir}.withDefaults()
				if tc.ok != (err == nil) {
					t.Fatalf("error %v, want ok=%v", err, tc.ok)
				}
				if tc.ok && c.CacheDir != tc.dir {
					t.Errorf("cache dir %s", c.CacheDir)
				}
			})
		}
	})
	t.Run("hash", func(t *testing.T) {
		for _, tc := range []struct{ name string }{{"stable"}} {
			t.Run(tc.name, func(t *testing.T) {
				if a, b := sourceHash(), sourceHash(); a != b || len(a) != 12 {
					t.Errorf("source hash %q, %q", a, b)
				}
			})
		}
	})
}
