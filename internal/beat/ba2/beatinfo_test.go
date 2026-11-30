package ba2

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"io/fs"
	"maps"
	"math"
	"os"
	"path"
	"slices"
	"strconv"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/internal/beat/beattest"
)

type caseMeta struct {
	BABeatList [][3]int32 `json:"ba_beat_list"`
	BpmBits    uint32     `json:"bpm_bits"`
	BpmX100    int32      `json:"bpm_x100"`
	Decision   *struct {
		Bpm1Bits uint32 `json:"bpm1_bits"`
		Bpm2Bits uint32 `json:"bpm2_bits"`
		Judge    int
		Mstab    string
		Note     string
		Other    bool
		UsePath2 bool `json:"use_path2"`
		W10, W24 int
		W19      int
	}
	Env struct {
		ID    string
		Kind  string
		Len   int
		Shift uint
		Value int16
	}
	Error  string
	Hendou *bool
	Judge  *bool
	NBands int32
	Other  bool
	P1     struct {
		BpmBits    uint32 `json:"bpm_bits"`
		FirstValid int    `json:"first_valid"`
		LastValid  int    `json:"last_valid"`
		NA         int
		OK         bool
		RepIvBits  *uint32 `json:"rep_iv_bits"`
	}
	P2 *struct {
		BpmBits uint32 `json:"bpm_bits"`
		OK      bool
	}
	SR, Total int32
	Written   bool
}

func readFile(t *testing.T, fsys fs.FS, name string) []byte {
	t.Helper()
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func readBeats(t *testing.T, fsys fs.FS, name string) []BeatInfo {
	return fromRecords(beattest.Records(readFile(t, fsys, name)))
}

func loadCase(t *testing.T, fsys fs.FS, name string) *caseMeta {
	t.Helper()
	var m caseMeta
	if err := json.Unmarshal(readFile(t, fsys, path.Join(name, "meta.json")), &m); err != nil {
		t.Fatal(err)
	}
	return &m
}

func caseEnvelope(t *testing.T, fsys fs.FS, name string, m *caseMeta) []int16 {
	t.Helper()
	switch m.Env.Kind {
	case "none":
		return nil
	case "const":
		e := make([]int16, m.Env.Len)
		for i := range e {
			e[i] = m.Env.Value
		}
		return e
	case "file":
		return beattest.I16(readFile(t, fsys, path.Join(name, "env.i16")))
	case "stage":
		tr := beattest.Stage(t, "wired", m.Env.ID)
		e := tr.I16(t, "ba2_pdata_low.i16")
		for i := range e {
			e[i] >>= m.Env.Shift
		}
		return e
	}
	t.Fatalf("envelope kind %q", m.Env.Kind)
	return nil
}

func hexFloat(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func branch(m *caseMeta) string {
	d := m.Decision
	switch {
	case m.Error != "":
		return "recorded crash (not compared)"
	case d == nil:
		return "no decision (not written)"
	case d.UsePath2 && d.Note == "fast":
		return "fast path -> path 2"
	case d.UsePath2:
		return "slow path -> path 2"
	}
	return "slow path -> path 1"
}

func checkCase(t *testing.T, fsys fs.FS, name string) {
	t.Helper()
	m := loadCase(t, fsys, name)
	if m.Error != "" {
		return
	}
	file := func(f string) string { return path.Join(name, f) }
	r := AnalyzeBeatInfo(readBeats(t, fsys, file("cand.bin")), m.SR, m.Total, caseEnvelope(t, fsys, name, m), m.NBands)
	p1 := r.P1
	if p1.OK != m.P1.OK || math.Float32bits(p1.Bpm) != m.P1.BpmBits || p1.NA != m.P1.NA || p1.FirstValid != m.P1.FirstValid || p1.LastValid != m.P1.LastValid {
		t.Errorf("%s: path 1: ok=%v bpm=%#x nA=%d valid=%d..%d, want %+v", name, p1.OK, math.Float32bits(p1.Bpm), p1.NA, p1.FirstValid, p1.LastValid, m.P1)
	}
	if (m.P1.RepIvBits != nil) != p1.HasRepIv || (p1.HasRepIv && math.Float32bits(p1.RepIv) != *m.P1.RepIvBits) {
		t.Errorf("%s: path 1 representative interval", name)
	}
	for _, c := range []struct {
		got  []BeatInfo
		name string
	}{{got: p1.Beats, name: "p1.bin"}, {got: p1.Filtered, name: "p1filt.bin"}} {
		if d := diffBeats(c.got, readBeats(t, fsys, file(c.name))); d != "" {
			t.Errorf("%s: %s: %s", name, c.name, d)
		}
	}
	if _, err := fs.Stat(fsys, file("p1seg.bin")); err == nil {
		if p1.Seg == nil {
			t.Errorf("%s: path 1 segment missing", name)
		} else if d := diffBeats([]BeatInfo{*p1.Seg}, readBeats(t, fsys, file("p1seg.bin"))); d != "" {
			t.Errorf("%s: path 1 segment: %s", name, d)
		}
	}
	if (m.Judge == nil) != (r.Judge == nil) || (m.Judge != nil && *m.Judge != *r.Judge) {
		t.Errorf("%s: judge %v, want %v", name, r.Judge, m.Judge)
	}
	if (m.P2 == nil) != (r.P2 == nil) {
		t.Fatalf("%s: path 2 ran: %v", name, r.P2 != nil)
	}
	if m.P2 != nil {
		if r.P2.OK != m.P2.OK || math.Float32bits(r.P2.Bpm) != m.P2.BpmBits {
			t.Errorf("%s: path 2: ok=%v bpm=%#x, want %+v", name, r.P2.OK, math.Float32bits(r.P2.Bpm), *m.P2)
		}
		for _, c := range []struct {
			got  []BeatInfo
			name string
		}{{got: r.P2.Beats, name: "p2.bin"}, {got: r.P2.Segs, name: "p2segs.bin"}} {
			if d := diffBeats(c.got, readBeats(t, fsys, file(c.name))); d != "" {
				t.Errorf("%s: %s: %s", name, c.name, d)
			}
		}
	}
	if (m.Decision == nil) != (r.Decision == nil) {
		t.Fatalf("%s: decision made: %v", name, r.Decision != nil)
	}
	if md, d := m.Decision, r.Decision; md != nil {
		if d.UsePath2 != md.UsePath2 || math.Float32bits(d.Bpm1) != md.Bpm1Bits || math.Float32bits(d.Bpm2) != md.Bpm2Bits ||
			d.Other != md.Other || d.W10 != md.W10 || d.W24 != md.W24 || d.W19 != md.W19 || d.Judge != md.Judge ||
			d.Note != md.Note || math.Float64bits(d.Mstab) != math.Float64bits(hexFloat(t, md.Mstab)) {
			t.Errorf("%s: decision %+v, want %+v", name, *d, *md)
		}
	}
	if r.Written != m.Written || math.Float32bits(r.Bpm) != m.BpmBits || r.BpmX100() != m.BpmX100 || r.Other != m.Other {
		t.Errorf("%s: written=%v bpm=%#x x100=%d other=%v, want %v %#x %d %v", name, r.Written, math.Float32bits(r.Bpm), r.BpmX100(), r.Other, m.Written, m.BpmBits, m.BpmX100, m.Other)
	}
	if !m.Written {
		return
	}
	if m.Hendou == nil || *m.Hendou != r.Hendou {
		t.Errorf("%s: hendou %v", name, r.Hendou)
	}
	if d := diffBeats(r.Beats, readBeats(t, fsys, file("out.bin"))); d != "" {
		t.Errorf("%s: beats: %s", name, d)
	}
	list := BABeatList(r.Beats)
	for i, w := range m.BABeatList {
		if g := list[i]; g.Pos != w[0] || g.NumBar != w[1] || g.Bpm != w[2] {
			t.Errorf("%s: BA_GetBeatList[%d] = %+v, want %v", name, i, g, w)
			break
		}
	}
}

func bundle(t *testing.T) fs.FS { return beattest.Bundle(t, "testdata/beatinfo.tar.gz") }

func TestBeatInfo(t *testing.T) {
	t.Run("bundled", func(t *testing.T) {
		fsys := bundle(t)
		for _, name := range []string{"pw10_5", "pw3_1", "short0", "short1", "short70", "short9", "syn_120.0_noenv"} {
			t.Run(name, func(t *testing.T) {
				checkCase(t, fsys, name)
			})
		}
	})
	t.Run("selfcheck", func(t *testing.T) {
		if testing.Short() {
			t.Skip("synthetic onset trains from the recorded cases")
		}
		fsys := os.DirFS(beattest.Dir(t, "RB_BIA_CASES", "ba2bia"))
		for _, tc := range []struct {
			bpm  float64
			name string
		}{
			{bpm: 120.0, name: "syn_120.0_1_60"},
			{bpm: 93.7, name: "syn_93.7_1_60"},
			{bpm: 128.0, name: "syn_128.0_1_60"},
			{bpm: 174.0, name: "syn_174.0_1_60"},
			{bpm: 75.3, name: "syn_75.3_1_60"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				m := loadCase(t, fsys, tc.name)
				r := AnalyzeBeatInfo(readBeats(t, fsys, path.Join(tc.name, "cand.bin")), m.SR, m.Total, caseEnvelope(t, fsys, tc.name, m), m.NBands)
				if !r.Written || r.Hendou || math.Abs(float64(r.Bpm)-tc.bpm) >= 0.01 {
					t.Errorf("bpm %v hendou %v written %v, want %v false true", r.Bpm, r.Hendou, r.Written, tc.bpm)
				}
			})
		}
	})
	t.Run("recorded", func(t *testing.T) {
		if testing.Short() {
			t.Skip("every recorded BeatInfoAnalyzer case")
		}
		for _, env := range []string{"RB_BIA_CASES"} {
			t.Run(env, func(t *testing.T) {
				fsys := os.DirFS(beattest.Dir(t, env, "ba2bia"))
				entries, err := fs.ReadDir(fsys, ".")
				if err != nil {
					t.Fatal(err)
				}
				branches := map[string]int{}
				for _, e := range entries {
					if _, err := fs.Stat(fsys, path.Join(e.Name(), "meta.json")); err != nil {
						continue
					}
					checkCase(t, fsys, e.Name())
					branches[branch(loadCase(t, fsys, e.Name()))]++
				}
				for _, k := range slices.Sorted(maps.Keys(branches)) {
					t.Logf("%-32s %d", k, branches[k])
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
				r := AnalyzeBeatInfo(fromRecords(tr.Records(t, "ba2_cand.bin")), int32(tr.Int("sr")), int32(tr.Int("total")), tr.I16(t, "ba2_pdata_low.i16"), 32)
				if !r.Written {
					t.Fatal("beats not written")
				}
				if d := diffBeats(r.Beats, fromRecords(tr.Records(t, "ba2_bia.bin"))); d != "" {
					t.Errorf("beats: %s", d)
				}
				if got, want := math.Float32bits(r.Bpm), uint32(tr.Int("legacy_bpm_bits")); got != want {
					t.Errorf("bpm %#x, want %#x", got, want)
				}
				if r.Hendou != tr.Bool("legacy_hendou") || r.Other != tr.Bool("legacy_other") || r.BpmX100() != int32(tr.Int("legacy_bpm_x100")) {
					t.Errorf("hendou %v other %v x100 %d, want %v %v %d", r.Hendou, r.Other, r.BpmX100(), tr.Bool("legacy_hendou"), tr.Bool("legacy_other"), tr.Int("legacy_bpm_x100"))
				}
			})
		}
	})
}

type unitVectors struct {
	Decide []struct {
		Bpm1, Bpm2    uint32
		Error         string
		Judge         bool
		Mstab, Note   string
		OBpm1, OBpm2  uint32
		Other         bool
		Pos           []int32
		SR            int
		UsePath2      bool `json:"use_path2"`
		W10, W19, W24 int
	}
	GC2 []struct {
		Inp, Out []int32
	} `json:"gc2"`
	Near []struct {
		Key, Out, Tol int
		P             []int32
	}
}

func loadUnits(t *testing.T, file string) *unitVectors {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Skipf("no unit vectors at %s: %v", file, err)
	}
	defer f.Close()
	var r io.Reader = f
	if path.Ext(file) == ".gz" {
		z, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		r = z
	}
	var u unitVectors
	if err := json.NewDecoder(r).Decode(&u); err != nil {
		t.Fatal(err)
	}
	return &u
}

func checkUnits(t *testing.T, u *unitVectors, kind string) {
	t.Helper()
	switch kind {
	case "gapCorrect2":
		for i, c := range u.GC2 {
			v := make([]BeatInfo, len(c.Inp))
			for j, p := range c.Inp {
				v[j] = BeatInfo{Band: 1, C: 3, Iv: 500, Pos: p}
			}
			if got := positions(gapCorrect2(v)); !slices.Equal(got, c.Out) {
				t.Fatalf("vector %d: gapCorrect2(%v) = %v, want %v", i, c.Inp, got, c.Out)
			}
		}
	case "findNear":
		for i, c := range u.Near {
			if got := findNear(c.P, c.Key, c.Tol); got != c.Out {
				t.Fatalf("vector %d: findNear = %d, want %d", i, got, c.Out)
			}
		}
	case "decide":
		for i, c := range u.Decide {
			if c.Error != "" {
				continue
			}
			beats := make([]BeatInfo, len(c.Pos))
			for j, p := range c.Pos {
				beats[j] = BeatInfo{Band: -1, C: 1, Iv: 500, Pos: p}
			}
			d := decide(beats, math.Float32frombits(c.Bpm1), math.Float32frombits(c.Bpm2), c.SR, c.Judge)
			if d.UsePath2 != c.UsePath2 || math.Float32bits(d.Bpm1) != c.OBpm1 || math.Float32bits(d.Bpm2) != c.OBpm2 ||
				d.Other != c.Other || d.W10 != c.W10 || d.W24 != c.W24 || d.W19 != c.W19 || d.Note != c.Note ||
				math.Float64bits(d.Mstab) != math.Float64bits(hexFloat(t, c.Mstab)) {
				t.Fatalf("vector %d (%d beats): %+v, want %+v", i, len(c.Pos), *d, c)
			}
		}
	default:
		t.Fatalf("unit kind %q", kind)
	}
}

func TestBeatInfoUnits(t *testing.T) {
	t.Run("bundled", func(t *testing.T) {
		u := loadUnits(t, "testdata/units.json.gz")
		for _, kind := range []string{"decide", "findNear", "gapCorrect2"} {
			t.Run(kind, func(t *testing.T) {
				checkUnits(t, u, kind)
			})
		}
	})
	t.Run("recorded", func(t *testing.T) {
		if testing.Short() {
			t.Skip("every recorded unit vector")
		}
		file := os.Getenv("RB_BIA_UNITS")
		if file == "" {
			file = beattest.Cache("ba2bia_units.json")
		}
		u := loadUnits(t, file)
		for _, kind := range []string{"decide", "findNear", "gapCorrect2"} {
			t.Run(kind, func(t *testing.T) {
				checkUnits(t, u, kind)
			})
		}
	})
}
