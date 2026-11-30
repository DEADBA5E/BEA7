package resample

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type filterCase struct {
	in, out int
	name    string
	sha     string
}

func checkFilter(t *testing.T, tc filterCase) {
	f, err := NewFilter(tc.in, tc.out)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	binary.Write(h, binary.LittleEndian, f.Phase)
	binary.Write(h, binary.LittleEndian, f.Coef)
	if got := hex.EncodeToString(h.Sum(nil)); got != tc.sha {
		t.Errorf("tables sha256 %s, want %s", got, tc.sha)
	}
}

func TestFilter(t *testing.T) {
	t.Run("tables", func(t *testing.T) {
		for _, tc := range []filterCase{
			{in: 8000, name: "8000-16000", out: 16000, sha: "598f6bf0e233541b2dd5157393422b908152288917f62991b48bb4471aeafbfa"},
			{in: 22050, name: "22050-44100", out: 44100, sha: "445387882c6fd1b37d63c87d29ccc8432d699a2be3d5bf23d478f0e19603faca"},
		} {
			t.Run(tc.name, func(t *testing.T) { checkFilter(t, tc) })
		}
	})
	t.Run("more-tables", func(t *testing.T) {
		if testing.Short() {
			t.Skip("designs 9 filters with up to 27840 taps")
		}
		for _, tc := range []filterCase{
			{in: 24000, name: "24000-48000", out: 48000, sha: "bf0fcab3659a056996f0cdb67ef2b13673416c903637ddd59fdd62cc6c928833"},
			{in: 32000, name: "32000-48000", out: 48000, sha: "d80258ae07cc9f6c6f71b5748e93ea83475daf4ab740bc65b5466b06649a1cf7"},
			{in: 44100, name: "44100-48000", out: 48000, sha: "78968042e5f1f54e0c4174264288e1862c7270ee6684303675c81cf51ec3f2cf"},
			{in: 48000, name: "48000-44100", out: 44100, sha: "7c5cad5ab64d65673cbf27b878d13a03c179c8b16dd8b056dd0bebbc7955db7d"},
			{in: 64000, name: "64000-48000", out: 48000, sha: "4c22d2034c1e9cec09ac1f726d3b0753f79067d04d266f64f9bf294406466fd5"},
			{in: 88200, name: "88200-44100", out: 44100, sha: "c9f7026ddd314dcdf00068f43fcdc3924dcaeb7778a2d53f2f55e9bb6e2d23d8"},
			{in: 96000, name: "96000-48000", out: 48000, sha: "d3b9dc9f590ce99ceb559bd8ff7300ae4f4d1e08a7350ff3bfbafde71619283b"},
			{in: 176400, name: "176400-44100", out: 44100, sha: "f36e5e079b78925f408e707ca3e48841ae185d0080a9b7e0509b0f4169f62a82"},
			{in: 192000, name: "192000-48000", out: 48000, sha: "ad58d7c71e32032ca1b3caf68a4b2661c0c52c3642c7ca10573fb05a47e895f1"},
		} {
			t.Run(tc.name, func(t *testing.T) { checkFilter(t, tc) })
		}
	})
	t.Run("app", func(t *testing.T) {
		if testing.Short() {
			t.Skip("designs every filter the app dumped")
		}
		dir := os.Getenv("RB_SRC_TABLES")
		if dir == "" {
			t.Skip("RB_SRC_TABLES (app coefficient dumps tab_<in>_<out>.bin) not set")
		}
		files, _ := filepath.Glob(filepath.Join(dir, "tab_*_*.bin"))
		if len(files) == 0 {
			t.Skip("no tab_<in>_<out>.bin in RB_SRC_TABLES")
		}
		for _, tc := range []struct{ name string }{{"dumps"}} {
			t.Run(tc.name, func(t *testing.T) {
				for _, p := range files {
					compareDump(t, p)
				}
			})
		}
	})
}

func compareDump(t *testing.T, path string) {
	rates := strings.Split(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "tab_"), ".bin"), "_")
	in, err1 := strconv.Atoi(rates[0])
	out, err2 := strconv.Atoi(rates[len(rates)-1])
	if err1 != nil || err2 != nil {
		t.Fatalf("%s: bad name", path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewFilter(in, out)
	if err != nil {
		t.Fatal(err)
	}
	bad := 0
	for i, ph := range f.Phase {
		if int32(binary.LittleEndian.Uint32(b[4*i:])) != ph {
			bad++
		}
	}
	o := 4 * f.Up
	for i, c := range f.Coef {
		l := math.Float32frombits(binary.LittleEndian.Uint32(b[o+8*i:]))
		r := math.Float32frombits(binary.LittleEndian.Uint32(b[o+8*i+4:]))
		if l != c || r != c {
			bad++
		}
	}
	if bad != 0 {
		t.Errorf("%d -> %d: %d of %d entries differ from the app", in, out, bad, len(f.Phase)+len(f.Coef))
	}
}

func noise(n int, seed uint64) ([]float32, []float32) {
	l, r := make([]float32, n), make([]float32, n)
	x := seed
	f := func() float32 {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		return float32(int32(x>>32)) / (1 << 31)
	}
	for i := range n {
		l[i], r[i] = f(), f()
	}
	return l, r
}

type trackCase struct {
	in, out    int
	n, outputs int
	name       string
	sha        string
}

func checkTrack(t *testing.T, tc trackCase) {
	l, r := noise(tc.n, uint64(tc.in))
	ol, or, err := Track(l, r, tc.in, tc.out)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 0, 8*len(ol))
	for i := range ol {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(ol[i]))
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(or[i]))
	}
	sum := sha256.Sum256(b)
	if got := hex.EncodeToString(sum[:]); got != tc.sha || len(ol) != tc.outputs {
		t.Errorf("sha256 %s (%d outputs), want %s (%d)", got, len(ol), tc.sha, tc.outputs)
	}
}

func TestTrack(t *testing.T) {
	t.Run("upsampling", func(t *testing.T) {
		for _, tc := range []trackCase{
			{in: 8000, n: 3000, name: "8000-16000", out: 16000, outputs: 6000, sha: "3fa4a66f94d212f19691b58b7d13b3f0b59f488218c17713a9f9749d2cd5a055"},
			{in: 22050, n: 5000, name: "22050-44100", out: 44100, outputs: 10000, sha: "7817018082a2347441d4f6d5de808895b8bd3dd605a0b3dea2bd261ef0a09604"},
		} {
			t.Run(tc.name, func(t *testing.T) { checkTrack(t, tc) })
		}
	})
	t.Run("downsampling", func(t *testing.T) {
		if testing.Short() {
			t.Skip("designs three large filters")
		}
		for _, tc := range []trackCase{
			{in: 96000, n: 7000, name: "96000-48000", out: 48000, outputs: 3500, sha: "b554c0142a25b976bab7638d4d90f59f59ee7e97f7c00edb4f6c94b2e67febed"},
			{in: 64000, n: 5000, name: "64000-48000", out: 48000, outputs: 3750, sha: "e91cf2f72b5c09408223f9b0ab502be5a2886d21e8d633706b14abaa2549c448"},
			{in: 192000, n: 9000, name: "192000-48000", out: 48000, outputs: 2250, sha: "61dae2b34bfa772c344720e828edbfc375950e8c33d3057535f49b2f9efafc3f"},
		} {
			t.Run(tc.name, func(t *testing.T) { checkTrack(t, tc) })
		}
	})
}

func TestDecodeRate(t *testing.T) {
	t.Run("rates", func(t *testing.T) {
		for _, tc := range []struct {
			in, want int
			name     string
		}{
			{in: 44100, name: "44100", want: 44100}, {in: 48000, name: "48000", want: 48000}, {in: 22050, name: "22050", want: 44100}, {in: 32000, name: "32000", want: 48000},
			{in: 96000, name: "96000", want: 48000}, {in: 88200, name: "88200", want: 44100}, {in: 11025, name: "11025", want: 44100}, {in: 8000, name: "8000", want: 48000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := DecodeRate(tc.in); got != tc.want {
					t.Errorf("got %d, want %d", got, tc.want)
				}
			})
		}
	})
}
