package phrase

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

type recordedCase struct{ id, pssi string }

func TestRecorded(t *testing.T) {
	if testing.Short() {
		t.Skip("whole-track analysis of every recorded case")
	}
	t.Run("collection", func(t *testing.T) {
		for _, tc := range []recordedCase{
			{"10281363", "36134040a21a919465828937e41607967158bca7489ea572162534027b2d39b1"},
			{"138340718", "ab86ac781e87f3515e6fbd183a2f79c1f0eb1a4f48d20bb41f1e019efeacc51b"},
			{"138634884", "3e3685e2f8e13e7b7955341a3882f19fb6ed092de61728255ba3eaf966295486"},
			{"142106140", "72d10fce23a684b5aec0eeb88c74d3d3f28cfa043e83358bff853792286832a2"},
			{"15132585", "eba85d7ea29f9f514d2ad94db159e632038a37813aba233ab8466727618e95af"},
			{"154809610", "50b22dde88e752aa89b3dfce1f0a3b749d5c50f3ca192c66e1f90615535926a0"},
			{"155190920", "5b9c5e2fddf46895db84e8f7495e228a29dc98e758cfb294679fc3c7d7d97995"},
			{"163382653", "9a10ebf67dfd448c04c5719fb718a9e9815594f6c6f31842d57b7eadaa4b897f"},
			{"16964473", "e5a441cdf15beefd2fd52943f3213fc4f838686f623c57fcb052eba3f544a811"},
			{"178181294", "77f7f1fee89e7fb939c0dc87a5f4ffd835e9af89190b228d5d87172e141b5709"},
			{"180979083", "d15b04594966953dc6b5fc760b1f06737b9617c71a70db73bd109b28e411f938"},
			{"191891132", "dad66338293bd5ada3578a5f207f3f8d4b026ef37deaeea6d3be3d06dea49749"},
			{"193979223", "cf6359029f6c0393db75a108e7a48eb83db392181e3e7378b765b34a1e41c0d6"},
			{"194898613", "6189287dfbc174cdc4ddee0a88139a795a692a3fc531219289351a0d22b7ea67"},
			{"218781421", "f1cb6f8ccd9aeeaba1945df2bf9a28ce17bc9625e1bd4dd1674f01e79fe6d0a8"},
			{"220360310", "ab61ec722b62e2665ea3d0799a245ca99148cbb11d59b0f15889464b361ec1e2"},
			{"229279666", "3274477add853802427a30f08036d23172e48984b373e74adb2774205d20b369"},
			{"234354048", "483c31a5df30ebb3d5d993f9bcf723adc7d6808b0078a511cb93592558aab7b0"},
			{"264684843", "0610fd18afde0e3fb0f06f122775dd6814f764a623097ef742b4b6d8a11c5e24"},
			{"265116228", "cde6006604da8c222e716e7236623873d44cbf5c22475a3c7aded730a199b779"},
			{"29963559", "87035e15c7679d01665281592dad6af36ceb8ed36efd013d66bd750c0c38cdf2"},
			{"32095350", "d069853f14b35088c364f3e5cb1760aff0bfcad3d97b0ffafd1c151a013ad7e8"},
			{"37549757", "7829c72158f2d04dd38b719fabbf76142f92d5b0a9d861d5e8bf0998de9c4d88"},
			{"55454862", "7a8aed2d9af3dc403038b703b82260cc029e3a0dcb159b272e9336b4d07af2dc"},
			{"80798235", "ebd8bf8c2f8419199d117347bc5e3d8ba12b64b0af5a435c0a2ea2198c252fa3"},
			{"8750875", "7892467917e7fc224e8377b31d81a09a234421dec4286aeaffe15f40e8d2b8d7"},
			{"95124193", "f320fa1f1678cb54a25e8fd5699e3a90d84f6fe4ecabfd0d99dcfc55a7aeb951"},
			{"97014434", "d235622337215065678e87226dbd0e4ec4f2324320886bf2c0d047ed27ecd1b7"},
			{"98074698", "67ad33eeb13879667a30e7321e722c355e3a2d98a566d2d1c2a9783222921d11"},
			{"99910094", "60d0ae311f8503f61ec9b1ee3352665181f0a45625298cafb9aa1c0aff3de956"},
		} {
			t.Run(tc.id, func(t *testing.T) { tc.check(t, "collection") })
		}
	})
	t.Run("wired", func(t *testing.T) {
		for _, tc := range []recordedCase{
			{"110014017", "218a2abf3283a180b5c62c940429f98860c0bbfb30310506a92facb5d472b88d"},
			{"15495181", "6d6c5c77c5643e3528d8656f5c9da2beb82b303573ee56ec8a65a3acb66f0adf"},
			{"17765000", "9468b9ea49cf70187787b04e1a69db91b5e3ca9d51e81e8292b7c498fdce74da"},
			{"186220684", "b76dd2146b876d0a50a6a84ba4a6b1794a9f7b0b572117eb6e831738f131b6fd"},
			{"209453219", "4da31bb2243618fcbd7df800ecfda0ea8744600eef8310d03180c8c3589eeedd"},
			{"230060979", "3ed59a97df8770614b58801078f61dcf2fd66bcfff7eb6cd2d87c9d0c5f0e1ed"},
			{"241389004", "03e2d8d18f449544c894ba6d0915ea212fdad0cd23caa6490f72a2abaf90861c"},
			{"258455905", "40e7e6ab92e7e26cf2ceb726e8047d2eae04ec1426e90ea2607e29ae281ded9f"},
			{"2905472", "db7846e70aa9b95ceb89436a5a18180becedd308937211510f3d3316533b8dc7"},
			{"3151758", "bd101cc0e391bf44d0bc3b568daf9dea5038047d1646a04d9ee6462d1a1ec915"},
			{"64852368", "4cda6ffcbef2ac2a0b4d00433972b6065f964741cba27626ceeff5373192246a"},
			{"69443345", "e13fcf59ebf91ed6af4f9ccaf7b74b133c7d84f0425022af176c9c452529c50d"},
			{"72790926", "be5f17bbfa48c0d4d434987164011014b5cae1f7bd35de57da5c6776a612007d"},
			{"75837571", "a6bd7ac1ad286e70fac967eced20ddd45d4cf6a8148eb87ef549b7864ce0a30a"},
			{"76160460", "e8ffc74fbfa24660268dce080c1bfaba2f50a9350426127f985e23558c436674"},
			{"79570927", "a3c0805f0a541497a65b2c9757a9d98280f898f6b7d8218484c8e9397108d26b"},
		} {
			t.Run(tc.id, func(t *testing.T) { tc.check(t, "wired") })
		}
	})
}

type recording struct {
	Arrays []struct {
		Name   string `json:"name"`
		Nbytes int    `json:"nbytes"`
		Offset int    `json:"offset"`
		Shape  []int  `json:"shape"`
	} `json:"arrays"`
	BPM100  int                        `json:"bpm100"`
	BeatPos int                        `json:"beatpos"`
	Beats   [][3]int                   `json:"beats"`
	FirstMs int                        `json:"firstms"`
	Key     int                        `json:"key"`
	SR      int                        `json:"sr"`
	Scalars map[string]json.RawMessage `json:"scalars"`
	Total   int                        `json:"total"`
}

func recordingDir(t *testing.T, set, id string) string {
	root := filepath.Join(os.Getenv("RB_STAGES"), "phrase")
	if os.Getenv("RB_STAGES") == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			t.Skip(err)
		}
		root = filepath.Join(home, ".t3/projects/deadbea7/.cache/stages/phrase")
	}
	dir := filepath.Join(root, set, id)
	if _, err := os.Stat(filepath.Join(dir, "meta.json")); err != nil {
		t.Skipf("no recorded phrase stages in %s (set RB_STAGES to the directory holding phrase/)", dir)
	}
	return dir
}

func readFile(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (tc recordedCase) check(t *testing.T, set string) {
	t.Parallel()
	dir := recordingDir(t, set, tc.id)
	var rec recording
	if err := json.Unmarshal(readFile(t, dir, "meta.json"), &rec); err != nil {
		t.Fatal(err)
	}
	pssi := readFile(t, dir, "pssi.bin")
	if sum := sha256.Sum256(pssi); hex.EncodeToString(sum[:]) != tc.pssi {
		t.Fatalf("pssi.bin is not the recorded rekordbox PSSI")
	}
	want := rec.features(t, readFile(t, dir, "din.bin"))
	r, err := judge(want)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(r.PSSI(), pssi) {
		t.Errorf("Sub_Main_D on the recorded inputs: PSSI differs")
	}
	beats := make([]Beat, len(rec.Beats))
	for i, b := range rec.Beats {
		beats[i] = Beat{Ms: b[2], Num: b[0], Tempo100: b[1]}
	}
	firstMs, beatPos, err := gridInputs(beats, rec.BPM100)
	if err != nil || firstMs != rec.FirstMs || beatPos != rec.BeatPos {
		t.Fatalf("grid inputs (%d, %d, %v), recorded (%d, %d)", firstMs, beatPos, err, rec.FirstMs, rec.BeatPos)
	}
	pcm := readFile(t, dir, "fed.s16")
	L, R := make([]float32, len(pcm)/4), make([]float32, len(pcm)/4)
	for i := range L {
		L[i] = float32(int16(binary.LittleEndian.Uint16(pcm[4*i:])))
		R[i] = float32(int16(binary.LittleEndian.Uint16(pcm[4*i+2:])))
	}
	got, err := extract(L, R, rec.SR, rec.Total, rec.BPM100, firstMs, beatPos, rec.Key)
	if err != nil || got == nil {
		t.Fatalf("extract: %v (nil: %v)", err, got == nil)
	}
	if diff := diffFeatures(got, want); len(diff) > 0 {
		t.Fatalf("stage A-C outputs differ: %v", diff)
	}
	r, err = Analyze(L, R, rec.SR, beats, rec.BPM100, rec.Key)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(r.PSSI(), pssi) {
		t.Errorf("end to end: PSSI differs")
	}
}

func (rec *recording) features(t *testing.T, blob []byte) *features {
	t.Helper()
	d := &features{}
	byName := map[string]field{}
	for _, f := range fieldsOf(d) {
		byName[f.name] = f
	}
	le := binary.LittleEndian
	for _, a := range rec.Arrays {
		f, ok := byName[a.Name]
		if !ok {
			continue
		}
		b := blob[a.Offset : a.Offset+a.Nbytes]
		floats := func() []float64 {
			v := make([]float64, len(b)/8)
			for i := range v {
				v[i] = math.Float64frombits(le.Uint64(b[8*i:]))
			}
			return v
		}
		switch {
		case f.f64 != nil:
			*f.f64 = floats()
		case f.m != nil:
			cols := 1
			if len(a.Shape) > 1 {
				cols = a.Shape[1]
			}
			*f.m = matrix{Cols: cols, Data: floats(), Rows: a.Shape[0]}
		case f.ints != nil:
			v := make([]int, len(b)/4)
			for i := range v {
				v[i] = int(int32(le.Uint32(b[4*i:])))
			}
			*f.ints = v
		case f.u8 != nil:
			*f.u8 = append([]uint8(nil), b...)
		}
	}
	for _, f := range byName {
		raw, ok := rec.Scalars[f.name]
		switch {
		case f.i != nil && ok:
			if err := json.Unmarshal(raw, f.i); err != nil {
				t.Fatalf("%s: %v", f.name, err)
			}
		case f.f != nil && ok:
			var v struct {
				F64 uint64 `json:"f64"`
			}
			if err := json.Unmarshal(raw, &v); err != nil {
				t.Fatalf("%s: %v", f.name, err)
			}
			*f.f = math.Float64frombits(v.F64)
		case (f.i != nil || f.f != nil) && !ok:
			t.Fatalf("recorded inputs lack %s", f.name)
		}
	}
	return d
}
