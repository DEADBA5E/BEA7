package focus

import (
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"path"
	"runtime"
	"slices"
	"sync"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/uba"
	"github.com/DEADBA5E/DEADBEA7/internal/fixture"
	"github.com/cockroachdb/errors"
)

func toRecords(in []BeatInfo) []fixture.Record {
	out := make([]fixture.Record, len(in))
	for i, b := range in {
		out[i] = fixture.Record{Band: b.I10, C: b.NumBar, Flag: b.B14, Iv: b.Interval, Pos: b.Pos, X4: uint32(b.I4)}
	}
	return out
}

func fromRecords(in []fixture.Record) []BeatInfo {
	out := make([]BeatInfo, len(in))
	for i, r := range in {
		out[i] = BeatInfo{B14: r.Flag, I10: r.Band, I4: int32(r.X4), Interval: r.Iv, NumBar: r.C, Pos: r.Pos}
	}
	return out
}

func fromRows(rows [][6]int64) []BeatInfo {
	out := make([]BeatInfo, len(rows))
	for i, r := range rows {
		out[i] = BeatInfo{B14: uint8(r[5]), I10: int32(r[4]), I4: int32(r[1]), Interval: math.Float32frombits(uint32(r[2])), NumBar: int32(r[3]), Pos: int32(r[0])}
	}
	return out
}

func fromBA(rows [][3]int32) []BABeatInfo {
	out := make([]BABeatInfo, len(rows))
	for i, r := range rows {
		out[i] = BABeatInfo{Bpm: r[2], NumBar: r[1], Pos: r[0]}
	}
	return out
}

func diffBeats(got, want []BeatInfo) error {
	g, w := toRecords(got), toRecords(want)
	for i := range min(len(g), len(w)) {
		if g[i].Bits() != w[i].Bits() {
			return errors.Newf("beat %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	if len(g) != len(w) {
		return errors.Newf("%d beats, want %d", len(g), len(w))
	}
	return nil
}

var errorNames = map[string]error{
	"IndexError":          ErrIndex,
	"NotImplementedError": ErrTailShort,
	"PathBNotImplemented": ErrPathB,
	"RuntimeError":        ErrScanHang,
	"ValueError":          ErrNeedUBA,
}

func checkErr(got error, want string) (done bool, err error) {
	switch {
	case want == "" && got != nil:
		return true, errors.Wrap(got, "unexpected error")
	case want == "":
		return false, nil
	case got == nil:
		return true, errors.Newf("no error, recorded %s", want)
	case errorNames[want] != nil && !errors.Is(got, errorNames[want]):
		return true, errors.Newf("error %v, recorded %s", got, want)
	}
	return true, nil
}

type envelopes struct {
	all, high, low []int16
	tr             fixture.Track
}

var (
	envCache = map[string]*envelopes{}
	envMu    sync.Mutex
)

func trackEnvelopes(t *testing.T, id string) *envelopes {
	t.Helper()
	envMu.Lock()
	defer envMu.Unlock()
	if e, ok := envCache[id]; ok {
		return e
	}
	tr := fixture.Stage(t, "wired", id)
	e := &envelopes{all: tr.I16(t, "ba2_pdata_all.i16"), high: tr.I16(t, "ba2_pdata_high.i16"), low: tr.I16(t, "ba2_pdata_low.i16"), tr: tr}
	envCache[id] = e
	return e
}

func tile(a []int16, times, n int) []int16 {
	if times <= 1 {
		return a
	}
	out := make([]int16, 0, len(a)*times)
	for range times {
		out = append(out, a...)
	}
	return out[:min(n, len(out))]
}

func trackUBA(t *testing.T, id string, times int) *uba.UnitBeatAdjust {
	e := trackEnvelopes(t, id)
	total := int32(e.tr.Int("total") * max(times, 1))
	sr := int32(e.tr.Int("sr"))
	n := int(min(total/4, sr/4*900)) + 1
	return uba.FromEnvelopes(sr, total, tile(e.high, times, n), tile(e.low, times, n), tile(e.all, times, n), int32(e.tr.Map("uba")["f_10"]))
}

type ubaState struct {
	F18 int32   `json:"f_18"`
	F20 int32   `json:"f_20"`
	F28 float64 `json:"f_28"`
}

func checkUBA(u *uba.UnitBeatAdjust, w ubaState) error {
	if u.F18 != w.F18 || u.F20 != w.F20 || float64(u.F28) != w.F28 {
		return errors.Newf("uba f_18/f_20/f_28 = %d/%d/%d, want %d/%d/%v", u.F18, u.F20, u.F28, w.F18, w.F20, w.F28)
	}
	return nil
}

type focusCase struct {
	Legacy, Nleg, Offset, Total int32
	Ml                          [][3]int32
	MlBpm                       int32 `json:"ml_bpm"`
	Name                        string
	Opts                        map[string]bool
	Out                         struct {
		Ba      [][3]int32
		Beats   [][6]int64
		BpmBits uint32 `json:"bpm_bits"`
		Err     string
		Flag    bool
		Uba     ubaState
		Valid   bool
		X100    int32
	}
	Sr    int32
	Track string
}

func (c *focusCase) check(t *testing.T) error {
	u := trackUBA(t, c.Track, 1)
	o := Options{Hendou: c.Opts["hendou"], Varied: c.Opts["varied"]}
	if v, ok := c.Opts["b_flag"]; ok && !v {
		o.NoB = true
	}
	r := AnalyzeFocusOpts(fromBA(c.Ml), c.Legacy, c.Nleg, c.MlBpm, c.Sr, c.Total, c.Offset, u, o)
	if done, err := checkErr(r.Err, c.Out.Err); done {
		return err
	}
	switch {
	case r.Valid != c.Out.Valid:
		return errors.Newf("valid %v, want %v", r.Valid, c.Out.Valid)
	case !r.Valid:
		return nil
	case math.Float32bits(r.Bpm) != c.Out.BpmBits || r.BpmX100() != c.Out.X100 || r.Flag != c.Out.Flag:
		return errors.Newf("bpm %#x x100 %d flag %v, want %#x %d %v", math.Float32bits(r.Bpm), r.BpmX100(), r.Flag, c.Out.BpmBits, c.Out.X100, c.Out.Flag)
	}
	if err := diffBeats(r.Beats, fromRows(c.Out.Beats)); err != nil {
		return err
	}
	ba := r.BaBeats()
	for i, w := range fromBA(c.Out.Ba) {
		if i < len(ba) && ba[i] != w {
			return errors.Newf("BA beat %d: %+v, want %+v", i, ba[i], w)
		}
	}
	return checkUBA(u, c.Out.Uba)
}

type adjustCase struct {
	Beats   [][6]int64
	BpmBits uint32 `json:"bpm_bits"`
	Name    string
	Out     struct {
		Beats   [][6]int64
		BpmBits uint32 `json:"bpm_bits"`
		Err     string
		Uba     ubaState
	}
	Tile  int
	Track string
}

func (c *adjustCase) check(t *testing.T) error {
	u := trackUBA(t, c.Track, c.Tile)
	beats := fromRows(c.Beats)
	var bpm float32
	err := protect(func() { bpm = Adjust(u, math.Float32frombits(c.BpmBits), &beats) })
	if done, err := checkErr(err, c.Out.Err); done {
		return err
	}
	if math.Float32bits(bpm) != c.Out.BpmBits {
		return errors.Newf("bpm %#x, want %#x", math.Float32bits(bpm), c.Out.BpmBits)
	}
	if err := diffBeats(beats, fromRows(c.Out.Beats)); err != nil {
		return err
	}
	return checkUBA(u, c.Out.Uba)
}

type tailCase struct {
	Beats   [][6]int64
	BpmBits uint32 `json:"bpm_bits"`
	Name    string
	Out     struct {
		Beats   [][6]int64
		BpmBits uint32 `json:"bpm_bits"`
		Err     string
	}
	Sr    int32
	Track string
}

func (c *tailCase) check(t *testing.T) error {
	u := trackUBA(t, c.Track, 1)
	beats := fromRows(c.Beats)
	var bpm float32
	err := protect(func() { bpm = Tail(beats, math.Float32frombits(c.BpmBits), c.Sr, u) })
	if done, err := checkErr(err, c.Out.Err); done {
		return err
	}
	if math.Float32bits(bpm) != c.Out.BpmBits {
		return errors.Newf("bpm %#x, want %#x", math.Float32bits(bpm), c.Out.BpmBits)
	}
	return diffBeats(beats, fromRows(c.Out.Beats))
}

type findpeaksCase struct {
	N   int
	Out struct {
		Locs      []int
		Pks, Prom []float64
	}
	X []float64
}

func (c *findpeaksCase) check(*testing.T) error {
	q, pks, prom := findpeaks(c.N, c.X)
	for i := range c.Out.Locs {
		var l int
		var p, r float64
		if i < len(q) {
			l, p, r = q[i]+1, pks[i], prom[i]
		}
		if l != c.Out.Locs[i] || math.Float64bits(p) != math.Float64bits(c.Out.Pks[i]) || math.Float64bits(r) != math.Float64bits(c.Out.Prom[i]) {
			return errors.Newf("peak %d: (%d %v %v), want (%d %v %v)", i, l, p, r, c.Out.Locs[i], c.Out.Pks[i], c.Out.Prom[i])
		}
	}
	if len(q) > len(c.Out.Locs) {
		return errors.Newf("%d peaks, recorded %d", len(q), len(c.Out.Locs))
	}
	return nil
}

type findposCase struct {
	Bufs [5][]float64
	F0c  int32
	Out  struct {
		D   float64
		F28 float64
		I   int32
	}
	W int
}

func (c *findposCase) check(*testing.T) error {
	u := &uba.UnitBeatAdjust{F0c: c.F0c, F30: c.Bufs[0], F38: c.Bufs[1], F40: c.Bufs[2], F48: c.Bufs[3], F50: c.Bufs[4]}
	a := newAdj(u)
	var out findOut
	a.findBeatPositionForBeat(c.W, &out)
	if out.i != c.Out.I || math.Float64bits(out.d) != math.Float64bits(c.Out.D) || a.f28 != c.Out.F28 {
		return errors.Newf("i %d d %v f28 %v, want %d %v %v", out.i, out.d, a.f28, c.Out.I, c.Out.D, c.Out.F28)
	}
	return nil
}

type offsetCase struct {
	Beats              [][6]int64
	F0c, H, Idx, Total int32
	Out                struct {
		Beats [][6]int64
		Err   string
		F20   int32
	}
}

func (c *offsetCase) check(t *testing.T) error {
	u := &uba.UnitBeatAdjust{F08: c.Total, F0c: c.F0c}
	a := newAdj(u)
	beats := fromRows(c.Beats)
	err := protect(func() { a.offsetBeatPosition(c.H, c.Idx, &beats) })
	if done, err := checkErr(err, c.Out.Err); done {
		return err
	}
	if err := diffBeats(beats, fromRows(c.Out.Beats)); err != nil {
		return err
	}
	if u.F20 != c.Out.F20 {
		return errors.Newf("f_20 %d, want %d", u.F20, c.Out.F20)
	}
	return nil
}

type checker interface{ check(*testing.T) error }

type trackCase interface{ track() (string, int) }

func (c *adjustCase) track() (string, int) { return c.Track, c.Tile }

func (c *focusCase) track() (string, int) { return c.Track, 1 }

func (c *tailCase) track() (string, int) { return c.Track, 1 }

func newCase(kind string) checker {
	switch kind {
	case "adjust":
		return new(adjustCase)
	case "findpeaks":
		return new(findpeaksCase)
	case "findpos":
		return new(findposCase)
	case "focus":
		return new(focusCase)
	case "offset":
		return new(offsetCase)
	case "tail":
		return new(tailCase)
	}
	return nil
}

func checkCases(t *testing.T, fsys fs.FS, kind string, every int) {
	t.Helper()
	files, err := fs.Glob(fsys, path.Join(kind, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no %s cases: %v", kind, err)
	}
	slices.Sort(files)
	var picked []string
	for i := 0; i < len(files); i += every {
		picked = append(picked, files[i])
	}
	files = picked
	cases := make([]checker, len(files))
	for i, f := range files {
		cases[i] = newCase(kind)
		if err := json.Unmarshal(readAll(t, fsys, f), cases[i]); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if tc, ok := cases[i].(trackCase); ok {
			id, _ := tc.track()
			trackEnvelopes(t, id)
		}
	}
	failures := make([]error, len(files))
	var wg sync.WaitGroup
	next := make(chan int)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range next {
				failures[i] = cases[i].check(t)
			}
		})
	}
	for i := range files {
		next <- i
	}
	close(next)
	wg.Wait()
	bad := 0
	for i, err := range failures {
		if err != nil {
			if bad++; bad <= 10 {
				t.Errorf("%s: %v", files[i], err)
			}
		}
	}
	t.Logf("%d/%d %s cases identical", len(files)-bad, len(files), kind)
}

func TestRecordedCases(t *testing.T) {
	t.Run("bundled", func(t *testing.T) {
		fsys := fixture.Bundle(t, "testdata/cases.tar.gz")
		for _, kind := range []string{"findpeaks", "findpos", "offset"} {
			t.Run(kind, func(t *testing.T) {
				checkCases(t, fsys, kind, 1)
			})
		}
	})
	t.Run("recorded", func(t *testing.T) {
		if testing.Short() {
			t.Skip("every recorded case, including whole-track analyzeFocus runs")
		}
		focusEvery := 8
		if os.Getenv("RB_FOCUS_ALL") != "" {
			focusEvery = 1
		}
		fsys := os.DirFS(fixture.Dir(t, "RB_FOCUS_CASES", "focus_cases"))
		for _, kind := range []string{"adjust", "findpeaks", "findpos", "focus", "offset", "tail"} {
			t.Run(kind, func(t *testing.T) {
				every := 1
				if kind == "focus" {
					every = focusEvery
				}
				checkCases(t, fsys, kind, every)
			})
		}
	})
}

type collectionCase struct {
	AppGrid        [][6]int64 `json:"app_grid"`
	AppGridBpmBits uint32     `json:"app_grid_bpm_bits"`
	LegacyBeatNum  int32      `json:"legacy_beat_num"`
	LegacyBpmX100  int32      `json:"legacy_bpm_x100"`
	ML             [][3]int32
	MLBpm          int32 `json:"ml_bpm"`
	Offset         int32
	SR, Samples    int32
}

func TestAnalyzeFocus(t *testing.T) {
	t.Run("click", func(t *testing.T) {
		for _, tc := range []struct {
			beats                   string
			bpm                     uint32
			bpmX100                 int
			err                     error
			f18, f20                int32
			f28                     int64
			flag                    bool
			legacyBeats, legacyX100 int32
			name                    string
			seconds                 int
			sr                      int32
			valid                   bool
			x100                    int32
		}{
			{beats: "0a13ce7d24417e03", bpm: 0x42efffe7, bpmX100: 12000, f18: 6528, f20: 48, f28: 108979, legacyBeats: 48, legacyX100: 12000, name: "120bpm-44100", seconds: 24, sr: 44100, valid: true, x100: 12000},
			{beats: "e3b0c44298fc1c14", bpmX100: 13500, err: ErrScanHang, f18: 1632, f20: 37, legacyBeats: 37, legacyX100: 13500, name: "135bpm-48000", seconds: 16, sr: 48000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				pcm := fixture.Click(int(tc.sr), tc.bpmX100, tc.seconds)
				total := int32(len(pcm)/2 - 1)
				u, err := uba.Create(tc.sr, total)
				if err != nil {
					t.Fatal(err)
				}
				u.FeedAnalyzerBlocks(pcm, total, tc.sr)
				n := int(tc.sr) * tc.seconds
				var ml []BABeatInfo
				for k := 0; k*int(tc.sr)*6000/tc.bpmX100 < n; k++ {
					ml = append(ml, BABeatInfo{Bpm: int32(tc.bpmX100), NumBar: int32(k%4 + 1), Pos: int32(k * int(tc.sr) * 6000 / tc.bpmX100)})
				}
				r := AnalyzeFocus(ml, tc.legacyX100, tc.legacyBeats, int32(tc.bpmX100), tc.sr, int32(n), 0, u)
				if !errors.Is(r.Err, tc.err) || r.Valid != tc.valid {
					t.Fatalf("valid %v err %v, want %v %v", r.Valid, r.Err, tc.valid, tc.err)
				}
				if math.Float32bits(r.Bpm) != tc.bpm || r.BpmX100() != tc.x100 || r.Flag != tc.flag {
					t.Errorf("bpm %#x x100 %d flag %v, want %#x %d %v", math.Float32bits(r.Bpm), r.BpmX100(), r.Flag, tc.bpm, tc.x100, tc.flag)
				}
				if got := fixture.Digest(toRecords(r.Beats)); got != tc.beats {
					t.Errorf("beat digest %s, want %s", got, tc.beats)
				}
				if u.F18 != tc.f18 || u.F20 != tc.f20 || u.F28 != tc.f28 {
					t.Errorf("uba f_18/f_20/f_28 = %d/%d/%d, want %d/%d/%d", u.F18, u.F20, u.F28, tc.f18, tc.f20, tc.f28)
				}
			})
		}
	})
	t.Run("collection", func(t *testing.T) {
		fsys := fixture.Bundle(t, "testdata/collection.tar.gz")
		for _, tc := range []struct {
			id, name string
			needsUBA bool
		}{
			{id: "43193276", name: "43193276_halfbeat-stale"},
			{id: "58790853", name: "58790853_halfbeat-stale"},
			{id: "9215957", name: "9215957_halfbeat-stale"},
			{id: "70942706", name: "70942706_uba-len", needsUBA: true},
			{id: "92411257", name: "92411257_uba-len", needsUBA: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var c collectionCase
				if err := json.Unmarshal(readAll(t, fsys, tc.id+"/focus.json"), &c); err != nil {
					t.Fatal(err)
				}
				r := AnalyzeFocusOpts(fromBA(c.ML), c.LegacyBpmX100, c.LegacyBeatNum, c.MLBpm, c.SR, c.Samples, c.Offset, nil, Options{StopAfterGrid: true})
				if tc.needsUBA {
					if !errors.Is(r.Err, ErrNeedUBA) {
						t.Errorf("err %v, want %v: the A12b half-beat anchor reads the UBA envelopes", r.Err, ErrNeedUBA)
					}
					return
				}
				if r.Err != nil {
					t.Fatal(r.Err)
				}
				if math.Float32bits(r.Bpm) != c.AppGridBpmBits {
					t.Errorf("bpm %v, rekordbox %v", r.Bpm, math.Float32frombits(c.AppGridBpmBits))
				}
				if len(r.Beats) != len(c.AppGrid) {
					t.Fatalf("%d beats, rekordbox %d", len(r.Beats), len(c.AppGrid))
				}
				bad := 0
				for i, g := range r.Beats {
					w := c.AppGrid[i]
					if int64(g.Pos) != w[0] || int64(g.I4) != w[1] || int64(math.Float32bits(g.Interval)) != w[2] || int64(g.NumBar) != w[3] || int64(g.B14) != w[5] {
						if bad++; bad <= 5 {
							t.Errorf("beat %d: %+v, rekordbox %v", i, g, w)
						}
					}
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
				tr := fixture.Stage(t, "wired", id)
				u := uba.FromEnvelopes(int32(tr.Int("sr")), int32(tr.Int("total")), tr.I16(t, "ba2_pdata_high.i16"), tr.I16(t, "ba2_pdata_low.i16"), tr.I16(t, "ba2_pdata_all.i16"), int32(tr.Map("uba")["f_10"]))
				state := tr.Map("uba")
				u.F14, u.F18, u.F20, u.F28 = int32(state["f_14"]), int32(state["f_18"]), int32(state["f_20"]), state["f_28"]
				for k, v := range map[string]int64{"f_08": int64(u.F08), "f_0c": int64(u.F0c), "f_10": int64(u.F10), "f_1c": int64(u.F1c)} {
					if v != state[k] {
						t.Fatalf("uba %s = %d, want %d", k, v, state[k])
					}
				}
				grid := tr.I32(t, "grid.i32")
				ml := make([]BABeatInfo, len(grid)/3)
				for i := range ml {
					ml[i] = BABeatInfo{Bpm: grid[3*i+2], NumBar: grid[3*i+1], Pos: grid[3*i]}
				}
				legacy := int32(len(tr.Records(t, "ba2_uem.bin")))
				r := AnalyzeFocus(ml, int32(tr.Int("legacy_bpm_x100")), legacy, int32(tr.Int("ml_bpm")), int32(tr.Int("sr")), int32(tr.Int("n")), int32(tr.Int("offset")), u)
				if r.Err != nil || !r.Valid {
					t.Fatalf("valid=%v err=%v", r.Valid, r.Err)
				}
				if b := math.Float32bits(r.Bpm); b != uint32(tr.Int("focus_bpm_bits")) || r.BpmX100() != int32(tr.Int("focus_bpm_x100")) || r.Flag != tr.Bool("focus_flag") {
					t.Errorf("bpm %#x x100 %d flag %v, want %#x %d %v", b, r.BpmX100(), r.Flag, tr.Int("focus_bpm_bits"), tr.Int("focus_bpm_x100"), tr.Bool("focus_flag"))
				}
				if err := diffBeats(r.Beats, fromRecords(tr.Records(t, "focus.bin"))); err != nil {
					t.Error(err)
				}
			})
		}
	})
}

func readAll(t *testing.T, fsys fs.FS, name string) []byte {
	t.Helper()
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
