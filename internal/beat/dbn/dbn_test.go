package dbn

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/internal/assets"
	"github.com/DEADBA5E/DEADBEA7/internal/beat/stages"
)

var (
	tables     *assets.Tables
	tablesErr  error
	tablesOnce sync.Once
)

func loadTables(t testing.TB) *assets.Tables {
	t.Helper()
	tablesOnce.Do(func() {
		p, err := assets.Open()
		if err != nil {
			tablesErr = err
			return
		}
		tables, tablesErr = p.Tables()
	})
	if errors.Is(tablesErr, assets.ErrNoAssets) || errors.Is(tablesErr, fs.ErrNotExist) {
		t.Skipf("no rekordbox tracker tables: %v", tablesErr)
	}
	if tablesErr != nil {
		t.Fatal(tablesErr)
	}
	return tables
}

func newModel(t testing.TB) *Model {
	t.Helper()
	m, err := New(loadTables(t))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func encodeBeats(beats []Beat) []byte {
	b := make([]byte, 0, 8*len(beats))
	for _, x := range beats {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(x.Time))
		b = binary.LittleEndian.AppendUint32(b, uint32(x.Num))
	}
	return b
}

func TestHelpers(t *testing.T) {
	nan := float32(math.NaN())
	t.Run("argmax", func(t *testing.T) {
		for _, tc := range []struct {
			a    []float32
			name string
			want int
		}{
			{a: []float32{1, 3, 3, 2}, name: "first-maximum", want: 1},
			{a: []float32{1, 9, nan, 5}, name: "nan-wins", want: 2},
			{a: []float32{nan, 2}, name: "nan-first", want: 0},
			{a: []float32{0}, name: "single", want: 0},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := argmaxF32(tc.a); got != tc.want {
					t.Errorf("got %d, want %d", got, tc.want)
				}
			})
		}
	})
	t.Run("threshold", func(t *testing.T) {
		for _, tc := range []struct {
			a, want   []float32
			name      string
			wantFirst int
		}{
			{a: []float32{0, 0, 0.1, 0, 0, 0.2, 0, 0}, name: "inner", want: []float32{0.1, 0, 0, 0.2}, wantFirst: 1},
			{a: []float32{0.5, 0, 0, 0.01}, name: "row0-only", want: []float32{0, 0, 0, 0}},
			{a: []float32{0.01, 0.04, 0, 0}, name: "none", want: []float32{0, 0, 0, 0}},
			{a: []float32{0.06, 0, 0, 0.06, 0.01, 0}, name: "from-row0", want: []float32{0.06, 0, 0, 0.06}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got, first := thresholdActivations(tc.a, Threshold)
				if !slices.Equal(got, tc.want) || first != tc.wantFirst {
					t.Errorf("got %v from %d, want %v from %d", got, first, tc.want, tc.wantFirst)
				}
			})
		}
	})
	t.Run("nonzero", func(t *testing.T) {
		for _, tc := range []struct {
			a    []float32
			name string
			want bool
		}{
			{a: []float32{0, float32(math.Copysign(0, -1))}, name: "zeros", want: false},
			{a: []float32{0, nan}, name: "nan", want: true},
			{a: []float32{0, 1e-30}, name: "value", want: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := anyNonzero(tc.a); got != tc.want {
					t.Errorf("got %v, want %v", got, tc.want)
				}
			})
		}
	})
}

func TestTracker(t *testing.T) {
	t.Run("tables", func(t *testing.T) {
		m := newModel(t)
		for _, tc := range []struct {
			name string
			want string
		}{
			{name: "log-digest", want: "6401d5ffa819283bc093d24b3e9a52aa82cecfbe968c0c6df7675d445b14cabe"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				h := sha256.New()
				_ = binary.Write(h, binary.LittleEndian, m.logTP)
				_ = binary.Write(h, binary.LittleEndian, m.logInit)
				if d := hex.EncodeToString(h.Sum(nil)); d != tc.want {
					t.Errorf("log tables digest %s, want %s", d, tc.want)
				}
			})
		}
	})
	t.Run("synthetic", func(t *testing.T) {
		m := newModel(t)
		for _, tc := range []struct {
			from, to int
			name     string
		}{
			{from: 0, name: "short", to: 8},
		} {
			t.Run(tc.name, func(t *testing.T) { replayCases(t, m, tc.from, tc.to) })
		}
	})
	t.Run("synthetic-long", func(t *testing.T) {
		if testing.Short() {
			t.Skip("replays 21 cases of up to 687 frames")
		}
		m := newModel(t)
		for _, tc := range []struct {
			from, to int
			name     string
		}{
			{from: 8, name: "long", to: 29},
		} {
			t.Run(tc.name, func(t *testing.T) { replayCases(t, m, tc.from, tc.to) })
		}
	})
}

func replayCases(t *testing.T, m *Model, from, to int) {
	b, err := os.ReadFile("testdata/cases.bin")
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	k := 0
	for ; len(b) > 0 && k < to; k++ {
		n := int(le.Uint32(b))
		acts := make([]float32, 2*n)
		for i := range acts {
			acts[i] = math.Float32frombits(le.Uint32(b[4+4*i:]))
		}
		b = b[4+8*n:]
		nb := int(le.Uint32(b))
		want := b[4 : 4+8*nb]
		b = b[4+8*nb:]
		if k < from {
			continue
		}
		if got, _ := m.Track(acts); string(encodeBeats(got)) != string(want) {
			t.Errorf("case %d (%d frames): %d beats differ from the reference (%d beats)", k, n, len(got), nb)
		}
	}
	if k != to {
		t.Errorf("cases.bin has %d cases, want at least %d", k, to)
	}
}

type wiredRef struct {
	Acts  string `json:"acts"`
	Beats string `json:"beats"`
	Count int    `json:"count"`
}

func TestWired(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the tracker on the activations of the 16 Wired tracks")
	}
	b, err := os.ReadFile("testdata/wired.json")
	if err != nil {
		t.Fatal(err)
	}
	var refs map[string]wiredRef
	if err := json.Unmarshal(b, &refs); err != nil {
		t.Fatal(err)
	}
	t.Run("track", func(t *testing.T) {
		m := newModel(t)
		for _, tc := range []struct{ name string }{
			{"110014017"}, {"15495181"}, {"17765000"}, {"186220684"}, {"209453219"}, {"230060979"}, {"241389004"}, {"258455905"},
			{"2905472"}, {"3151758"}, {"64852368"}, {"69443345"}, {"72790926"}, {"75837571"}, {"76160460"}, {"79570927"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				ref := refs[tc.name]
				tr := stages.Load(t, "wired", tc.name)
				if got := stages.SHA256(tr.Bytes(t, "acts.f32")); got != ref.Acts {
					t.Fatalf("acts.f32 digest %s, want %s", got, ref.Acts)
				}
				t0 := time.Now()
				beats, _ := m.Track(tr.F32(t, "acts.f32"))
				t.Logf("%d beats in %v", len(beats), time.Since(t0))
				if got := stages.SHA256(encodeBeats(beats)); len(beats) != ref.Count || got != ref.Beats {
					t.Errorf("%d beats, digest %s; want %d, %s", len(beats), got, ref.Count, ref.Beats)
				}
			})
		}
	})
}
