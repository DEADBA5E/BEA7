package loudness_test

import (
	"bufio"
	"context"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/m4a"
	"github.com/DEADBA5E/DEADBEA7/engines/go/loudness"
	"github.com/DEADBA5E/DEADBEA7/engines/go/pipeline"
	"github.com/DEADBA5E/DEADBEA7/engines/rekordbox"
	"github.com/DEADBA5E/DEADBEA7/internal/fixture"
	"github.com/DEADBA5E/DEADBEA7/internal/golden"
)

const (
	envLibraryFullh = "RB_LIBRARY_FULLH"
	envLibraryMixer = "RB_LIBRARY_MIXER"
	envLibraryTSV   = "RB_LIBRARY_TSV"
)

type want struct {
	autoGainDB uint64
	gain       uint32
	lufs       uint64
	peak       uint32
	samplePeak uint64
}

func bitsOf(r *loudness.Result) want {
	return want{
		autoGainDB: math.Float64bits(r.AutoGainDB),
		gain:       math.Float32bits(r.Gain),
		lufs:       math.Float64bits(r.LUFS),
		peak:       math.Float32bits(r.Peak),
		samplePeak: math.Float64bits(r.SamplePeak),
	}
}

func (w want) check(t *testing.T, r *loudness.Result) {
	t.Helper()
	if got := bitsOf(r); got != w {
		t.Errorf("got %+v (LUFS %g, gain %g, peak %g), want %+v", got, r.LUFS, r.Gain, r.Peak, w)
	}
}

func TestAnalyze(t *testing.T) {
	t.Run("synthetic", func(t *testing.T) {
		if testing.Short() {
			t.Skip("generates and measures 168 s of audio")
		}
		for name, w := range map[string]want{
			"loud-48000":   {autoGainDB: 0xc01f53261637f1b8, gain: 0x3ecfd4b1, lufs: 0xc00159b3d3901c91, peak: 0x3f800000, samplePeak: 0x3ff0000000000000},
			"mono-48000":   {autoGainDB: 0x4009322b173f9aec, gain: 0x3fb7f193, lufs: 0xc02a4c8ac5cfe6bb, peak: 0x3f1efe00, samplePeak: 0x3fe3dfc000000000},
			"quiet-44100":  {autoGainDB: 0x40474f4947d14da2, gain: 0x4356465c, lufs: 0xc04c4f4947d14da2, peak: 0x3b800000, samplePeak: 0x3f70000000000000},
			"stereo-44100": {autoGainDB: 0x40005aa4a98508cc, gain: 0x3fa1f735, lufs: 0xc02816a92a614233, peak: 0x3f800000, samplePeak: 0x3ff0000000000000},
		} {
			t.Run(name, func(t *testing.T) {
				s := synthNamed(t, name)
				L, R := s.pcm()
				if s.channels == 1 {
					R = nil
				}
				r, err := loudness.Analyze(L, R, s.sr)
				if err != nil {
					t.Fatal(err)
				}
				w.check(t, r)
			})
		}
	})
	t.Run("edge", func(t *testing.T) {
		noise := synth{channels: 2, seconds: 1, shape: func(i, sr, ch int, noise int32) int32 { return noise }, sr: 44100}
		nL, nR := noise.pcm()
		for _, tc := range []struct {
			L, R  []float32
			check func(*loudness.Result, error) bool
			name  string
			sr    int
		}{
			{check: func(r *loudness.Result, err error) bool { return errors.Is(err, loudness.ErrEmpty) }, name: "empty", sr: 44100},
			{L: nL, R: nR, check: func(r *loudness.Result, err error) bool { return errors.Is(err, loudness.ErrSampleRate) }, name: "rate", sr: 96000},
			{L: nL, R: nR[1:], check: func(r *loudness.Result, err error) bool { return err != nil }, name: "lengths", sr: 44100},
			{L: make([]float32, 44100), check: func(r *loudness.Result, err error) bool {
				return err == nil && math.IsInf(r.LUFS, -1) && math.IsInf(float64(r.Gain), 1) && r.Peak == 0 && r.SamplePeak == 0
			}, name: "silence", sr: 44100},
			{L: nL[:17000], R: nR[:17000], check: func(r *loudness.Result, err error) bool {
				return err == nil && math.IsInf(r.LUFS, -1) && r.SamplePeak == 32766.0/32768
			}, name: "under-400ms", sr: 44100},
			{L: nL, R: nR, check: func(r *loudness.Result, err error) bool {
				return err == nil && math.Float64bits(r.LUFS) == 0x3ff5cc064ce6badf && r.SamplePeak == 32767.0/32768 && r.AutoGainDB == -10-r.LUFS
			}, name: "noise", sr: 44100},
		} {
			t.Run(tc.name, func(t *testing.T) {
				r, err := loudness.Analyze(tc.L, tc.R, tc.sr)
				if !tc.check(r, err) {
					t.Errorf("Analyze = %+v, %v", r, err)
				}
			})
		}
	})
	t.Run("mono", func(t *testing.T) {
		s := synths[1]
		s.seconds = 3
		L, R := s.pcm()
		a, errA := loudness.Analyze(L, nil, s.sr)
		b, errB := loudness.Analyze(L, R, s.sr)
		if errA != nil || errB != nil || *a != *b {
			t.Errorf("nil R: %+v, %v; duplicated: %+v, %v", a, errA, b, errB)
		}
	})
}

func TestStride(t *testing.T) {
	t.Run("cases", func(t *testing.T) {
		for _, tc := range []struct {
			name      string
			sr, total int
			want      int
		}{
			{name: "short", sr: 44100, total: 29 * 44100, want: 1},
			{name: "30s", sr: 44100, total: 30 * 44100, want: 2},
			{name: "5min", sr: 44100, total: 300*44100 + 7, want: 11},
			{name: "48k", sr: 48000, total: 299 * 48000, want: 10},
			{name: "cap", sr: 44100, total: 3600 * 44100, want: 16},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := loudness.Stride(tc.total, tc.sr); got != tc.want {
					t.Errorf("Stride(%d, %d) = %d, want %d", tc.total, tc.sr, got, tc.want)
				}
			})
		}
	})
}

func decodeAnalyze(path string) (*loudness.Result, error) {
	d, err := pipeline.Decode(path, m4a.DefaultBackend())
	if err != nil {
		return nil, err
	}
	L, R := d.Fed()
	return loudness.Analyze(L, R, d.Legacy.SR)
}

func analyzeFile(t *testing.T, path string) *loudness.Result {
	t.Helper()
	r, err := decodeAnalyze(path)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestWired(t *testing.T) {
	t.Run("fullh", func(t *testing.T) {
		if testing.Short() {
			t.Skip("decodes the 16 Wired CD tracks")
		}
		dir := fixture.Wired(t)
		// ! fullh's loudness for the Wired CD tracks (rekordbox 7.2.20).
		for file, w := range map[string]want{
			"Beastie_Boys_-_01_-_Now_Get_Busy.mp3":                                              {autoGainDB: 0xbfd3a61cca353fc0, gain: 0x3f771c02, lufs: 0xc02362cf19ae5602, peak: 0x3f800000, samplePeak: 0x3ff0000000000000},
			"Chuck_D_-_11_-_No_Meaning_No_feat_Fine_Arts_Militia.mp3":                           {autoGainDB: 0x3fcbe6482352a580, gain: 0x3f8340b1, lufs: 0xc0246f99208d4a96, peak: 0x3f800000, samplePeak: 0x3ff0000000000000},
			"Cornelius_-_13_-_Wataridori_2.mp3":                                                 {autoGainDB: 0xbfe5ad893eaa37c0, gain: 0x3f6ccaee, lufs: 0xc022a5276c155c84, peak: 0x3f800000, samplePeak: 0x3ff0000000000000},
			"DJ_Danger_Mouse_-_14_-_What_U_Sittin_On_feat_Jemini_Cee_Lo_And_Tha_Alkaholiks.mp3": {autoGainDB: 0xbff4feb1cbb2b970, gain: 0x3f5c1b02, lufs: 0xc0216029c689a8d2, peak: 0x3f800000, samplePeak: 0x3ff0000000000000},
			"DJ_Dolores_-_15_-_Oslodum_2004.mp3":                                                {autoGainDB: 0x40186c49a148aac0, gain: 0x400142d0, lufs: 0xc0301b1268522ab0, peak: 0x3f660000, samplePeak: 0x3fecc00000000000},
			"Dan_the_Automator_-_07_-_Relaxation_Spa_Treatment.mp3":                             {autoGainDB: 0x4014fecc9d01f41e, gain: 0x3fea3c19, lufs: 0xc02e7f664e80fa0f, peak: 0x3f71ae00, samplePeak: 0x3fee35c000000000},
			"David_Byrne_-_02_-_My_Fair_Lady.mp3":                                               {autoGainDB: 0xc004d2325926b832, gain: 0x3f3db7c5, lufs: 0xc01d96e6d36ca3e7, peak: 0x3f79f800, samplePeak: 0x3fef3f0000000000},
			"Gilberto_Gil_-_06_-_Oslodum.mp3":                                                   {autoGainDB: 0x400d1b7dfe3c519c, gain: 0x3fc29843, lufs: 0xc02b46df7f8f1467, peak: 0x3f68dc00, samplePeak: 0x3fed1b8000000000},
			"Le_Tigre_-_09_-_Fake_French.mp3":                                                   {autoGainDB: 0xbf18e115cd7a0000, gain: 0x3f7fff49, lufs: 0xc023fff38f751943, peak: 0x3f800000, samplePeak: 0x3ff0000000000000},
			"Matmos_-_16_-_Action_at_a_Distance.mp3":                                            {autoGainDB: 0x4003c7565cb00e74, gain: 0x3faa25dd, lufs: 0xc028f1d5972c039d, peak: 0x3f7ffe00, samplePeak: 0x3fefffc000000000},
			"My_Morning_Jacket_-_04_-_One_Big_Holiday.mp3":                                      {autoGainDB: 0xbfee609c105cf7c0, gain: 0x3f657f00, lufs: 0xc02219f63efa3084, peak: 0x3f780600, samplePeak: 0x3fef00c000000000},
			"Paul_Westerberg_-_10_-_Looking_Up_in_Heaven.mp3":                                   {autoGainDB: 0xbfd882a6f2da4f20, gain: 0x3f74f531, lufs: 0xc0233beac8692d87, peak: 0x3f800000, samplePeak: 0x3ff0000000000000},
			"Spoon_-_05_-_Revenge.mp3":                                                          {autoGainDB: 0x3ffae0380d21b5c8, gain: 0x3f9b4f24, lufs: 0xc0275c0701a436b9, peak: 0x3f800000, samplePeak: 0x3ff0000000000000},
			"The_Rapture_-_12_-_Sister_Saviour_Blackstrobe_Remix.mp3":                           {autoGainDB: 0x400d91b90dc7c738, gain: 0x3fc3e476, lufs: 0xc02b646e4371f1ce, peak: 0x3f72a600, samplePeak: 0x3fee54c000000000},
			"Thievery_Corporation_-_08_-_DC_3000.mp3":                                           {autoGainDB: 0x3ff189b642260768, gain: 0x3f91376e, lufs: 0xc0263136c844c0ed, peak: 0x3f800000, samplePeak: 0x3ff0000000000000},
			"Zap_Mama_-_03_-_Wadidyusay.mp3":                                                    {autoGainDB: 0x3fd167ffe3b20b00, gain: 0x3f841244, lufs: 0xc0248b3fff1d9058, peak: 0x3f800000, samplePeak: 0x3ff0000000000000},
		} {
			t.Run(file, func(t *testing.T) {
				t.Parallel()
				w.check(t, analyzeFile(t, filepath.Join(dir, file)))
			})
		}
	})
	t.Run("golden", func(t *testing.T) {
		if n := len(golden.Wired()); n != 16 {
			t.Errorf("%d Wired tracks, want the 16 above", n)
		}
	})
}

type libTrack struct {
	audio, id string
	gain      uint32
	peak      uint32
}

func libraryTracks(t *testing.T) []libTrack {
	t.Helper()
	tsv, mixer := os.Getenv(envLibraryTSV), os.Getenv(envLibraryMixer)
	if tsv == "" || mixer == "" {
		t.Skipf("set %s (id, ANLZ path, audio path) and %s (id, gain bits, gain, peak bits, peak from master.db djmdMixerParam)", envLibraryTSV, envLibraryMixer)
	}
	db := map[string][2]uint32{}
	readLines(t, mixer, func(f []string) {
		g, errG := strconv.ParseUint(f[1], 16, 32)
		p, errP := strconv.ParseUint(f[3], 16, 32)
		if len(f) < 5 || errG != nil || errP != nil {
			t.Fatalf("%s: bad line %q", mixer, f)
		}
		db[f[0]] = [2]uint32{uint32(g), uint32(p)}
	})
	var out []libTrack
	readLines(t, tsv, func(f []string) {
		if m, ok := db[f[0]]; ok {
			out = append(out, libTrack{audio: f[len(f)-1], gain: m[0], id: f[0], peak: m[1]})
		}
	})
	return out
}

func readLines(t *testing.T, path string, f func([]string)) {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	sc := bufio.NewScanner(file)
	sep := " "
	if strings.HasSuffix(path, ".tsv") {
		sep = "\t"
	}
	for sc.Scan() {
		if fs := strings.Split(sc.Text(), sep); len(fs) >= 2 {
			f(fs)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
}

func fullh(path string) (*loudness.Result, error) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return nil, errors.New("master.db differs and the rekordbox backend to adjudicate runs only on macOS arm64")
	}
	r, err := rekordbox.Analyze(context.Background(), path, rekordbox.Options{NoCue: true, NoKey: true, NoPhrase: true})
	if err != nil {
		return nil, err
	}
	if r.Loudness == nil {
		return nil, errors.New("rekordbox reported no loudness")
	}
	return r.Loudness, nil
}

// ! Gain and peak must equal master.db; where they do not (the library entry predates the file's
// ! current contents) the track is measured by fullh, which Go must then equal. With
// ! RB_LIBRARY_FULLH=1 every track is also compared with fullh in full (about 5 s per track).
func TestLibrary(t *testing.T) {
	t.Run("master-db", func(t *testing.T) {
		if testing.Short() {
			t.Skip("decodes every library track")
		}
		all := os.Getenv(envLibraryFullh) == "1"
		tracks := libraryTracks(t)
		var wg sync.WaitGroup
		sem := make(chan struct{}, runtime.NumCPU())
		for _, tr := range tracks {
			wg.Go(func() {
				sem <- struct{}{}
				defer func() { <-sem }()
				if err := checkLibrary(tr, all); err != nil {
					t.Errorf("%s (%s): %v", tr.id, tr.audio, err)
				}
			})
		}
		wg.Wait()
		t.Logf("%d library tracks", len(tracks))
	})
}

func checkLibrary(tr libTrack, all bool) error {
	r, err := decodeAnalyze(tr.audio)
	if err != nil {
		return err
	}
	match := math.Float32bits(r.Gain) == tr.gain && math.Float32bits(r.Peak) == tr.peak
	if match && !all {
		return nil
	}
	ref, err := fullh(tr.audio)
	if err != nil {
		return err
	}
	if got, w := bitsOf(r), bitsOf(ref); got != w {
		return errors.Newf("got %+v, fullh %+v (master.db gain/peak match: %v)", got, w, match)
	}
	return nil
}
