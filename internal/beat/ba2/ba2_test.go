package ba2

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/internal/beat/beattest"
	"github.com/DEADBA5E/DEADBEA7/internal/beat/uba"
)

func fromRecords(in []beattest.Record) []BeatInfo {
	out := make([]BeatInfo, len(in))
	for i, r := range in {
		out[i] = BeatInfo{Band: r.Band, C: r.C, F4: math.Float32frombits(r.X4), Flag: r.Flag, Iv: r.Iv, Pos: r.Pos}
	}
	return out
}

func toRecords(in []BeatInfo) []beattest.Record {
	out := make([]beattest.Record, len(in))
	for i, b := range in {
		out[i] = beattest.Record{Band: b.Band, C: b.C, Flag: b.Flag, Iv: b.Iv, Pos: b.Pos, X4: math.Float32bits(b.F4)}
	}
	return out
}

func diffBeats(got, want []BeatInfo) string {
	for i := range min(len(got), len(want)) {
		if toRecords(got[i : i+1])[0].Bits() != toRecords(want[i : i+1])[0].Bits() {
			return fmt.Sprintf("beat %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	if len(got) != len(want) {
		return fmt.Sprintf("%d beats, want %d", len(got), len(want))
	}
	return ""
}

func checkInputs(t *testing.T, tr beattest.Track, in *Inputs) {
	t.Helper()
	if int(in.Total) != tr.Int("total") {
		t.Errorf("total %d, want %d", in.Total, tr.Int("total"))
	}
	if d := diffBeats(in.Beats, fromRecords(tr.Records(t, "ba2_cand.bin"))); d != "" {
		t.Errorf("candidates: %s", d)
	}
	for _, env := range []struct {
		got  []int16
		name string
	}{
		{got: in.PdataLow, name: "ba2_pdata_low.i16"},
		{got: in.UBA.F80, name: "ba2_pdata_all.i16"},
		{got: in.UBA.F70, name: "ba2_pdata_high.i16"},
		{got: in.UEMEnv, name: "ba2_uem_env.i16"},
	} {
		if !slices.Equal(env.got, tr.I16(t, env.name)) {
			t.Errorf("%s differs", env.name)
		}
	}
	for i, v := range tr.Meta["sensor_hist"].([]any) {
		if int32(v.(float64)) != in.Sensor.Hist[i] {
			t.Errorf("hist[%d] = %d, want %v", i, in.Sensor.Hist[i], v)
			break
		}
	}
}

func TestAnalyzer(t *testing.T) {
	t.Run("rates", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			ok   bool
			sr   int32
		}{
			{name: "32000", sr: 32000},
			{name: "44100", ok: true, sr: 44100},
			{name: "48000", ok: true, sr: 48000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := FrontEnd(make([]int16, 2*tc.sr), tc.sr, Options{}); (err == nil) != tc.ok {
					t.Errorf("FrontEnd at %d Hz: err %v", tc.sr, err)
				}
			})
		}
	})
	t.Run("scale", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			want int16
			x    uint32
		}{
			{name: "zero", want: 0, x: 0x00000000},
			{name: "one", want: 32767, x: 0x3f800000},
			{name: "minus-one", want: -32768, x: 0xbf800000},
			{name: "half", want: 16384, x: 0x3f000000},
			{name: "lsb", want: 1, x: 0x38000000},
			{name: "minus-lsb", want: -1, x: 0xb8000000},
			{name: "half-lsb", want: 0, x: 0x37800000},
			{name: "minus-1.5-lsb", want: -1, x: 0xb8400000},
			{name: "clip", want: 32767, x: 0x3fc00000},
			{name: "minus-clip", want: -32768, x: 0xbfc00000},
			{name: "inf", want: 32767, x: 0x7f800000},
			{name: "minus-inf", want: -32768, x: 0xff800000},
			{name: "nan", want: -32768, x: 0x7fc00000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := ToInt16Scale(math.Float32frombits(tc.x)); got != tc.want {
					t.Errorf("ToInt16Scale(%v) = %d, want %d", math.Float32frombits(tc.x), got, tc.want)
				}
			})
		}
	})
	t.Run("click", func(t *testing.T) {
		for _, tc := range []struct {
			all, cand, high, hist, low, out, uem, uemEnv string
			bpm                                          uint32
			bpmX100                                      int
			hendou                                       bool
			name                                         string
			offset                                       int32
			other                                        bool
			seconds                                      int
			sr                                           int32
			varied                                       bool
		}{
			{all: "983b8351692f42a9", bpm: 0x42f00000, bpmX100: 12000, cand: "ce20d5a7245a0cea", hendou: true, high: "0ce7f049f2bd45b8", hist: "f882aed4c1d002d3", low: "ace78d08c8ec9cb5", name: "120bpm-44100", offset: 0, other: false, out: "c0a148840cca0e95", seconds: 5, sr: 44100, uem: "c0a148840cca0e95", uemEnv: "2f1143ea567e7549", varied: false},
			{all: "8523d5eb9f30022f", bpm: 0x432d4ccd, bpmX100: 17400, cand: "c18619e6dea1f8c4", hendou: true, high: "c6e7e4d2d79c3318", hist: "0fb682845d4ace3c", low: "451a316fa46f0a06", name: "174bpm-44100", offset: 15268, other: false, out: "50d1c7240dd33f38", seconds: 5, sr: 44100, uem: "50d1c7240dd33f38", uemEnv: "4bec51cb93e7a3dd", varied: false},
			{all: "1555f42a09f06e91", bpm: 0x43000000, bpmX100: 12800, cand: "4aaa395db0c71003", hendou: true, high: "1555f42a09f06e91", hist: "e63821b4043eb8f2", low: "1555f42a09f06e91", name: "128bpm-48000-dynamic", offset: 0, other: false, out: "bfbe4812e354233d", seconds: 5, sr: 48000, uem: "bfbe4812e354233d", uemEnv: "d5983b10b27b2c17", varied: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				pcm := append(make([]int16, 2*int(tc.sr)*2), beattest.Click(int(tc.sr), tc.bpmX100, tc.seconds)...)
				in, err := FrontEnd(pcm, tc.sr, Options{Varied: tc.varied})
				if err != nil {
					t.Fatal(err)
				}
				for _, d := range []struct {
					got, name, want string
				}{
					{got: beattest.Digest(toRecords(in.Beats)), name: "candidates", want: tc.cand},
					{got: beattest.Digest(in.PdataLow), name: "low envelope", want: tc.low},
					{got: beattest.Digest(in.UBA.F80), name: "all envelope", want: tc.all},
					{got: beattest.Digest(in.UBA.F70), name: "high envelope", want: tc.high},
					{got: beattest.Digest(in.UEMEnv), name: "envelope maker envelope", want: tc.uemEnv},
					{got: beattest.Digest(in.Sensor.Hist), name: "tempo histogram", want: tc.hist},
				} {
					if d.got != d.want {
						t.Errorf("%s digest %s, want %s", d.name, d.got, d.want)
					}
				}
				r := AnalyzeBeatInfo(in.Beats, in.SR, in.Total, in.PdataLow, 32)
				if math.Float32bits(r.Bpm) != tc.bpm || r.Hendou != tc.hendou || r.Other != tc.other {
					t.Errorf("bpm %#x hendou %v other %v, want %#x %v %v", math.Float32bits(r.Bpm), r.Hendou, r.Other, tc.bpm, tc.hendou, tc.other)
				}
				if got := beattest.Digest(toRecords(r.Beats)); got != tc.out {
					t.Errorf("beat digest %s, want %s", got, tc.out)
				}
				uem, err := FromEnvelope(in.UEMEnv, in.SR, in.Total)
				if err != nil {
					t.Fatal(err)
				}
				beats, err := uem.Analyze(r.Bpm, slices.Clone(r.Beats), tc.varied)
				if err != nil {
					t.Fatal(err)
				}
				if got := beattest.Digest(toRecords(beats)); got != tc.uem {
					t.Errorf("envelope maker digest %s, want %s", got, tc.uem)
				}
				if off, _ := uba.GetOffsetCalc(positions(beats), r.Bpm, in.SR, in.UBA); off != tc.offset {
					t.Errorf("offset %d, want %d", off, tc.offset)
				}
			})
		}
	})
	t.Run("wired", func(t *testing.T) {
		if testing.Short() {
			t.Skip("16 whole-track front ends")
		}
		for _, id := range []string{
			"110014017", "15495181", "17765000", "186220684", "209453219", "230060979", "241389004", "258455905",
			"2905472", "3151758", "64852368", "69443345", "72790926", "75837571", "76160460", "79570927",
		} {
			t.Run(id, func(t *testing.T) {
				tr := beattest.Stage(t, "wired", id)
				in, err := FrontEnd(tr.I16(t, "pcm.s16"), int32(tr.Int("sr")), Options{})
				if err != nil {
					t.Fatal(err)
				}
				checkInputs(t, tr, in)
				if in.Arg4 != 4 || in.Arg5 != 16 || in.Arg6 != 12 || in.NBands != 6 {
					t.Errorf("BeatInfoAnalyzer arguments %d %d %d %d", in.NBands, in.Arg4, in.Arg5, in.Arg6)
				}
			})
		}
	})
	t.Run("synth", func(t *testing.T) {
		if testing.Short() {
			t.Skip("synthetic stage dumps, up to a minute of audio each")
		}
		for _, id := range []string{
			"click120_44k", "click128_48k", "click128_48k_varied", "click174_44k_hot", "click95_48k", "empty_44k",
			"intro_44k", "intro_48k", "silence_48k", "tiny_44k",
		} {
			t.Run(id, func(t *testing.T) {
				tr := beattest.Stage(t, "synth", id)
				sr := int32(tr.Int("sr"))
				in, err := FrontEnd(tr.I16(t, "pcm.s16"), sr, Options{Varied: tr.Bool("varied")})
				if err != nil {
					t.Fatal(err)
				}
				checkInputs(t, tr, in)
				if int(in.Arg5) != tr.Int("arg5") || int(in.Arg6) != tr.Int("arg6") {
					t.Errorf("arg5/arg6 = %d/%d", in.Arg5, in.Arg6)
				}
				u := in.UBA
				want := tr.Map("uba")
				for k, v := range map[string]int64{
					"f_08": int64(u.F08), "f_0c": int64(u.F0c), "f_10": int64(u.F10), "f_14": int64(u.F14),
					"f_18": int64(u.F18), "f_1c": int64(u.F1c), "f_20": int64(u.F20), "f_28": u.F28,
				} {
					if want[k] != v {
						t.Errorf("%s = %d, want %d", k, v, want[k])
					}
				}
				for _, table := range tr.Meta["f_58"].([]any) {
					var vec []int32
					for _, p := range table.([]any) {
						vec = append(vec, int32(p.(float64)))
					}
					u.F58 = append(u.F58, vec)
				}
				for _, cv := range tr.Meta["manage_wave"].([]any) {
					c := cv.(map[string]any)
					if got := u.ManageWave(int32(c["n"].(float64)), int32(c["idx"].(float64)), -7.5); got != c["out"].(float64) {
						t.Errorf("manageWave(%v, %v) = %v, want %v", c["n"], c["idx"], got, c["out"])
					}
				}
				for k, cv := range tr.Meta["uem_cases"].([]any) {
					c := cv.(map[string]any)
					bpm := math.Float32frombits(uint32(c["bpm_bits"].(float64)))
					uem, err := FromEnvelope(in.UEMEnv, sr, in.Total)
					if err != nil {
						t.Fatal(err)
					}
					got, err := uem.Analyze(bpm, fromRecords(tr.Records(t, fmt.Sprintf("uem_in_%d.bin", k))), c["varied"].(bool))
					if (err != nil) != (c["err"] != nil) {
						t.Errorf("envelope maker case %d: err %v, want %v", k, err, c["err"])
						continue
					}
					if err != nil {
						continue
					}
					if d := diffBeats(got, fromRecords(tr.Records(t, fmt.Sprintf("uem_out_%d.bin", k)))); d != "" {
						t.Errorf("envelope maker case %d: %s", k, d)
					}
					if c["offset"] != nil {
						if off, _ := uba.GetOffsetCalc(positions(got), bpm, sr, u); int(off) != int(c["offset"].(float64)) {
							t.Errorf("envelope maker case %d: offset %d, want %v", k, off, c["offset"])
						}
					}
				}
			})
		}
	})
	t.Run("streaming", func(t *testing.T) {
		if testing.Short() {
			t.Skip("synthetic stage dumps")
		}
		for _, id := range []string{
			"click120_44k", "click128_48k", "click128_48k_varied", "click174_44k_hot", "click95_48k", "empty_44k",
			"intro_44k", "intro_48k", "silence_48k", "tiny_44k",
		} {
			t.Run(id, func(t *testing.T) {
				tr := beattest.Stage(t, "synth", id)
				pcm := tr.I16(t, "pcm.s16")
				sr, total := int32(tr.Int("sr")), int32(tr.Int("total"))
				u, err := NewUnitEnvelopeMaker(sr, total)
				if err != nil {
					t.Fatal(err)
				}
				for p := int32(0); p < total; p += 441 {
					m := min(441, total-p)
					u.PutSample(pcm[2*p:2*(p+m)], m)
				}
				if !slices.Equal(u.F58, tr.I16(t, "ba2_uem_env.i16")) {
					t.Error("envelope fed in 441-frame blocks differs from the stage dump")
				}
			})
		}
	})
	t.Run("scale-dump", func(t *testing.T) {
		if testing.Short() {
			t.Skip("20000 recorded conversions")
		}
		for _, id := range []string{"scale"} {
			t.Run(id, func(t *testing.T) {
				tr := beattest.Stage(t, "synth", id)
				x, want := tr.F32(t, "scale_in.f32"), tr.I16(t, "scale_out.i16")
				for i, v := range x {
					if got := ToInt16Scale(v); got != want[i] {
						t.Fatalf("ToInt16Scale(%v) = %d, want %d", v, got, want[i])
					}
				}
			})
		}
	})
}

func TestEnvelopeMaker(t *testing.T) {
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
				sr, total := int32(tr.Int("sr")), int32(tr.Int("total"))
				u, err := FromEnvelope(tr.I16(t, "ba2_uem_env.i16"), sr, total)
				if err != nil {
					t.Fatal(err)
				}
				bpm := tr.F32Bits("legacy_bpm_bits")
				got, err := u.Analyze(bpm, fromRecords(tr.Records(t, "ba2_bia.bin")), false)
				if err != nil {
					t.Fatal(err)
				}
				if d := diffBeats(got, fromRecords(tr.Records(t, "ba2_uem.bin"))); d != "" {
					t.Errorf("analyze: %s", d)
				}
				ub := uba.FromEnvelopes(sr, total, tr.I16(t, "ba2_pdata_high.i16"), tr.I16(t, "ba2_pdata_low.i16"), tr.I16(t, "ba2_pdata_all.i16"), 0)
				if off, _ := uba.GetOffsetCalc(positions(got), bpm, sr, ub); int(off) != tr.Int("offset") {
					t.Errorf("offset %d, want %d", off, tr.Int("offset"))
				}
			})
		}
	})
}
