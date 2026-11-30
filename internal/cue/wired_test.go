package cue

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/internal/assets"
	"github.com/DEADBA5E/DEADBEA7/internal/beat/beattest"
	"github.com/DEADBA5E/DEADBEA7/internal/cue/model"
	"github.com/DEADBA5E/DEADBEA7/internal/phrase"
)

type wiredCase struct{ id, rows string }

type dumpMeta struct {
	Cues      []map[string]any `json:"cues"`
	Grid      [][2]int         `json:"grid"`
	Mood      int              `json:"mood"`
	Mpeg      bool             `json:"mpeg"`
	PVBR      []int            `json:"pvbr"`
	PVBRTotal int              `json:"pvbr_total"`
	Pairs     [][2]float64     `json:"pairs"`
	PairsBits []uint32         `json:"pairs_bits"`
	Path      string           `json:"path"`
	Phrases   [][2]int         `json:"phrases"`
	Positions []int64          `json:"positions"`
	Rows      []int            `json:"rows"`
	SR        int              `json:"sr"`
	Total     [][2]float64     `json:"total"`
	TotalBits []uint32         `json:"total_bits"`
}

type dump struct {
	dir, id string
	meta    dumpMeta
}

func loadDump(t *testing.T, id string) dump {
	t.Helper()
	d := dump{dir: filepath.Join(beattest.Dir(t, "RB_STAGES", "stages"), "cue", "wired", id), id: id}
	b, err := os.ReadFile(filepath.Join(d.dir, "meta.json"))
	if err != nil {
		t.Skipf("no cue stage dump for %s (set RB_STAGES to the directory holding cue/)", id)
	}
	if err := json.Unmarshal(b, &d.meta); err != nil {
		t.Fatal(err)
	}
	return d
}

func (d dump) read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(d.dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (d dump) f32(t *testing.T, name string) []float32 {
	b := d.read(t, name)
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out
}

func (d dump) f64(t *testing.T, name string) []float64 {
	b := d.read(t, name)
	out := make([]float64, len(b)/8)
	for i := range out {
		out[i] = math.Float64frombits(binary.LittleEndian.Uint64(b[8*i:]))
	}
	return out
}

func (d dump) i64(t *testing.T, name string) []int64 {
	b := d.read(t, name)
	out := make([]int64, len(b)/8)
	for i := range out {
		out[i] = int64(binary.LittleEndian.Uint64(b[8*i:]))
	}
	return out
}

func (d dump) fed(t *testing.T) ([]float32, []float32) {
	b := d.read(t, "fed.s16")
	n := len(b) / 4
	L, R := make([]float32, n), make([]float32, n)
	for i := 0; i < n; i++ {
		L[i] = float32(int16(binary.LittleEndian.Uint16(b[4*i:])))
		R[i] = float32(int16(binary.LittleEndian.Uint16(b[4*i+2:])))
	}
	return L, R
}

func wiredAudio(t *testing.T, d dump) string {
	dir := os.Getenv("RB_WIRED")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, "Downloads", "The_WIRED_CD_Rip_Sample_Mash_Share-2769")
	}
	p := filepath.Join(dir, filepath.Base(d.meta.Path))
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

func (d dump) input(t *testing.T, L, R []float32) Input {
	in := Input{L: L, Mood: d.meta.Mood, Path: wiredAudio(t, d), R: R, SR: d.meta.SR}
	for _, g := range d.meta.Grid {
		in.Grid = append(in.Grid, BeatRef{Ms: g[1], Num: g[0]})
	}
	for _, p := range d.meta.Phrases {
		in.Phrases = append(in.Phrases, Phrase{Beat: p[0], Kind: p[1]})
	}
	return in
}

func (d dump) wantRows() []Row {
	var out []Row
	for _, c := range d.meta.Cues {
		i := func(k string) int { return int(c[k].(float64)) }
		out = append(out, Row{Color: i("Color"), ColorTableIndex: i("ColorTableIndex"), Comment: c["Comment"].(string),
			InFrame: i("InFrame"), InMpegAbs: i("InMpegAbs"), InMpegFrame: i("InMpegFrame"), InMsec: i("InMsec"),
			Kind: i("Kind"), OutMsec: i("OutMsec")})
	}
	return out
}

func bitsEqual32(a, b []float32) bool {
	return slices.EqualFunc(a, b, func(x, y float32) bool { return math.Float32bits(x) == math.Float32bits(y) })
}

type replay struct {
	feats [][]float32
	i     int
	xgb   []float32
	xin   []float64
}

func (r *replay) Features(w []float32) ([]float32, error) {
	f := r.feats[r.i]
	r.i++
	return f, nil
}

func (r *replay) XGB(x []float64, n, width int) ([]float32, error) {
	r.xin = append([]float64(nil), x...)
	return r.xgb, nil
}

func (d dump) replay(t *testing.T) *replay {
	f := d.f32(t, "features.f32")
	r := &replay{xgb: d.f32(t, "xgb_out.f32")}
	off := 0
	for _, rows := range d.meta.Rows {
		r.feats = append(r.feats, f[off:off+rows*512])
		off += rows * 512
	}
	return r
}

func openModels(t *testing.T) *model.Models {
	t.Helper()
	p, err := assets.Open()
	if err != nil {
		t.Skipf("no rekordbox assets: %v", err)
	}
	m, err := model.Open(p.FS, model.Dir)
	if err != nil {
		t.Skipf("no cue models in %s: %v", p.Source, err)
	}
	return m
}

func TestWired(t *testing.T) {
	if testing.Short() {
		t.Skip("whole-track cue analysis of the 16 Wired tracks")
	}
	t.Run("replayed", func(t *testing.T) {
		wiredCases := []wiredCase{
			{id: "110014017", rows: "1/2393/358/179/28009/-1/255/0/CUE(Auto) 2/425/63/31/1615/-1/255/0/CUE(Auto) 3/7639/1145/572/98588/-1/255/0/CUE(Auto) 5/31249/4687/2343/421402/-1/255/0/CUE(Auto)"},
			{id: "15495181", rows: "1/1901/285/142/18491/-1/255/0/CUE(Auto) 2/470/70/35/2372/-1/255/0/CUE(Auto) 3/89634/13445/6722/1289785/-1/255/0/CUE(Auto) 5/97263/14589/7294/1432422/-1/255/0/CUE(Auto)"},
			{id: "17765000", rows: "1/1528/229/114/14083/-1/255/0/CUE(Auto) 2/150862/22629/11314/2261082/-1/255/0/CUE(Auto) 3/165084/24762/12381/2475073/-1/255/0/CUE(Auto) 5/264640/39696/19848/4074597/-1/255/0/CUE(Auto)"},
			{id: "186220684", rows: "1/334/50/25/1460/-1/255/0/CUE(Auto) 2/21204/3180/1590/336507/-1/255/0/CUE(Auto) 3/83813/12571/6285/1408974/-1/255/0/CUE(Auto) 5/104683/15702/7851/1726713/-1/255/0/CUE(Auto)"},
			{id: "209453219", rows: "1/114/17/8/0/-1/255/0/CUE(Auto) 2/5435/815/407/55672/-1/255/0/CUE(Auto) 3/16077/2411/1205/174193/-1/255/0/CUE(Auto) 5/111854/16778/8389/1282523/-1/255/0/CUE(Auto)"},
			{id: "230060979", rows: "1/1727/259/129/20309/-1/255/0/CUE(Auto) 2/423/63/31/1902/-1/255/0/CUE(Auto) 3/4336/650/325/52234/-1/255/0/CUE(Auto) 5/132162/19824/9912/2244490/-1/255/0/CUE(Auto)"},
			{id: "241389004", rows: "1/144/21/10/0/-1/255/0/CUE(Auto) 2/114999/17249/8624/1658068/-1/255/0/CUE(Auto) 3/147814/22172/11086/2176520/-1/255/0/CUE(Auto) 5/328300/49245/24622/4979334/-1/255/0/CUE(Auto)"},
			{id: "258455905", rows: "1/1739/260/130/16582/-1/255/0/CUE(Auto) 2/427/64/32/2007/-1/255/0/CUE(Auto) 3/38466/5769/2884/542963/-1/255/0/CUE(Auto) 5/172261/25839/12919/2486722/-1/255/0/CUE(Auto)"},
			{id: "2905472", rows: "1/345/51/25/729/-1/255/0/CUE(Auto) 2/1967/295/147/24896/-1/255/0/CUE(Auto) 3/8454/1268/634/132433/-1/255/0/CUE(Auto) 5/146307/21946/10973/2508611/-1/255/0/CUE(Auto)"},
			{id: "3151758", rows: "1/1173/175/87/7999/-1/255/0/CUE(Auto) 2/7392/1108/554/69349/-1/255/0/CUE(Auto) 3/32271/4840/2420/341180/-1/255/0/CUE(Auto) 5/60260/9039/4519/646908/-1/255/0/CUE(Auto)"},
			{id: "64852368", rows: "1/663/99/49/8036/-1/255/0/CUE(Auto) 2/223/33/16/0/-1/255/0/CUE(Auto) 3/49926/7488/3744/923605/-1/255/0/CUE(Auto) 5/113265/16989/8494/2046155/-1/255/0/CUE(Auto)"},
			{id: "69443345", rows: "1/252/37/18/417/-1/255/0/CUE(Auto) 2/2833/424/212/32753/-1/255/0/CUE(Auto) 3/13157/1973/986/136253/-1/255/0/CUE(Auto) 5/147375/22106/11053/2030482/-1/255/0/CUE(Auto)"},
			{id: "72790926", rows: "1/219/32/16/0/-1/255/0/CUE(Auto) 2/101548/15232/7616/1774756/-1/255/0/CUE(Auto) 3/122880/18432/9216/2155541/-1/255/0/CUE(Auto) 5/133546/20031/10015/2349797/-1/255/0/CUE(Auto)"},
			{id: "75837571", rows: "1/89/13/6/0/-1/255/0/CUE(Auto) 2/135618/20342/10171/1411906/-1/255/0/CUE(Auto) 3/158206/23730/11865/1680370/-1/255/0/CUE(Auto) 5/169500/25425/12712/1788927/-1/255/0/CUE(Auto)"},
			{id: "76160460", rows: "1/2053/307/153/17780/-1/255/0/CUE(Auto) 2/460/69/34/1667/-1/255/0/CUE(Auto) 3/42407/6361/3180/556178/-1/255/0/CUE(Auto) 5/123115/18467/9233/1637626/-1/255/0/CUE(Auto)"},
			{id: "79570927", rows: "1/56/8/4/0/-1/255/0/CUE(Auto) 2/13771/2065/1032/221174/-1/255/0/CUE(Auto) 3/75490/11323/5661/1298666/-1/255/0/CUE(Auto) 5/130351/19552/9776/2235637/-1/255/0/CUE(Auto)"},
		}
		for _, tc := range wiredCases {
			t.Run(tc.id, func(t *testing.T) {
				d := loadDump(t, tc.id)
				L, R := d.fed(t)
				pcm22, over := resample22k(L, R, d.meta.SR)
				if !bitsEqual32(pcm22, d.f32(t, "pcm22.f32")) || over != 0 {
					t.Errorf("pcm22 differs (%d samples, overread %d)", len(pcm22), over)
				}
				in := d.input(t, L, R)
				ms := make([]int, len(in.Grid))
				for i, b := range in.Grid {
					ms[i] = b.Ms
				}
				beats := beatSamples(ms, d.meta.SR)
				if !slices.Equal(beats, d.i64(t, "beats.i64")) {
					t.Errorf("beat samples differ")
				}
				if pos, _, ok := positions(beats, d.meta.SR, in.Phrases); !ok || !slices.Equal(pos, d.meta.Positions) {
					t.Errorf("positions %v, want %v", pos, d.meta.Positions)
				}
				rp := d.replay(t)
				r, err := Analyze(rp, in)
				if err != nil {
					t.Fatal(err)
				}
				xin := d.f64(t, "xgb_in.f64")
				if !slices.EqualFunc(xin, rp.xin, func(a, b float64) bool { return math.Float64bits(a) == math.Float64bits(b) }) {
					t.Errorf("xgb input differs")
				}
				if !bitsEqual32(r.Scores, d.f32(t, "scores.f32")) {
					t.Errorf("scores differ")
				}
				for i, p := range r.Pairs {
					if p.Key != int(d.meta.Pairs[i][0]) || math.Float32bits(p.Score) != d.meta.PairsBits[i] {
						t.Errorf("pair %d: %v, want %v", i, p, d.meta.Pairs[i])
					}
				}
				if len(r.Total) != len(d.meta.Total) {
					t.Fatalf("%d totals, want %d", len(r.Total), len(d.meta.Total))
				}
				for i, p := range r.Total {
					if p.Key != int(d.meta.Total[i][0]) || math.Float32bits(p.Score) != d.meta.TotalBits[i] {
						t.Errorf("total %d: %v, want %v", i, p, d.meta.Total[i])
					}
				}
				if want := rowsString(d.wantRows()); want != tc.rows {
					t.Fatalf("dump rows %s differ from the recorded DB rows", want)
				}
				if in.Path == "" {
					t.Skip("Wired MP3 not found (set RB_WIRED): PVBR and rows not checked")
				}
				mf, err := ScanMpegFile(in.Path)
				if err != nil {
					t.Fatal(err)
				}
				if total, tab := mf.PVBR(); total != d.meta.PVBRTotal || !slices.Equal(tab, d.meta.PVBR) {
					t.Errorf("PVBR differs from the ANLZ tag (total %d, want %d)", total, d.meta.PVBRTotal)
				}
				if got := rowsString(r.Rows); got != tc.rows {
					t.Errorf("rows %s, want %s", got, tc.rows)
				}
			})
		}
	})
	t.Run("models", func(t *testing.T) {
		m := openModels(t)
		for _, id := range []string{"110014017", "15495181", "17765000", "186220684", "209453219", "230060979", "241389004", "258455905", "2905472", "3151758", "64852368", "69443345", "72790926", "75837571", "76160460", "79570927"} {
			t.Run(id, func(t *testing.T) {
				d := loadDump(t, id)
				L, R := d.fed(t)
				in := d.input(t, L, R)
				r, err := Analyze(m, in)
				if err != nil {
					t.Fatal(err)
				}
				if !bitsEqual32(slices.Concat(r.Detail.Features...), d.f32(t, "features.f32")) {
					t.Errorf("samplecnn features differ from the app's")
				}
				if !bitsEqual32(r.Detail.XGBOut, d.f32(t, "xgb_out.f32")) {
					t.Errorf("xgb outputs differ from the app's")
				}
				if in.Path == "" {
					t.Skip("Wired MP3 not found (set RB_WIRED): rows not checked")
				}
				if got, want := rowsString(r.Rows), rowsString(d.wantRows()); got != want {
					t.Errorf("rows %s, DB %s", got, want)
				}
			})
		}
	})
	t.Run("phrases", func(t *testing.T) {
		for _, id := range []string{"110014017", "15495181", "17765000", "186220684", "209453219", "230060979", "241389004", "258455905", "2905472", "3151758", "64852368", "69443345", "72790926", "75837571", "76160460", "79570927"} {
			t.Run(id, func(t *testing.T) {
				d := loadDump(t, id)
				b, err := os.ReadFile(filepath.Join(beattest.Dir(t, "RB_STAGES", "stages"), "phrase", "wired", id, "meta.json"))
				if err != nil {
					t.Skip("no phrase stage dump")
				}
				var pm struct {
					BPM100 int      `json:"bpm100"`
					Beats  [][3]int `json:"beats"`
				}
				if err := json.Unmarshal(b, &pm); err != nil || len(pm.Beats) == 0 {
					t.Fatalf("phrase dump without a grid: %v", err)
				}
				beats := make([]phrase.Beat, len(pm.Beats))
				for i, x := range pm.Beats {
					beats[i] = phrase.Beat{Ms: x[2], Num: x[0], Tempo100: x[1]}
				}
				L, R := d.fed(t)
				in := d.input(t, L, R)
				want := slices.Clone(in.Phrases)
				ok, err := in.ComputePhrases(beats, pm.BPM100, 0)
				if err != nil || !ok {
					t.Fatalf("no phrases: %v", err)
				}
				if in.Mood != d.meta.Mood || !slices.Equal(in.Phrases, want) {
					t.Errorf("mood %d, phrases %v; want %d, %v", in.Mood, in.Phrases, d.meta.Mood, want)
				}
			})
		}
	})
}
