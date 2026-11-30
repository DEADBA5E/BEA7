package key

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/internal/audio/pcm"
)

func stagesDir(t *testing.T) string {
	t.Helper()
	root := os.Getenv("RB_STAGES")
	if root == "" {
		_, file, _, _ := runtime.Caller(0)
		root = filepath.Join(filepath.Dir(file), "..", "..", ".cache", "stages")
	}
	if _, err := os.Stat(root); err != nil {
		t.Skipf("no DEADBEA7-v0 stage dumps at %s (set RB_STAGES)", root)
	}
	return root
}

func stageFile(t *testing.T, set, id, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(stagesDir(t), set, id, name))
	if err != nil {
		t.Skipf("no %s/%s stage dump: %v", set, id, err)
	}
	return b
}

func f32s(b []byte) []float32 {
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v
}

func i16s(b []byte) []int16 {
	v := make([]int16, len(b)/2)
	for i := range v {
		v[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return v
}

func firstDiff(a, b []float32) int {
	n := min(len(a), len(b))
	for i := range n {
		if math.Float32bits(a[i]) != math.Float32bits(b[i]) {
			return i
		}
	}
	if len(a) != len(b) {
		return n
	}
	return -1
}

func toBeats(b [][3]int) []Beat {
	out := make([]Beat, len(b))
	for i, x := range b {
		out[i] = Beat{BeatInBar: x[0], Ms: x[2], Tempo100: x[1]}
	}
	return out
}

func scanDigest(s *Scan) string {
	v := []float32{float32(s.Best0), float32(s.Hop), float32(s.Key), float32(s.Nfr), float32(s.Second), float32(s.Second0), float32(s.Top), float32(s.Top2)}
	v = append(v, s.Chroma[:]...)
	for _, x := range s.Votes {
		v = append(v, float32(x))
	}
	return digestF32(v)
}

func resultDigest(r *Result) string {
	v := []float32{float32(r.FullKey), float32(r.FullSecond), float32(r.Key), float32(r.Nbuf), float32(r.Nseg), float32(r.Pitch), float32(r.Step)}
	if r.Flag {
		v = append(v, 1)
	}
	v = append(v, r.PitchAcc[:]...)
	for _, s := range r.Segments {
		v = append(v, float32(s[0]), float32(s[1]))
	}
	return digestF32(v) + " " + digestF32(r.Cut)
}

var synthAm = synthSpec{bpm100: 12800, chord: [3]int{22000, 26163, 32963}, seed: 1, sr: 44100, stereo: true}

func spec(s synthSpec, tenths, sr int, stereo bool) synthSpec {
	s.tenths, s.sr, s.stereo = tenths, sr, stereo
	return s
}

func TestFeed(t *testing.T) {
	t.Run("synthetic", func(t *testing.T) {
		for _, tc := range []struct {
			name, want string
			spec       synthSpec
		}{
			{name: "stereo-44100", spec: spec(synthAm, 30, 44100, true), want: "14e3edb3534cec670153f9934b48bba31cdf4cb048c3cee60d1971e8f2a7b060"},
			{name: "mono-48000", spec: spec(synthAm, 25, 48000, false), want: "60b4bd95ce254c10682dc74dc803a15ea6c4296146688a68c58d45ad275aa57a"},
			{name: "stereo-96000", spec: spec(synthAm, 10, 96000, true), want: "6fad20b9eba75c94e797b3ea8b1acc36700b8be5edd25620ff36904206123871"},
			{name: "stereo-30s", spec: spec(synthAm, 301, 44100, true), want: "c4cd3e6f7ee29d523dbacf2f15c8b7e8305868721ca6937973ff759cb2808a8e"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				p, _ := synthPCMOf(tc.spec)
				kp, total := Feed(p.Data, tc.spec.stereo, p.Length, tc.spec.sr)
				if total != p.Length-1 || len(kp) != total/Decimation(tc.spec.sr) {
					t.Fatalf("total %d, %d key samples", total, len(kp))
				}
				if got := digestF32(kp); got != tc.want {
					t.Errorf("key PCM %s, want %s", got, tc.want)
				}
			})
		}
	})
}

func TestCutBeats(t *testing.T) {
	t.Run("synthetic", func(t *testing.T) {
		for _, tc := range []struct {
			name, want string
			spec       synthSpec
		}{
			{name: "44100", spec: spec(synthAm, 15, 44100, true), want: "c69e61092f061c093e6c246a5b214963cd105898602685f5ff8aae00b0bd7ea3"},
			{name: "48000", spec: spec(synthAm, 10, 48000, false), want: "dc58bd82a2eeda47ad3cf380614b09f51ff67ea3759531be5311f7b2deee0deb"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				kp := synthKeyPCM(tc.spec)
				out := make([]float32, len(kp))
				CutBeats(out, kp, tc.spec.sr)
				if got := digestF32(out); got != tc.want {
					t.Errorf("CutBeats %s, want %s", got, tc.want)
				}
			})
		}
	})
}

func TestPitchDetect(t *testing.T) {
	check := func(t *testing.T, s synthSpec, pitch int, want string) {
		kp := synthKeyPCM(s)
		p, acc := PitchDetect(kp, mul(float32(s.sr), 0.125))
		if got := digestF32(acc[:]); p != pitch || got != want {
			t.Errorf("pitch %d acc %s, want %d %s", p, got, pitch, want)
		}
	}
	t.Run("short", func(t *testing.T) {
		for _, tc := range []struct {
			name, want string
			pitch      int
			spec       synthSpec
		}{
			{name: "3s", pitch: -1, spec: spec(synthAm, 30, 44100, true), want: "8978f410422c0c664711ca4760e8e8ad53bef470b0625e297a933386ebd99ef1"},
		} {
			t.Run(tc.name, func(t *testing.T) { check(t, tc.spec, tc.pitch, tc.want) })
		}
	})
	t.Run("long", func(t *testing.T) {
		if testing.Short() {
			t.Skip("30 s of key PCM")
		}
		for _, tc := range []struct {
			name, want string
			pitch      int
			spec       synthSpec
		}{
			{name: "31s", pitch: 440, spec: spec(synthAm, 310, 44100, true), want: "39f10e6975988f6a95a400923478f341bcba9985adf8b7deed5b4622d48a9b00"},
			{name: "31s-48000-detuned", pitch: 444, spec: synthSpec{bpm100: 9000, chord: [3]int{26440, 33313, 39614}, seed: 3, sr: 48000, tenths: 310}, want: "0f31145bba5b70e6d9c815fd187cb6ec6a5741c47133609cad4d9f1404816567"},
		} {
			t.Run(tc.name, func(t *testing.T) { check(t, tc.spec, tc.pitch, tc.want) })
		}
	})
}

func TestKeyCodeScale(t *testing.T) {
	t.Run("synthetic", func(t *testing.T) {
		for _, tc := range []struct {
			full, name, seg string
			spec            synthSpec
		}{
			{full: "b8ea0cca7a6330baf8402f279cd545146d65ee5279a77a3224213390f2d9bfda", name: "short", seg: "426887f3fc1332dcfa28252bafb29d1686f05e25d6aa2bad7c755a6c63e5dcf1", spec: spec(synthAm, 80, 44100, true)},
			{full: "f5b6380acf7d1f49f28cb3ae19dbbde7c3bde0d9c927714b9daab509f711cd1c", name: "long", seg: "7950709e7b4c86ff84c7fe24d033084b481dac2f1444aaeda84145ce58de226f", spec: spec(synthAm, 450, 48000, true)},
		} {
			t.Run(tc.name, func(t *testing.T) {
				kp := synthDirectKeyPCM(tc.spec)
				sr8 := mul(float32(tc.spec.sr), 0.125)
				kern := newKcsKernels()
				full := keyCodeScale(kp, tc.spec.sr, sr8, 440, 0, 0, kern)
				seg := keyCodeScale(kp[len(kp)/3:2*len(kp)/3], tc.spec.sr, sr8, 440, 1, 1, kern)
				if got := scanDigest(full); got != tc.full {
					t.Errorf("full scan %s, want %s (%+v)", got, tc.full, *full)
				}
				if got := scanDigest(seg); got != tc.seg {
					t.Errorf("segment scan %s, want %s (%+v)", got, tc.seg, *seg)
				}
			})
		}
	})
}

func TestAnalyze(t *testing.T) {
	check := func(t *testing.T, s synthSpec, nbeats, key int, want string) {
		p, beats := synthPCMOf(s)
		if nbeats >= 0 {
			beats = beats[:nbeats]
		}
		r, err := Analyze(p, beats, s.bpm100)
		if err != nil {
			t.Fatal(err)
		}
		if got := resultDigest(r); r.Key != key || got != want {
			t.Errorf("key %d result %s, want %d %s", r.Key, got, key, want)
		}
	}
	t.Run("tiled", func(t *testing.T) {
		for _, tc := range []struct {
			key, nbeats int
			name, want  string
			spec        synthSpec
		}{
			{key: 12, name: "no-grid", nbeats: 0, spec: spec(synthAm, 4, 48000, false), want: "a2f89be0e5f0b12987245bf91bcc7c7bbcf36e30ea9e0437526657c1a37ac305 9b2fc3e2e3d9921150bb0d5cc285b50f5e5ed13b5daefd331b71701767b96421"},
		} {
			t.Run(tc.name, func(t *testing.T) { check(t, tc.spec, tc.nbeats, tc.key, tc.want) })
		}
	})
	t.Run("whole", func(t *testing.T) {
		if testing.Short() {
			t.Skip("whole-track key analysis of synthetic tracks")
		}
		for _, tc := range []struct {
			key, nbeats int
			name, want  string
			spec        synthSpec
		}{
			{key: 12, name: "tiled-grid", nbeats: -1, spec: spec(synthAm, 12, 44100, true), want: "cce3755802bf224f5136c5529d93328754ab0542fe8c1336dd804b47ea3bf68a 27c2124f245888ea4907be4182211b0471b8fa505e2b3ee162b7352638b60961"},
			{key: 12, name: "a-minor-8s", nbeats: -1, spec: spec(synthAm, 80, 44100, true), want: "14b4bc957bde72c3712d9c1adf776ac8e4b5bffae491851a1517a3f424765e50 c4bcb8d9e1c19d83350701d363c0f50f81363e6113606963a8d1abbd4d4e2521"},
			{key: 12, name: "a-minor-40s", nbeats: -1, spec: spec(synthAm, 400, 48000, true), want: "cbc49b2c3ff34bd4446ec3cfefd9e884e8f994467058f7771809453935500850 60fd30a9b970c23b4f013bb695067f0d7b2d02d6bd639ed81bf54cfe41315351"},
			{key: 3, name: "c-major-35s-mono", nbeats: -1, spec: synthSpec{bpm100: 9000, chord: [3]int{26163, 32963, 39200}, seed: 7, sr: 44100, tenths: 350}, want: "a903d6478c6619d659796526d9ea75a3b8f76a6cc76e35d943db031df9acde79 5cc79b078ff08dff5c07527720acde423e08d0d7032e20cadb20d2617c5f6aa8"},
			{key: 3, name: "c-major-35s-no-grid", nbeats: 0, spec: synthSpec{bpm100: 9000, chord: [3]int{26163, 32963, 39200}, seed: 7, sr: 44100, tenths: 350}, want: "70444cdbdd1e37a5f8e13eb6e55baefe0aa04f58c419c8128845aa6fbb7a184e 5cc79b078ff08dff5c07527720acde423e08d0d7032e20cadb20d2617c5f6aa8"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				check(t, tc.spec, tc.nbeats, tc.key, tc.want)
			})
		}
	})
	t.Run("errors", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			sr   int
		}{{name: "22050", sr: 22050}, {name: "96000", sr: 96000}, {name: "zero", sr: 0}} {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := GetKey(make([]float32, 100), nil, 12000, tc.sr, 800); err == nil {
					t.Error("no error")
				}
			})
		}
	})
}

type dumpMeta struct {
	Beats  [][3]int `json:"beats"`
	Bpm100 int      `json:"bpm100"`
	Flag   bool     `json:"flag"`
	Full   struct {
		Best0   int      `json:"best0"`
		Chroma  []uint32 `json:"chroma"`
		Hop     int      `json:"hop"`
		Key     int      `json:"key"`
		Nfr     int      `json:"nfr"`
		Second  int      `json:"second"`
		Second0 int      `json:"second0"`
		Top     int      `json:"top"`
		Top2    int      `json:"top2"`
		Votes   []int    `json:"votes"`
	} `json:"full"`
	Key      string   `json:"key"`
	KeyCode  int      `json:"key_code"`
	Nbuf     int      `json:"nbuf"`
	Nkey     int      `json:"nkey"`
	Nseg     int      `json:"nseg"`
	Pitch    int      `json:"pitch"`
	PitchAcc []uint32 `json:"pitch_acc"`
	SR       int      `json:"sr"`
	Segments [][2]int `json:"segments"`
	Step     int      `json:"step"`
	Total    int      `json:"total"`
}

func loadMeta(t *testing.T, id string) dumpMeta {
	t.Helper()
	var m dumpMeta
	if err := json.Unmarshal(stageFile(t, "key/wired", id, "meta.json"), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func checkStages(t *testing.T, m dumpMeta, r *Result, key int) {
	t.Helper()
	if r.Step != m.Step || r.Nseg != m.Nseg || r.Flag != m.Flag || r.Nbuf != m.Nbuf {
		t.Fatalf("step/nseg/flag/nbuf %d %d %v %d, want %d %d %v %d", r.Step, r.Nseg, r.Flag, r.Nbuf, m.Step, m.Nseg, m.Flag, m.Nbuf)
	}
	if r.Pitch != m.Pitch {
		t.Fatalf("pitch %d, want %d", r.Pitch, m.Pitch)
	}
	for i, v := range r.PitchAcc {
		if math.Float32bits(v) != m.PitchAcc[i] {
			t.Fatalf("pitch acc[%d] %08x, want %08x", i, math.Float32bits(v), m.PitchAcc[i])
		}
	}
	f := r.Full
	for i, v := range f.Chroma {
		if math.Float32bits(v) != m.Full.Chroma[i] {
			t.Fatalf("chroma[%d] %08x, want %08x", i, math.Float32bits(v), m.Full.Chroma[i])
		}
	}
	if f.Nfr != m.Full.Nfr || f.Hop != m.Full.Hop || f.Key != m.Full.Key || f.Second != m.Full.Second ||
		f.Best0 != m.Full.Best0 || f.Second0 != m.Full.Second0 || f.Top != m.Full.Top || f.Top2 != m.Full.Top2 {
		t.Fatalf("full scan %+v, want %+v", *f, m.Full)
	}
	if !slices.Equal(f.Votes, m.Full.Votes) {
		t.Fatalf("votes %v, want %v", f.Votes, m.Full.Votes)
	}
	if !slices.Equal(r.Segments, m.Segments) {
		t.Fatalf("segments differ (%d, want %d)", len(r.Segments), len(m.Segments))
	}
	if r.Key != m.KeyCode || Name(r.Key) != m.Key || r.Key != key {
		t.Fatalf("key %d (%s), want %d (%s), app %d", r.Key, Name(r.Key), m.KeyCode, m.Key, key)
	}
}

func wiredDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("RB_WIRED")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, "Downloads", "The_WIRED_CD_Rip_Sample_Mash_Share-2769")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("Wired CD audio not found (set RB_WIRED): %v", err)
	}
	return dir
}

func TestWired(t *testing.T) {
	if testing.Short() {
		t.Skip("whole-track key analysis of the 16 Wired tracks")
	}
	t.Run("dump", func(t *testing.T) {
		for id, key := range map[string]int{
			"110014017": 19,
			"15495181":  3,
			"17765000":  19,
			"186220684": 12,
			"209453219": 12,
			"230060979": 19,
			"241389004": 17,
			"258455905": 12,
			"2905472":   2,
			"3151758":   0,
			"64852368":  12,
			"69443345":  23,
			"72790926":  23,
			"75837571":  20,
			"76160460":  22,
			"79570927":  20,
		} {
			t.Run(id, func(t *testing.T) {
				t.Parallel()
				m := loadMeta(t, id)
				p := i16s(stageFile(t, "wired", id, "pcm.s16"))
				kp, total := Feed(p, true, len(p)/2, m.SR)
				if total != m.Total || len(kp) != m.Nkey {
					t.Fatalf("total %d nkey %d, want %d %d", total, len(kp), m.Total, m.Nkey)
				}
				if i := firstDiff(kp, f32s(stageFile(t, "key/wired", id, "keypcm.f32"))); i >= 0 {
					t.Fatalf("key PCM differs at %d", i)
				}
				r, err := GetKey(kp, toBeats(m.Beats), m.Bpm100, m.SR, total)
				if err != nil {
					t.Fatal(err)
				}
				if i := firstDiff(r.Cut[:min(len(r.Cut), m.Nkey)], f32s(stageFile(t, "key/wired", id, "cut.f32"))); i >= 0 {
					t.Fatalf("CutBeats output differs at %d", i)
				}
				checkStages(t, m, r, key)
			})
		}
	})
	t.Run("file", func(t *testing.T) {
		dir := wiredDir(t)
		for id, tc := range map[string]struct {
			file string
			key  int
		}{
			"110014017": {file: "Gilberto_Gil_-_06_-_Oslodum.mp3", key: 19},
			"15495181":  {file: "Spoon_-_05_-_Revenge.mp3", key: 3},
			"17765000":  {file: "Cornelius_-_13_-_Wataridori_2.mp3", key: 19},
			"186220684": {file: "DJ_Dolores_-_15_-_Oslodum_2004.mp3", key: 12},
			"209453219": {file: "Thievery_Corporation_-_08_-_DC_3000.mp3", key: 12},
			"230060979": {file: "Chuck_D_-_11_-_No_Meaning_No_feat_Fine_Arts_Militia.mp3", key: 19},
			"241389004": {file: "The_Rapture_-_12_-_Sister_Saviour_Blackstrobe_Remix.mp3", key: 17},
			"258455905": {file: "DJ_Danger_Mouse_-_14_-_What_U_Sittin_On_feat_Jemini_Cee_Lo_And_Tha_Alkaholiks.mp3", key: 12},
			"2905472":   {file: "Paul_Westerberg_-_10_-_Looking_Up_in_Heaven.mp3", key: 2},
			"3151758":   {file: "Matmos_-_16_-_Action_at_a_Distance.mp3", key: 0},
			"64852368":  {file: "My_Morning_Jacket_-_04_-_One_Big_Holiday.mp3", key: 12},
			"69443345":  {file: "Zap_Mama_-_03_-_Wadidyusay.mp3", key: 23},
			"72790926":  {file: "Le_Tigre_-_09_-_Fake_French.mp3", key: 23},
			"75837571":  {file: "Dan_the_Automator_-_07_-_Relaxation_Spa_Treatment.mp3", key: 20},
			"76160460":  {file: "Beastie_Boys_-_01_-_Now_Get_Busy.mp3", key: 22},
			"79570927":  {file: "David_Byrne_-_02_-_My_Fair_Lady.mp3", key: 20},
		} {
			t.Run(id, func(t *testing.T) {
				t.Parallel()
				m := loadMeta(t, id)
				p, err := pcm.DecodeFile(filepath.Join(dir, tc.file))
				if err != nil {
					t.Fatal(err)
				}
				kp, _ := Feed(p.Data, p.Channels == 2, p.Length, p.SR)
				if i := firstDiff(kp, f32s(stageFile(t, "key/wired", id, "keypcm.f32"))); i >= 0 {
					t.Fatalf("key PCM from the file differs from the dump at %d", i)
				}
				r, err := Analyze(p, toBeats(m.Beats), m.Bpm100)
				if err != nil {
					t.Fatal(err)
				}
				checkStages(t, m, r, tc.key)
			})
		}
	})
}

func TestCollection(t *testing.T) {
	if testing.Short() {
		t.Skip("whole-track key analysis of a music collection")
	}
	t.Run("records", func(t *testing.T) {
		for _, tc := range []struct{ env, name string }{{env: "RB_KEY_COLLECTION", name: "v0-collection"}} {
			t.Run(tc.name, func(t *testing.T) { checkCollection(t, tc.env) })
		}
	})
}

func checkCollection(t *testing.T, env string) {
	path := os.Getenv(env)
	if path == "" {
		t.Skipf("set %s to DEADBEA7-v0's key collection records (stages/key/collection.json); ~12 min, -timeout 0", env)
	}
	{
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var recs []struct {
			Beats  [][3]int `json:"beats"`
			Bpm100 int      `json:"bpm100"`
			DB     string   `json:"db"`
			ID     string   `json:"id"`
			Lib    string   `json:"lib"`
			Path   string   `json:"path"`
			Ref    string   `json:"ref"`
		}
		if err := json.Unmarshal(b, &recs); err != nil {
			t.Fatal(err)
		}
		var mu sync.Mutex
		var wg sync.WaitGroup
		ran, missing, bad := 0, 0, 0
		next := make(chan int)
		for range runtime.GOMAXPROCS(0) {
			wg.Go(func() {
				for i := range next {
					r := recs[i]
					if _, err := os.Stat(r.Path); err != nil {
						mu.Lock()
						missing++
						mu.Unlock()
						continue
					}
					res, err := File(r.Path, toBeats(r.Beats), r.Bpm100)
					mu.Lock()
					ran++
					switch {
					case err != nil:
						bad++
						t.Errorf("%s %s: %v", r.ID, r.Path, err)
					case Name(res.Key) != r.Lib || Name(res.Key) != r.Ref:
						bad++
						t.Errorf("%s %s: %s, app %s (db %s)", r.ID, r.Path, Name(res.Key), r.Lib, r.DB)
					}
					mu.Unlock()
				}
			})
		}
		for i := range recs {
			next <- i
		}
		close(next)
		wg.Wait()
		t.Logf("%d records: %d analysed, %d match the app's key, %d audio missing", len(recs), ran, ran-bad, missing)
		if ran == 0 {
			t.Skip("no collection audio found")
		}
	}
}
