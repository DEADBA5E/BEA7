package uba

import (
	"math"
	"slices"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/internal/beat/beattest"
)

func coefficients(f *Biquad2D) []float64 { return []float64{f.B0, f.B1, f.B2, f.A0, f.A1, f.A2} }

func beatPositions(sr, bpmX100, seconds int) []int32 {
	var pos []int32
	for k := 0; k*sr*6000/bpmX100 < sr*seconds; k++ {
		pos = append(pos, int32(k*sr*6000/bpmX100))
	}
	return pos
}

func TestUnitBeatAdjust(t *testing.T) {
	t.Run("rates", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			ok   bool
			sr   int32
		}{
			{name: "22050", sr: 22050},
			{name: "32000", sr: 32000},
			{name: "44100", ok: true, sr: 44100},
			{name: "48000", ok: true, sr: 48000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := Create(tc.sr, 1000); (err == nil) != tc.ok {
					t.Errorf("Create(%d): err %v", tc.sr, err)
				}
			})
		}
	})
	t.Run("filters", func(t *testing.T) {
		for _, tc := range []struct {
			coefficients func() []float64
			name         string
			want         string
		}{
			{coefficients: func() []float64 { return coefficients(NewHighPass2D(2000, 11025)) }, name: "hp2d-2000-11025", want: "88eea710acdb3cfc"},
			{coefficients: func() []float64 { return coefficients(NewLowPass2D(1000, 12000)) }, name: "lp2d-1000-12000", want: "561d30b45532fffe"},
			{coefficients: func() []float64 { return coefficients(NewLowPass2D(150, 44100)) }, name: "lp2d-150-44100", want: "a4b44dc48abe9810"},
			{coefficients: func() []float64 { return coefficients(NewLowPass2D(25, 11025)) }, name: "lp2d-25-11025", want: "a2641b590a59d50c"},
			{coefficients: func() []float64 { return coefficients(NewLowPass2D(5, 375)) }, name: "lp2d-5-375", want: "b5ad968cf42d750b"},
			{coefficients: func() []float64 {
				f := NewHighPass1D(0.5, 44100.0/128)
				return []float64{f.B0, f.B1, f.A0, f.A1}
			}, name: "hp1d-0.5-344.53125", want: "5a621f82824466f0"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := beattest.Digest(tc.coefficients()); got != tc.want {
					t.Errorf("coefficients %v: digest %s, want %s", tc.coefficients(), got, tc.want)
				}
			})
		}
	})
	t.Run("click", func(t *testing.T) {
		for _, tc := range []struct {
			all, high, low string
			bpmX100        int
			f10, f1c       int32
			name           string
			offset         int32
			sr             int32
			wave           uint64
		}{
			{all: "2063c70f178ee3f8", bpmX100: 12000, f10: 132300, f1c: 132299, high: "cdb55d2208752013", low: "aa8def053abcf0e7", name: "120bpm-44100", offset: 176400, sr: 44100, wave: 0x40d8884000000000},
			{all: "ffc63ebe303a31c7", bpmX100: 12800, f10: 144000, f1c: 143999, high: "8c381f7207dcc438", low: "42fb4e099f265a8f", name: "128bpm-48000", offset: 202500, sr: 48000, wave: 0x40b66a0000000000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				pcm := append(make([]int16, 2*int(tc.sr)*6), beattest.Click(int(tc.sr), tc.bpmX100, 6)...)
				total := int32(len(pcm)/2 - 1)
				u, err := Create(tc.sr, total)
				if err != nil {
					t.Fatal(err)
				}
				u.FeedAnalyzerBlocks(pcm, total, tc.sr)
				if u.F10 != tc.f10 || u.F1c != tc.f1c {
					t.Errorf("f10 %d f1c %d, want %d %d", u.F10, u.F1c, tc.f10, tc.f1c)
				}
				for _, env := range []struct {
					got  []int16
					want string
				}{{got: u.F70, want: tc.high}, {got: u.F78, want: tc.low}, {got: u.F80, want: tc.all}} {
					if got := beattest.Digest(env.got); got != env.want {
						t.Errorf("envelope digest %s, want %s", got, env.want)
					}
				}
				pos := beatPositions(int(tc.sr), tc.bpmX100, 12)
				bpm := float32(tc.bpmX100) / 100
				if off, _ := GetOffsetCalc(pos, bpm, tc.sr, u); off != tc.offset {
					t.Errorf("offset %d, want %d", off, tc.offset)
				}
				table := make([]int32, len(pos))
				for i, p := range pos {
					table[i] = p / 4
				}
				u.F58 = [][]int32{table}
				if got := math.Float64bits(u.ManageWave(int32(len(table)), 0, -7.5)); got != tc.wave {
					t.Errorf("manageWave %#x, want %#x", got, tc.wave)
				}
			})
		}
	})
	t.Run("wired", func(t *testing.T) {
		if testing.Short() {
			t.Skip("16 whole-track stage dumps")
		}
		for _, id := range []string{
			"110014017", "15495181", "17765000", "186220684", "209453219", "230060979", "241389004", "258455905",
			"2905472", "3151758", "64852368", "69443345", "72790926", "75837571", "76160460", "79570927",
		} {
			t.Run(id, func(t *testing.T) {
				tr := beattest.Stage(t, "wired", id)
				sr, total := int32(tr.Int("sr")), int32(tr.Int("n")-1)
				u, err := Create(sr, total)
				if err != nil {
					t.Fatal(err)
				}
				u.FeedAnalyzerBlocks(tr.I16(t, "pcm.s16")[:2*total], total, sr)
				for _, env := range []struct {
					got  []int16
					name string
				}{{got: u.F70, name: "ba2_pdata_high.i16"}, {got: u.F78, name: "ba2_pdata_low.i16"}, {got: u.F80, name: "ba2_pdata_all.i16"}} {
					if want := tr.I16(t, env.name); !slices.Equal(env.got, want) {
						t.Errorf("%s differs (len %d, want %d)", env.name, len(env.got), len(want))
					}
				}
				want := tr.Map("uba")
				for k, v := range map[string]int64{
					"f_08": int64(u.F08), "f_0c": int64(u.F0c), "f_10": int64(u.F10), "f_14": int64(u.F14),
					"f_18": int64(u.F18), "f_1c": int64(u.F1c), "f_20": int64(u.F20), "f_28": u.F28,
				} {
					if want[k] != v {
						t.Errorf("%s = %d, want %d", k, v, want[k])
					}
				}
				var pos []int32
				for _, b := range tr.Records(t, "ba2_uem.bin") {
					pos = append(pos, b.Pos)
				}
				if off, _ := GetOffsetCalc(pos, tr.F32Bits("legacy_bpm_bits"), sr, u); int(off) != tr.Int("offset") {
					t.Errorf("offset %d, want %d", off, tr.Int("offset"))
				}
			})
		}
	})
}
