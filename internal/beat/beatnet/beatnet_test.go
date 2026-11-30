package beatnet

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/internal/assets"
	"github.com/DEADBA5E/DEADBEA7/internal/beat/frontend"
	"github.com/DEADBA5E/DEADBEA7/internal/fixture"
)

var models sync.Map

func loadModel(t testing.TB, name string) *Model {
	t.Helper()
	if m, ok := models.Load(name); ok {
		return m.(*Model)
	}
	p, err := assets.Open()
	if err != nil {
		t.Skipf("no rekordbox assets: %v", err)
	}
	m, err := Load(p.FS, name)
	if errors.Is(err, fs.ErrNotExist) {
		t.Skipf("no %s SavedModel in %s: %v", name, p.Source, err)
	}
	if err != nil {
		t.Fatal(err)
	}
	models.Store(name, m)
	return m
}

func checkRun(t *testing.T, base *Model, threads int, x []float32, want string) {
	t.Helper()
	m := *base
	m.Threads = threads
	got, err := m.Run(x)
	switch {
	case want == "" && !errors.Is(err, ErrTooShort):
		t.Errorf("got %v, want ErrTooShort", err)
	case want == "":
	case err != nil:
		t.Fatal(err)
	case shaF32(got) != want:
		t.Errorf("activations %s, want %s", shaF32(got), want)
	}
}

func TestKernels(t *testing.T) {
	t.Run("fft", func(t *testing.T) {
		for _, tc := range []struct {
			n     int
			name  string
			scale float32
			want  string
		}{
			{n: 1024, name: "1024", scale: 1, want: "d640c54e361662c01d4a0b60aae158eed91149e3181d2c0281be8f6914bd490d"},
			{n: 2048, name: "2048", scale: 1, want: "42e975e8df0e9e62c987ccc934383108857dd3de71478fdad0fb96f4b9d34468"},
			{n: 4096, name: "4096", scale: 1, want: "06db39befd3e7f11b55d7ea05a2b59b0c4eaf1877ab68c7ce3334f8d75d34395"},
			{n: 1024, name: "1024-tiny", scale: 1e-36, want: "d71e814abc9cf095bb839456e86ae083553a8561717d1bc8e80b6a133e8f5105"},
			{n: 4096, name: "4096-loud", scale: 1e4, want: "c9ca78e243b5855b62d16c212186fa2ed54dc767ec1299948fc9e9c56b9bb937"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := fftDigest(tc.n, tc.scale); got != tc.want {
					t.Errorf("digest %s, want %s", got, tc.want)
				}
			})
		}
	})
	t.Run("eigen", func(t *testing.T) {
		for _, tc := range []struct {
			f    func(float32) float32
			name string
			want string
		}{
			{f: frecpe, name: "frecpe", want: "16638de471a4209609adc31d91e40a05fa47778a76537dc624fdb6a849b18cf2"},
			{f: pexpf, name: "pexpf", want: "c6765a2b8df4dcaac17e2a8d35dacc6c1c5324504aaeadf196d919dd2fcdf6b9"},
			{f: plogf, name: "plogf", want: "86bde156a2daf216f8f8c25437435e53695da8fcaa1390c5d90e95e73da0fe23"},
			{f: precip, name: "precip", want: "76539f939e9722ad7f87a28be4307347254c279cdf9b09a6314f2cf2529e0649"},
			{f: psigmoidf, name: "psigmoidf", want: "5b307d6c11c3973748284f9485d6e9926b5eccce12afdcb006f04672b45baf31"},
			{f: ptanhf, name: "ptanhf", want: "61d48a0fa3d0d1ad0df40307cebedbdcb07d3730d0dabafaa093586360a9eb81"},
			{f: sexpf, name: "sexpf", want: "0eb7374530792d64a9a76a2755bdd40778007bcdf83148eb02f97310d4735f90"},
			{f: slogf, name: "slogf", want: "b72de280f4afc9aa901a5f00cd01c3fd355f0a5d4b3d2c0fe874585479b6eb67"},
			{f: ssigmoidf, name: "ssigmoidf", want: "fa7fdb960f62e17e0c7a26b2b92c84baaf41867905c96c8e827ce3aa1bc8ca74"},
			{f: stanhf, name: "stanhf", want: "8ce929edaf8907ac8ffda7cee7a46d85e5a9587c76b4baa7ce39927cd926ac42"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := strideDigest(tc.f); got != tc.want {
					t.Errorf("digest %s, want %s", got, tc.want)
				}
			})
		}
	})
	t.Run("ftz", func(t *testing.T) {
		for _, tc := range []struct {
			f    func(a, b float32) float32
			name string
			want string
		}{
			{f: addz, name: "addz", want: "e6727492c412a6875841da1cb1c38a00444040f1c0a98eea2996b6123306ee99"},
			{f: divz, name: "divz", want: "12acbe0972896d0770d2ed145fabc25289e99d475fa29046dbcb63b3de662280"},
			{f: func(a, b float32) float32 { return fmaz(a, b, -a) }, name: "fmaz", want: "b10c07adcb380c7511ec11749153febaa8904d6a97d96cdc60fa9a0c8f423d6c"},
			{f: frecps, name: "frecps", want: "d8676edc42bae47512eb3e46a95b0910bc8b5e70dd5efacab5256a9fde9fc69c"},
			{f: mulz, name: "mulz", want: "e78e081184a48a55b862675de3736b93dcc7d375625ae61362bafcf72b8712c8"},
			{f: subz, name: "subz", want: "218c2fcc2c361bbe58a2a56ecda54429d13b46962604fb3b76f978012e7d4564"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := ftzDigest(tc.f); got != tc.want {
					t.Errorf("digest %s, want %s", got, tc.want)
				}
			})
		}
	})
	t.Run("plan", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			threads int
			want    string
		}{
			{name: "t1", threads: 1, want: "593d8e6716c25921300481fd7b577a2328429dead722a109dd001d46543ae463"},
			{name: "t2", threads: 2, want: "75b8e264932f5e651fbeb56b0d9d6059171e6561afa4d3e843ae5e9b3dba91a5"},
			{name: "t4", threads: 4, want: "8603e024a6239437a27a0eb6f6235d43d29a3cc02c2e7be8d216072941c7d377"},
			{name: "t12", threads: 12, want: "11220a697ab50c3b6014d6b95c44243f88100b4e1e394437451cbcb5db4b89d9"},
			{name: "t32", threads: 32, want: "6d8714006f290be715c822a5db918bcc180f36a4c4dc25cde9f6e6295584aaf8"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := planDigest(tc.threads); got != tc.want {
					t.Errorf("digest %s, want %s", got, tc.want)
				}
			})
		}
	})
	t.Run("contract", func(t *testing.T) {
		for _, tc := range []struct {
			k, m, n, threads int
			name             string
			want             string
		}{
			{k: 50, m: 3, n: 6001, name: "3x6001x50-t12", threads: 12, want: "89071193d71d892a5bc0c7f84b5bfd1b237f49c283b38d668cf03e45dd4c22a5"},
			{k: 512, m: 52, n: 301, name: "52x301x512-t12", threads: 12, want: "a8d43f922e0039bdba6d5f28f9618f2973a0a6540039a24c225ee0ae02d7fcfa"},
			{k: 1024, m: 40, n: 101, name: "40x101x1024-t2", threads: 2, want: "80d8d7fa4cee72e452ea76f426c023ed7444490b63b2e1885cf4005e5918dc05"},
			{k: 2048, m: 65, n: 61, name: "65x61x2048-t32", threads: 32, want: "6831c93626200849d4ae03318a5569396f916f0b8fa203e0bbcbd1855be7cbb0"},
			{k: 2048, m: 21, n: 5, name: "21x5x2048-t1", threads: 1, want: "1118921acdc46c6bede188eaba8b5e85a2b086551c724453eae0bfb1af4fc274"},
			{k: 50, m: 3, n: 2, name: "3x2x50-t4", threads: 4, want: "802194305b1acb3975eca003dacc846827c926c82303bab2f7c5fb18361b2a02"},
			{k: 1024, m: 26, n: 1001, name: "26x1001x1024-t12", threads: 12, want: "af12acb23fbdc67f1b32652d629dadfcfe936b0f616adbb94170073d1f833f56"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := contractDigest(tc.m, tc.n, tc.k, tc.threads); got != tc.want {
					t.Errorf("digest %s, want %s", got, tc.want)
				}
			})
		}
	})
	t.Run("gemv", func(t *testing.T) {
		for _, tc := range []struct {
			k    int
			name string
			want string
		}{
			{k: 25, name: "25", want: "db4be0c84cf7d558ff2f1a1e73d5c4f38cbf02bdf5b1958beacb5bb49625417c"},
			{k: 50, name: "50", want: "ba55dc3a3f42eb46a079b40b06b47dc6207ccdfa1a2a03525429fc4da4caf7e6"},
			{k: 314, name: "314", want: "4e45c56f0890c34d6960554face40c2d637cdef71051baf4fd06e1f1e6fa86f4"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := gemvDigest(tc.k); got != tc.want {
					t.Errorf("digest %s, want %s", got, tc.want)
				}
			})
		}
	})
}

func TestScalarMath(t *testing.T) {
	t.Run("tf", func(t *testing.T) {
		for _, tc := range []struct {
			f    func(float32) float32
			name string
		}{
			{f: sexpf, name: "exp"},
			{f: slogf, name: "log"},
			{f: ssigmoidf, name: "sigmoid"},
			{f: stanhf, name: "tanh"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				b, err := os.ReadFile("testdata/tf_scalar_" + tc.name + ".bin")
				if err != nil {
					t.Fatal(err)
				}
				bad := 0
				for i := 0; i+8 <= len(b); i += 8 {
					x := math.Float32frombits(binary.LittleEndian.Uint32(b[i:]))
					y := math.Float32frombits(binary.LittleEndian.Uint32(b[i+4:]))
					got := tc.f(x)
					if math.Float32bits(got) != math.Float32bits(y) && (got == got || y == y) {
						if bad++; bad <= 5 {
							t.Errorf("%s(%#x) = %#x, TF %#x", tc.name, math.Float32bits(x), math.Float32bits(got), math.Float32bits(y))
						}
					}
				}
				if bad > 0 {
					t.Errorf("%d/%d samples differ from TF", bad, len(b)/8)
				}
			})
		}
	})
}

func TestPacketMath(t *testing.T) {
	if testing.Short() {
		t.Skip("sweeps all 2^32 inputs")
	}
	t.Run("exhaustive", func(t *testing.T) {
		if os.Getenv("RB_EXHAUSTIVE") == "" {
			t.Skip("set RB_EXHAUSTIVE=1 to sweep all 2^32 inputs")
		}
		for _, tc := range []struct {
			f    func(float32) float32
			name string
			want string
		}{
			{f: pexpf, name: "exp", want: "0bab77f443bdc39862a21c0e97c24a982758df33e5fee779dd24dfef540878d2"},
			{f: plogf, name: "log", want: "cffb85aa3b6bd7147add704913a547e86cd893e24ad77843d5ae243272ebccd8"},
			{f: psigmoidf, name: "sigmoid", want: "0dc3748191c1729133ef4b70360e6d57b0bccdc5bfc1655e738e4ae964c377ec"},
			{f: ptanhf, name: "tanh", want: "22b24a51227682df91d0ff28c087105148b6868886cea41657a00d2a87c4a8a8"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := exhaustiveDigest(tc.f); got != tc.want {
					t.Errorf("digest %s, TF %s", got, tc.want)
				}
			})
		}
	})
}

func exhaustiveDigest(f func(float32) float32) string {
	const chunk = 1 << 24
	sums := make([][32]byte, 1<<32/chunk)
	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.NumCPU())
	for c := range sums {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			b := make([]byte, 4*chunk)
			for i := range chunk {
				u := math.Float32bits(f(math.Float32frombits(uint32(c*chunk + i))))
				if r := math.Float32frombits(u); r != r {
					u = 0x7fc00000
				}
				binary.LittleEndian.PutUint32(b[4*i:], u)
			}
			sums[c] = sha256.Sum256(b)
		}()
	}
	wg.Wait()
	h := sha256.New()
	for _, s := range sums {
		h.Write(s[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func TestModel(t *testing.T) {
	t.Run("model7", func(t *testing.T) {
		m := loadModel(t, "model7")
		for _, tc := range []struct {
			n, threads int
			name       string
			want       string
		}{
			{n: 440, name: "440", threads: 12},
			{n: 442, name: "442", threads: 12, want: "f612bb61321f452d90980ef6326b6a0e3dea0b2761800301aec58878a5138769"},
			{n: 4410, name: "4410", threads: 12, want: "99bc35a00c1b5464f0a325a05345b7431c2d3b37c22ab60904a575a72dbbd678"},
			{n: 13230, name: "13230", threads: 12, want: "809e0bebfe1c3b56db03f4bf34a347fcbd7cf36fa96b32b469f0e1f85cbf8ada"},
			{n: 13230, name: "13230-t1", threads: 1, want: "1f0b893a7cb482fac684465a44660323225d7037c19319245e4048908681eed4"},
			{n: 13230, name: "13230-t2", threads: 2, want: "6ffacd5737a41375c93828aebb7443de571ff5759ffb4ee093478877b6414dca"},
		} {
			t.Run(tc.name, func(t *testing.T) { checkRun(t, m, tc.threads, synth(synthSignal{kind: "noise", n: tc.n}), tc.want) })
		}
	})
	t.Run("model8", func(t *testing.T) {
		m := loadModel(t, "model8")
		for _, tc := range []struct {
			n, threads int
			name       string
			want       string
		}{
			{n: 440, name: "440", threads: 12},
			{n: 442, name: "442", threads: 12, want: "c1c7e432e825f5217ef391692cf62f8faf0bbf85189c94e4af2d174cdae75a54"},
			{n: 4410, name: "4410", threads: 12, want: "bda424db0c61812db80f370edd8229ab2958563d6c0d7515e2bbfce67ce58a08"},
			{n: 13230, name: "13230", threads: 12, want: "9ae5fd44f2884a90303a2c066dbcbe3412aaba24013be0c1da4f8a25f984d60e"},
			{n: 13230, name: "13230-t1", threads: 1, want: "2e4e8b133fbb865aa0a6f5a1e472cea2014ef7a98f93155ebd546e3e318154e5"},
			{n: 13230, name: "13230-t2", threads: 2, want: "c0e46f9796ad4637abc00458ae3202e0c6ce903a93d021f159755cf82fbe39cc"},
		} {
			t.Run(tc.name, func(t *testing.T) { checkRun(t, m, tc.threads, synth(synthSignal{kind: "noise", n: tc.n}), tc.want) })
		}
	})
}

type wiredRef struct {
	Acts   string                       `json:"acts"`
	Chunks map[string]map[string]string `json:"chunks"`
	In     string                       `json:"in"`
	Model7 map[string]map[string]string `json:"model7"`
	Model8 map[string]string            `json:"model8"`
}

func wiredRefs(t *testing.T) map[string]wiredRef {
	t.Helper()
	b, err := os.ReadFile("testdata/wired.json")
	if err != nil {
		t.Fatal(err)
	}
	var refs map[string]wiredRef
	if err := json.Unmarshal(b, &refs); err != nil {
		t.Fatal(err)
	}
	return refs
}

func wiredInput(t *testing.T, id string, ref wiredRef) []float32 {
	t.Helper()
	tr := fixture.Stage(t, "wired", id)
	if got := fixture.SHA256(tr.Bytes(t, "model_in.f32")); got != ref.In {
		t.Fatalf("model_in.f32 digest %s, want %s", got, ref.In)
	}
	return tr.F32(t, "model_in.f32")
}

func traceDigests(tr *Trace) map[string]string {
	got := map[string]string{"dense": shaF32(tr.Dense), "feat": shaF32(tr.Feat), "out": shaF32(tr.Out), "softmax": shaF32(tr.Softmax)}
	for s, d := range []string{"0", "1", "2"} {
		got["abs"+d] = shaF32(tr.Abs[s])
		got["bi"+d] = shaF32(tr.BiLSTM[s])
		got["fb"+d] = shaF32(tr.FB[s])
		got["rfft"+d] = shaF32(tr.RFFT[s])
		got["spec"+d] = shaF32(tr.Spec[s])
	}
	return got
}

func checkTrace(t *testing.T, m *Model, x []float32, want map[string]string) {
	t.Helper()
	tr, err := m.RunTrace(x)
	if err != nil {
		t.Fatal(err)
	}
	got := traceDigests(tr)
	if len(got) != len(want) {
		t.Errorf("%d stage digests, want %d", len(got), len(want))
	}
	for k, v := range got {
		if want[k] != v {
			t.Errorf("stage %s differs from TF", k)
		}
	}
}

func TestWired(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the models on the 16 Wired tracks")
	}
	refs := wiredRefs(t)
	t.Run("model8", func(t *testing.T) {
		m := loadModel(t, "model8")
		for _, tc := range []struct{ name string }{
			{"110014017"}, {"15495181"}, {"17765000"}, {"186220684"}, {"209453219"}, {"230060979"}, {"241389004"}, {"258455905"},
			{"2905472"}, {"3151758"}, {"64852368"}, {"69443345"}, {"72790926"}, {"75837571"}, {"76160460"}, {"79570927"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				ref := refs[tc.name]
				x := wiredInput(t, tc.name, ref)
				t0 := time.Now()
				got, err := m.Run(x)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("%d frames in %v", len(got)/2, time.Since(t0))
				if shaF32(got) != ref.Acts {
					t.Errorf("activations %s, rekordbox %s", shaF32(got), ref.Acts)
				}
			})
		}
	})
	t.Run("stages", func(t *testing.T) {
		m8, m7 := loadModel(t, "model8"), loadModel(t, "model7")
		for _, tc := range []struct{ name string }{
			{"110014017"}, {"15495181"}, {"17765000"}, {"186220684"}, {"209453219"}, {"230060979"}, {"241389004"}, {"258455905"},
			{"2905472"}, {"3151758"}, {"64852368"}, {"69443345"}, {"72790926"}, {"75837571"}, {"76160460"}, {"79570927"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				ref := refs[tc.name]
				x := wiredInput(t, tc.name, ref)
				checkTrace(t, m8, x, ref.Model8)
				checkTrace(t, m7, x, ref.Model7["full"])
				checkTrace(t, m7, x[:1938311], ref.Model7["tail"])
			})
		}
	})
	t.Run("chunks", func(t *testing.T) {
		base := loadModel(t, "model7")
		for _, tc := range []struct{ name string }{
			{"110014017"}, {"15495181"}, {"17765000"}, {"186220684"}, {"209453219"}, {"230060979"}, {"241389004"}, {"258455905"},
			{"2905472"}, {"3151758"}, {"64852368"}, {"69443345"}, {"72790926"}, {"75837571"}, {"76160460"}, {"79570927"},
		} {
			t.Run(tc.name, func(t *testing.T) { checkChunks(t, base, tc.name, refs[tc.name]) })
		}
	})
}

func checkChunks(t *testing.T, base *Model, id string, ref wiredRef) {
	tr := fixture.Stage(t, "wired", id)
	pcm := tr.I16(t, "pcm.s16")
	n := len(pcm)/2 - 1
	L, R := make([]float32, n), make([]float32, n)
	for i := range n {
		L[i], R[i] = float32(pcm[2*i])*(1.0/32768), float32(pcm[2*i+1])*(1.0/32768)
	}
	mono := frontend.MonoMix(L, R)
	threadCounts := []int{1, 12}
	if os.Getenv("RB_BEATNET_ALL") != "" {
		threadCounts = []int{1, 2, 12, 32}
	}
	for _, threads := range threadCounts {
		want := ref.Chunks[strconv.Itoa(threads)]
		m := *base
		m.Threads = threads
		plan := frontend.ChunkPlan(n, tr.Int("sr"), true)
		if len(plan) != len(want) {
			t.Errorf("t%d: %d chunks, want %d", threads, len(plan), len(want))
		}
		for _, c := range plan {
			got, err := m.Run(mono[c.Start : c.Start+c.Length])
			if key := strconv.Itoa(c.Start) + "/" + strconv.Itoa(c.Length); err != nil || shaF32(got) != want[key] {
				t.Errorf("t%d chunk %s (%s): differs from TF (%v)", threads, key, c.Kind, err)
			}
		}
	}
}
