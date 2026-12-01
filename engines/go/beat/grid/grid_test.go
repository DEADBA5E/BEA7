package grid

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/dbn"
)

type beatListCase struct {
	Beats    [][2]int64 `json:"beats"`
	List     [][5]int64 `json:"list"`
	MeanBits uint64     `json:"mean_bits"`
	MedBits  uint64     `json:"bpm_bits"`
	NSamples int64      `json:"n_samples"`
	SR       int        `json:"sr"`
}

type convertCase struct {
	BPM        int32      `json:"bpm"`
	Beats      [][3]int32 `json:"beats"`
	First      []int64    `json:"first"`
	Hendou     bool       `json:"hendou"`
	Length     int64      `json:"length"`
	Out        [][5]int64 `json:"out"`
	OutBPM     int32      `json:"out_bpm"`
	PQT2       string     `json:"pqt2"`
	PQTZ       string     `json:"pqtz"`
	RangeIndex int        `json:"range_index"`
	SR         int        `json:"sr"`
}

type gridCases struct {
	BeatList []beatListCase `json:"beat_list"`
	Convert  []convertCase  `json:"convert"`
}

type wiredRef struct {
	DBN          [][2]uint32 `json:"dbn"`
	Final        string      `json:"final"`
	FinalBPM     int32       `json:"final_bpm"`
	Focus        [][3]int64  `json:"focus"`
	FocusBPMx100 int32       `json:"focus_bpm_x100"`
	Grid         string      `json:"grid"`
	MLBPM        int32       `json:"ml_bpm"`
	N            int64       `json:"n"`
	PQT2         string      `json:"pqt2"`
	PQTZ         string      `json:"pqtz"`
	SR           int         `json:"sr"`
	WindowCount  int64       `json:"window_count"`
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func checkBeatList(t *testing.T, k int, cs beatListCase) {
	beats := make([]dbn.Beat, len(cs.Beats))
	for i, b := range cs.Beats {
		beats[i] = dbn.Beat{Num: int32(b[1]), Time: math.Float32frombits(uint32(b[0]))}
	}
	bl := GetBeatList(beats, cs.NSamples, cs.SR, 4)
	if len(bl) != len(cs.List) {
		t.Errorf("case %d: %d entries, want %d", k, len(bl), len(cs.List))
		return
	}
	for i, e := range bl {
		if w := cs.List[i]; [5]int64{e.Index, e.BPM, e.Pos, e.Msec, e.NumBar} != w {
			t.Errorf("case %d entry %d: got %+v, want %v", k, i, e, w)
			return
		}
	}
	if len(bl) == 0 {
		return
	}
	if g := math.Float64bits(GetBPM(bl, true)); g != cs.MedBits {
		t.Errorf("case %d: median bits %#x, want %#x", k, g, cs.MedBits)
	}
	if g := math.Float64bits(GetBPM(bl, false)); g != cs.MeanBits {
		t.Errorf("case %d: mean bits %#x, want %#x", k, g, cs.MeanBits)
	}
}

func checkConvert(t *testing.T, k int, cs convertCase) {
	beats := make([]BABeatInfo, len(cs.Beats))
	for i, b := range cs.Beats {
		beats[i] = BABeatInfo{BPM: b[2], Num: b[1], Pos: b[0]}
	}
	arr, bpm := ConvertToMicrosec(beats, cs.SR, cs.Length, cs.BPM, cs.Hendou, cs.RangeIndex)
	if bpm != cs.OutBPM || len(arr) != len(cs.Out) {
		t.Errorf("case %d: %d beats at bpm %d, want %d at %d", k, len(arr), bpm, len(cs.Out), cs.OutBPM)
		return
	}
	for i, e := range arr {
		if w := cs.Out[i]; [5]int64{int64(e.Num), int64(e.BPM), int64(e.Ms), int64(e.Frac), int64(e.Extra)} != w {
			t.Errorf("case %d beat %d: got %+v, want %v", k, i, e, w)
			return
		}
	}
	if cs.First != nil {
		if ms, bar := FirstBeatPos(arr, bpm, -1, -1); ms != cs.First[0] || bar != cs.First[1] {
			t.Errorf("case %d: first beat (%d, %d), want %v", k, ms, bar, cs.First)
		}
	}
	if w, _ := hex.DecodeString(cs.PQTZ); !bytes.Equal(PQTZTag(arr), w) {
		t.Errorf("case %d: PQTZ differs", k)
	}
	if w, _ := hex.DecodeString(cs.PQT2); len(arr) > 0 && !bytes.Equal(PQT2Tag(arr, 1, 0, 0), w) {
		t.Errorf("case %d: PQT2 differs", k)
	}
}

func TestCases(t *testing.T) {
	var c gridCases
	readJSON(t, "testdata/cases.json", &c)
	t.Run("synthetic", func(t *testing.T) {
		for _, tc := range []struct {
			check func(t *testing.T)
			name  string
		}{
			{check: func(t *testing.T) {
				for k, cs := range c.BeatList {
					checkBeatList(t, k, cs)
				}
			}, name: "beat-list"},
			{check: func(t *testing.T) {
				for k, cs := range c.Convert {
					checkConvert(t, k, cs)
				}
			}, name: "convert"},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
}

func gridBytes(ba []BABeatInfo) []byte {
	var b []byte
	for _, x := range ba {
		b = binary.LittleEndian.AppendUint32(b, uint32(x.Pos))
		b = binary.LittleEndian.AppendUint32(b, uint32(x.Num))
		b = binary.LittleEndian.AppendUint32(b, uint32(x.BPM))
	}
	return b
}

func finalBytes(arr []DetailedBeatInfo) []byte {
	var b []byte
	for _, e := range arr {
		for _, v := range []uint32{uint32(e.Num), uint32(e.BPM), e.Ms, uint32(e.Frac), uint32(e.Extra)} {
			b = binary.LittleEndian.AppendUint32(b, v)
		}
	}
	return b
}

func focusBeats(ref wiredRef) []BABeatInfo {
	out := make([]BABeatInfo, len(ref.Focus))
	for i, r := range ref.Focus {
		out[i] = BABeatInfo{BPM: FocusBPM(math.Float32frombits(uint32(r[2]))), Num: int32(r[1]), Pos: int32(r[0])}
	}
	return out
}

func checkWired(t *testing.T, ref wiredRef) {
	beats := make([]dbn.Beat, len(ref.DBN))
	for i, b := range ref.DBN {
		beats[i] = dbn.Beat{Num: int32(b[1]), Time: math.Float32frombits(b[0])}
	}
	ba, bpm := BeatListToBA(AnalyzeResult(beats, ref.WindowCount, ref.SR))
	if bpm != ref.MLBPM || sha(gridBytes(ba)) != ref.Grid {
		t.Errorf("beat list: bpm %d, digest %s; want %d, %s", bpm, sha(gridBytes(ba)), ref.MLBPM, ref.Grid)
	}
	arr, fbpm := ConvertToMicrosec(focusBeats(ref), ref.SR, ref.N, ref.FocusBPMx100, false, 1)
	if fbpm != ref.FinalBPM || sha(finalBytes(arr)) != ref.Final {
		t.Errorf("grid: bpm %d, digest %s; want %d, %s", fbpm, sha(finalBytes(arr)), ref.FinalBPM, ref.Final)
	}
	if sha(PQTZTag(arr)) != ref.PQTZ {
		t.Error("PQTZ differs from rekordbox's ANLZ0000.DAT")
	}
	if sha(PQT2Tag(arr, 1, 0, 0)) != ref.PQT2 {
		t.Error("PQT2 differs from rekordbox's ANLZ0000.EXT")
	}
}

func TestWired(t *testing.T) {
	var refs map[string]wiredRef
	readJSON(t, "testdata/wired.json", &refs)
	t.Run("grid", func(t *testing.T) {
		for _, tc := range []struct{ name string }{
			{"110014017"}, {"15495181"}, {"17765000"}, {"186220684"}, {"209453219"}, {"230060979"}, {"241389004"}, {"258455905"},
			{"2905472"}, {"3151758"}, {"64852368"}, {"69443345"}, {"72790926"}, {"75837571"}, {"76160460"}, {"79570927"},
		} {
			t.Run(tc.name, func(t *testing.T) { checkWired(t, refs[tc.name]) })
		}
	})
}
