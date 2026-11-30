package phrase

import (
	"encoding/hex"
	"testing"
)

func pssiHex(t *testing.T, r *Result, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if r == nil {
		return ""
	}
	return hex.EncodeToString(r.PSSI())
}

func TestAnalyze(t *testing.T) {
	t.Run("synthetic", func(t *testing.T) {
		for _, tc := range []struct {
			key        int
			name, pssi string
			spec       synthSpec
		}{
			{
				name: "300bpm-7s",
				pssi: "5053534900000020000000500000001800020002000000000000002300010000000100010001000000000000000000000000000000000000000200110009000000000000000000000000000000000000",
				spec: synthSpec{bpm100: 30000, firstMs: 120, firstNum: 1, seconds: 7, seed: 106, sr: 44100},
			},
			{name: "too-short", spec: synthSpec{bpm100: 12000, firstMs: 100, firstNum: 1, seconds: 10, seed: 5, sr: 44100}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				L, R, beats := synth(tc.spec)
				r, err := Analyze(L, R, tc.spec.sr, beats, tc.spec.bpm100, tc.key)
				if got := pssiHex(t, r, err); got != tc.pssi {
					t.Errorf("PSSI %s, want %s", got, tc.pssi)
				}
			})
		}
	})
	t.Run("errors", func(t *testing.T) {
		beats := make([]Beat, 16)
		for i := range beats {
			beats[i] = Beat{Ms: 100 + 500*i, Num: i%4 + 1, Tempo100: 12000}
		}
		pcm := make([]float32, 44100)
		for _, tc := range []struct {
			beats []Beat
			name  string
			sr    int
		}{
			{beats: beats, name: "sample-rate", sr: 22050},
			{beats: beats[:7], name: "few-beats", sr: 44100},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if r, err := Analyze(pcm, nil, tc.sr, tc.beats, 12000, 0); err == nil {
					t.Errorf("no error (result %v)", r)
				}
			})
		}
	})
}

func TestExtract(t *testing.T) {
	t.Run("synthetic", func(t *testing.T) {
		for _, tc := range []struct {
			beatPos, firstMs, key int
			features, name        string
			spec                  synthSpec
		}{
			{
				beatPos: 3, features: "a1fd5d7b58b2d6527aa58fdc6f77dbb89b09f22d40c52fa264427340b3e9723c", firstMs: 120, key: 14, name: "48000",
				spec: synthSpec{bpm100: 30000, firstMs: 120, firstNum: 3, seconds: 7, seed: 106, sr: 48000},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				L, R, _ := synth(tc.spec)
				f, err := extract(L, R, tc.spec.sr, len(L), tc.spec.bpm100, tc.firstMs, tc.beatPos, tc.key)
				if err != nil || f == nil {
					t.Fatalf("extract: %v (nil: %v)", err, f == nil)
				}
				if got := digest(f); got != tc.features {
					t.Errorf("features digest %s, want %s", got, tc.features)
				}
			})
		}
	})
	t.Run("errors", func(t *testing.T) {
		pcm := make([]float32, 1000)
		for _, tc := range []struct {
			name  string
			total int
		}{{"short-pcm", 1001}, {"empty", 0}} {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := extract(pcm, pcm, 44100, tc.total, 12000, 100, 1, 0); err == nil {
					t.Error("no error")
				}
			})
		}
	})
}

func TestJudge(t *testing.T) {
	t.Run("plans", func(t *testing.T) {
		for _, tc := range []struct {
			name, pssi string
			plan       songPlan
		}{
			{
				name: "high",
				plan: songPlan{beatPos: 1, bpm100: 14192, firstMs: 1328, sections: []songSection{{2, 1, 1, 1, 5, 2}, {2, 0, 0, 1, 7, 1}, {16, 2, 1, 0, 5, 1}, {4, 0, 0, 2, 6, 1}, {8, 1, 2, 2, 6, 1}, {4, 1, 1, 1, 0, 2}, {8, 2, 0, 0, 6, 0}, {4, 1, 1, 2, 7, 1}}, seed: 16301509581144685335},
				pssi: "5053534900000020000000c8000000180007000100000000000000c100010000000100010001000000000000000000000000000000000000000200110002000000010001002100310041000000000000000300510005000100000000000000000000000000000000000400610005000100000000000000000000000000000000000500810003000000000000000000000000000000000000000600910003000000000000000000000000000000000000000700b10006000100000000000000000000000000000000",
			},
			{
				name: "mid",
				plan: songPlan{beatPos: 2, bpm100: 9227, firstMs: 810, sections: []songSection{{2, 2, 1, 0, 2, 1}, {16, 2, 2, 0, 3, 2}, {2, 2, 1, 0, 1, 1}, {8, 2, 0, 0, 6, 0}, {1, 2, 1, 1, 3, 1}, {4, 2, 1, 1, 0, 1}}, seed: 702981055388416668},
				pssi: "5053534900000020000000b000000018000600020000000000000086010100000001000100010000000000000000000000000000000000000002000a00020000000000000000000000000000000000000003003200030000000000000000000000000000000000000004004a000400000000000000000000000000000000000000050052000900000000000000000000000000000000000000060072000a000000000000000000000000000000000000",
			},
			{
				name: "low",
				plan: songPlan{beatPos: 2, bpm100: 14341, firstMs: 1315, sections: []songSection{{8, 0, 2, 0, 10, 0}, {16, 0, 2, 0, 5, 0}}, seed: 6448022889656093767},
				pssi: "5053534900000020000000b000000018000600030000000000000062010100000001000100010000000000000000000000000000000000000002000600010000000000000000000000000000000000000003000e0002000000000000000000000000000000000000000400220009000000000000000000000000000000000000000500360009000000000000000000000000000000000000000600420009000000000000000000000000000000000000",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				r, err := judge(tc.plan.features())
				if got := pssiHex(t, r, err); got != tc.pssi {
					t.Errorf("PSSI %s, want %s", got, tc.pssi)
				}
			})
		}
	})
}

func TestGridInputs(t *testing.T) {
	grid := func(firstMs, num, tempo100 int) []Beat {
		b := make([]Beat, 8)
		for i := range b {
			b[i] = Beat{Ms: firstMs + 500*i, Num: (num-1+i)%4 + 1, Tempo100: tempo100}
		}
		return b
	}
	t.Run("first-beat", func(t *testing.T) {
		for _, tc := range []struct {
			beatPos, bpm100, firstMs int
			beats                    []Beat
			name                     string
		}{
			{beatPos: 1, beats: grid(100, 1, 12000), bpm100: 12000, firstMs: 100, name: "downbeat"},
			{beatPos: 4, beats: grid(100, 2, 12000), bpm100: 12000, firstMs: 100, name: "beat-2"},
			{beatPos: 3, beats: grid(100, 3, 12000), bpm100: 12000, firstMs: 100, name: "beat-3"},
			{beatPos: 2, beats: grid(100, 4, 12000), bpm100: 12000, firstMs: 100, name: "beat-4"},
			{beatPos: 1, beats: grid(100, 0, 12000), bpm100: 12000, firstMs: 100, name: "no-number"},
			{beatPos: 4, beats: grid(700, 1, 12100), bpm100: 12000, firstMs: 200, name: "shift-back"},
			{beatPos: 2, beats: grid(700, 3, 12100), bpm100: 12000, firstMs: 200, name: "shift-back-beat-3"},
			{beatPos: 1, beats: grid(1100, 1, 12100), bpm100: 12000, firstMs: 1100, name: "beyond-two-periods"},
			{beatPos: 1, beats: grid(700, 1, 12000), bpm100: 12000, firstMs: 700, name: "same-tempo"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				firstMs, beatPos, err := gridInputs(tc.beats, tc.bpm100)
				if err != nil || firstMs != tc.firstMs || beatPos != tc.beatPos {
					t.Errorf("got (%d, %d, %v), want (%d, %d)", firstMs, beatPos, err, tc.firstMs, tc.beatPos)
				}
			})
		}
	})
}

func TestPSSI(t *testing.T) {
	t.Run("pack", func(t *testing.T) {
		for _, tc := range []struct {
			name, want string
			r          Result
		}{
			{
				name: "empty",
				r:    Result{EndBeat: 300, Header1C: 1, Header1D: 1, Mood: 3},
				want: "5053534900000020000000200000001800000003000000000000012c01010000",
			},
			{
				name: "flags",
				r: Result{EndBeat: 0x1234, Mood: 1, Phrases: []Phrase{
					{Aori: 7, Beat: 1, Beat4: 2, FillIn: 3, FillPos: 0x111, Judge: 4, Kind: 2, Moriage: 5, Pos16: 8, Pos4: 6, Pos8: 7},
				}},
				want: "5053534900000020000000380000001800010001000000000000123400000000" +
					"000100010002000100010004000600070008000100010111",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := hex.EncodeToString(tc.r.PSSI()); got != tc.want {
					t.Errorf("got %s, want %s", got, tc.want)
				}
			})
		}
	})
}
