//go:build darwin && arm64 && cgo

package fp

import (
	"encoding/binary"
	"math"
	"math/rand"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/internal/fp/applelibm"
)

func compareChunk(start uint32, got, want []uint32) (bad int64, first uint32) {
	for i := range got {
		if got[i] != canon(math.Float32frombits(want[i])) {
			if bad == 0 {
				first = start + uint32(i)
			}
			bad++
		}
	}
	return bad, first
}

func TestAppleFloat32(t *testing.T) {
	t.Run("stride", func(t *testing.T) {
		for _, tc := range []struct {
			apple func(start uint32, out []uint32)
			f     func(float32) float32
			name  string
		}{
			{apple: applelibm.ExpfRange, f: Expf, name: "Expf"},
			{apple: applelibm.LogfRange, f: Logf, name: "Logf"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got, want := make([]uint32, 16), make([]uint32, 16)
				for i := range uint32(1 << 12) {
					start := i * 1048573
					float32Chunk(tc.f)(start, got)
					tc.apple(start, want)
					if bad, first := compareChunk(start, got, want); bad != 0 {
						t.Fatalf("%d mismatches from %#x", bad, first)
					}
				}
			})
		}
	})
	t.Run("exhaustive", func(t *testing.T) {
		if testing.Short() {
			t.Skip("sweeps all 2^32 inputs")
		}
		exhaustive(t)
		for _, tc := range []struct {
			apple func(start uint32, out []uint32)
			f     func(float32) float32
			name  string
		}{
			{apple: applelibm.ExpfRange, f: Expf, name: "Expf"},
			{apple: applelibm.LogfRange, f: Logf, name: "Logf"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var bad atomic.Int64
				var first atomic.Uint32
				forChunks(func(start uint32, out []uint32) []byte {
					want := make([]uint32, len(out))
					tc.apple(start, want)
					float32Chunk(tc.f)(start, out)
					if n, f := compareChunk(start, out, want); n != 0 {
						bad.Add(n)
						first.CompareAndSwap(0, f)
					}
					return nil
				})
				if bad.Load() != 0 {
					t.Fatalf("%d mismatches; first %#x", bad.Load(), first.Load())
				}
			})
		}
	})
}

func checkSincosf(start uint32, n int) (int64, uint32) {
	s, c := make([]uint32, n), make([]uint32, n)
	rs, rc := make([]uint32, n), make([]uint32, n)
	applelibm.SincosfRange(start, rs, rc)
	sincosfChunk(start, s, c)
	for i := range s {
		if s[i] != canon(math.Float32frombits(rs[i])) || c[i] != canon(math.Float32frombits(rc[i])) {
			return 1, start + uint32(i)
		}
	}
	return 0, 0
}

func TestAppleSincosf(t *testing.T) {
	t.Run("stride", func(t *testing.T) {
		for _, tc := range []struct {
			hi, lo     uint32
			name       string
			span, step uint32
		}{
			{hi: math.MaxUint32, lo: 0, name: "all", span: 16, step: 1 << 20},
			{hi: 0x44000000, lo: 0x39800000, name: "key-domain", span: 16, step: 1 << 14},
		} {
			t.Run(tc.name, func(t *testing.T) {
				for b := uint64(tc.lo); b+uint64(tc.span) <= uint64(tc.hi); b += uint64(tc.step) {
					if bad, first := checkSincosf(uint32(b), int(tc.span)); bad != 0 {
						t.Fatalf("mismatch at %#x", first)
					}
				}
			})
		}
	})
	t.Run("domain", func(t *testing.T) {
		if testing.Short() {
			t.Skip("|x| in [2^-12, 512) and a stride of everything else")
		}
		for _, tc := range []struct {
			hi, lo uint32
			name   string
		}{
			{hi: 0x44000000, lo: 0x39800000, name: "key-domain"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				for b := tc.lo; b < tc.hi; b += 1 << 20 {
					n := min(uint32(1<<20), tc.hi-b)
					if bad, first := checkSincosf(b, int(n)); bad != 0 {
						t.Fatalf("mismatch at %#x", first)
					}
				}
				for b := uint64(0); b < 1<<32; b += 1 << 24 {
					if bad, first := checkSincosf(uint32(b), 4096); bad != 0 {
						t.Fatalf("mismatch at %#x", first)
					}
				}
			})
		}
	})
	t.Run("exhaustive", func(t *testing.T) {
		if testing.Short() {
			t.Skip("sweeps all 2^32 inputs")
		}
		exhaustive(t)
		for _, tc := range []struct {
			name string
		}{{"Sincosf"}} {
			t.Run(tc.name, func(t *testing.T) {
				var bad atomic.Int64
				var first atomic.Uint32
				forChunks(func(start uint32, out []uint32) []byte {
					if n, f := checkSincosf(start, len(out)); n != 0 {
						bad.Add(n)
						first.CompareAndSwap(0, f)
					}
					return nil
				})
				if bad.Load() != 0 {
					t.Fatalf("mismatches; first %#x", first.Load())
				}
			})
		}
	})
}

func hypotfInputs(n int, fn func(x, y []float32)) {
	r := uint64(0x9e3779b97f4a7c15)
	next := func() uint32 { r ^= r << 13; r ^= r >> 7; r ^= r << 17; return uint32(r) }
	const blk = 1 << 16
	x, y := make([]float32, blk), make([]float32, blk)
	specials := []float32{0, float32(math.Copysign(0, -1)), 1, -1, math.MaxFloat32, -math.MaxFloat32, 0x1p-149, 0x1p-126,
		float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.NaN()), 3e19, 1e-20}
	for done := 0; done < n; done += blk {
		for i := range x {
			switch {
			case done == 0 && i < len(specials)*len(specials):
				x[i], y[i] = specials[i/len(specials)], specials[i%len(specials)]
			case i%4 == 0:
				x[i] = math.Float32frombits(next()&0x807fffff | (100+next()%40)<<23)
				y[i] = math.Float32frombits(next()&0x807fffff | (100+next()%40)<<23)
			default:
				x[i], y[i] = math.Float32frombits(next()), math.Float32frombits(next())
			}
		}
		fn(x, y)
	}
}

func TestAppleHypotf(t *testing.T) {
	check := func(t *testing.T, n int) {
		ref := make([]float32, 1<<16)
		hypotfInputs(n, func(x, y []float32) {
			applelibm.Hypotf(x, y, ref)
			for i := range x {
				got := Hypotf(x[i], y[i])
				if math.Float32bits(got) != math.Float32bits(ref[i]) && !(got != got && ref[i] != ref[i]) {
					t.Fatalf("Hypotf(%g, %g) = %g, Apple %g", x[i], y[i], got, ref[i])
				}
			}
		})
	}
	t.Run("sample", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			size int
		}{{"specials", 1 << 16}} {
			t.Run(tc.name, func(t *testing.T) { check(t, tc.size) })
		}
	})
	t.Run("random", func(t *testing.T) {
		if testing.Short() {
			t.Skip("4M random pairs (2^28 with RB_EXHAUSTIVE)")
		}
		for _, tc := range []struct {
			name string
			size int
		}{{"xorshift", 1 << 22}} {
			t.Run(tc.name, func(t *testing.T) {
				if os.Getenv("RB_EXHAUSTIVE") != "" {
					tc.size = 1 << 28
				}
				check(t, tc.size)
			})
		}
	})
}

func compareApple(t *testing.T, nChunks int, f func(float64) float64, apple func(x, y []float64), gen func(r *rand.Rand, c int, x []float64)) {
	t.Helper()
	var bad atomic.Int64
	var mu sync.Mutex
	var examples []string
	var wg sync.WaitGroup
	var next atomic.Int64
	for range runtime.NumCPU() {
		wg.Go(func() {
			x, y := make([]float64, 1<<16), make([]float64, 1<<16)
			for {
				c := int(next.Add(1) - 1)
				if c >= nChunks {
					return
				}
				gen(rand.New(rand.NewSource(int64(c)*7919+1)), c, x)
				apple(x, y)
				for i, v := range x {
					if g := f(v); math.Float64bits(g) != math.Float64bits(y[i]) && bad.Add(1) <= 10 {
						mu.Lock()
						examples = append(examples, strconv.FormatUint(math.Float64bits(v), 16)+": go "+
							strconv.FormatUint(math.Float64bits(g), 16)+" apple "+strconv.FormatUint(math.Float64bits(y[i]), 16))
						mu.Unlock()
					}
				}
			}
		})
	}
	wg.Wait()
	if bad.Load() != 0 {
		t.Errorf("%d mismatches, e.g. %v", bad.Load(), examples)
	}
}

func scaled(chunks int, scale bool) int {
	if v, err := strconv.Atoi(os.Getenv("RB_LIBM_SCALE")); err == nil && scale {
		return chunks * v
	}
	return chunks
}

func TestAppleLog10(t *testing.T) {
	t.Run("sample", func(t *testing.T) {
		for _, tc := range []struct {
			apple func(x, y []float64)
			exp   bool
			f     func(float64) float64
			name  string
		}{
			{apple: applelibm.Exp10Slice, exp: true, f: Exp10, name: "Exp10"},
			{apple: applelibm.Log10Slice, exp: false, f: Log10, name: "Log10"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				x := digestInputs(tc.exp, 1<<14)
				y := make([]float64, len(x))
				tc.apple(x, y)
				for i, v := range x {
					if g := tc.f(v); math.Float64bits(g) != math.Float64bits(y[i]) {
						t.Fatalf("f(%#x) = %#x, Apple %#x", math.Float64bits(v), math.Float64bits(g), math.Float64bits(y[i]))
					}
				}
			})
		}
	})
	t.Run("Log10", func(t *testing.T) {
		if testing.Short() {
			t.Skip("tens of millions of inputs")
		}
		for _, tc := range []struct {
			chunks int
			gen    func(r *rand.Rand, c int, x []float64)
			name   string
			scaled bool
		}{
			{chunks: 200, gen: func(r *rand.Rand, c int, x []float64) {
				for i := range x {
					x[i] = math.Float64frombits(r.Uint64())
				}
			}, name: "random-bits", scaled: true},
			{chunks: 200, gen: func(r *rand.Rand, c int, x []float64) {
				for i := range x {
					x[i] = math.Float64frombits(r.Uint64() & 0x7fefffffffffffff)
				}
			}, name: "positive", scaled: true},
			{chunks: 400, gen: func(r *rand.Rand, c int, x []float64) {
				for i := range x {
					x[i] = math.Pow(10, -12+22*r.Float64())
				}
			}, name: "magnitudes", scaled: true},
			{chunks: 20, gen: func(r *rand.Rand, c int, x []float64) {
				for i := range x {
					x[i] = math.Float64frombits(r.Uint64() & (1<<52 - 1))
				}
			}, name: "subnormal", scaled: true},
			{chunks: 2048 + 129, gen: func(r *rand.Rand, c int, x []float64) {
				var base uint64
				if c < 2048 {
					base = uint64(c) << 52
				} else {
					k := uint64(c - 2048)
					base = 0x3ff0000000000000 + (2*k-1)<<44
					if k == 0 {
						base = 0x3ff0000000000000 + 0x7f<<44
					}
				}
				for i := range x {
					x[i] = math.Float64frombits(base + uint64(i) - uint64(len(x)/2))
				}
			}, name: "boundaries", scaled: false},
			{chunks: 1, gen: func(r *rand.Rand, c int, x []float64) {
				for i := range x {
					p := math.Pow(10, float64(i%640-320))
					x[i] = math.Float64frombits(math.Float64bits(p) + uint64(i/640) - 50)
				}
			}, name: "powers-of-ten", scaled: false},
		} {
			t.Run(tc.name, func(t *testing.T) { compareApple(t, scaled(tc.chunks, tc.scaled), Log10, applelibm.Log10Slice, tc.gen) })
		}
	})
	t.Run("Exp10", func(t *testing.T) {
		if testing.Short() {
			t.Skip("tens of millions of inputs")
		}
		for _, tc := range []struct {
			chunks int
			gen    func(r *rand.Rand, c int, x []float64)
			name   string
			scaled bool
		}{
			{chunks: 200, gen: func(r *rand.Rand, c int, x []float64) {
				for i := range x {
					x[i] = math.Float64frombits(r.Uint64())
				}
			}, name: "random-bits", scaled: true},
			{chunks: 300, gen: func(r *rand.Rand, c int, x []float64) {
				for i := range x {
					x[i] = -330 + 642*r.Float64()
				}
			}, name: "full-range", scaled: true},
			{chunks: 300, gen: func(r *rand.Rand, c int, x []float64) {
				for i := range x {
					x[i] = -20 + 30*r.Float64()
				}
			}, name: "audio-range", scaled: true},
			{chunks: 20, gen: func(r *rand.Rand, c int, x []float64) {
				for i := range x {
					x[i] = math.Float64frombits(r.Uint64() & 0xbfefffffffffffff)
				}
			}, name: "tiny", scaled: true},
			{chunks: 64, gen: func(r *rand.Rand, c int, x []float64) {
				pts := []float64{308.25471555991675, -323.60724533877976, -307.6526555685888, -307.6526555685887,
					0, 1, -1, 2, 10, -10, 300, -300, -308, -309, -320, -323, -324}
				for i := range x {
					j := i + c*len(x)
					if j%3 == 0 {
						x[i] = float64(j/3%700) - 350 + float64(j/3/700%1024)/(128*3.321928094887362)
					} else {
						p := pts[(j/3)%len(pts)]
						x[i] = math.Float64frombits(math.Float64bits(p) + uint64(r.Intn(1<<14)) - 1<<13)
					}
				}
			}, name: "boundaries", scaled: false},
		} {
			t.Run(tc.name, func(t *testing.T) { compareApple(t, scaled(tc.chunks, tc.scaled), Exp10, applelibm.Exp10Slice, tc.gen) })
		}
	})
	t.Run("digest", func(t *testing.T) {
		if testing.Short() {
			t.Skip("4M inputs per function")
		}
		for _, tc := range []struct {
			apple func(x, y []float64)
			exp   bool
			name  string
			want  string
		}{
			{apple: applelibm.Exp10Slice, exp: true, name: "Exp10", want: exp10Digest},
			{apple: applelibm.Log10Slice, exp: false, name: "Log10", want: log10Digest},
		} {
			t.Run(tc.name, func(t *testing.T) {
				x := digestInputs(tc.exp, 1<<22)
				y := make([]float64, len(x))
				tc.apple(x, y)
				i := 0
				if got := digestOf(x, func(float64) float64 { i++; return y[i-1] }); got != tc.want {
					t.Errorf("Apple digest %s, want %s", got, tc.want)
				}
			})
		}
	})
}

func TestDumpLogfExceptions(t *testing.T) {
	t.Run("dump", func(t *testing.T) {
		if testing.Short() {
			t.Skip("regenerates logf_apple_exceptions.bin")
		}
		for _, tc := range []struct {
			env, name string
		}{{"RB_DUMP", "positive"}} {
			t.Run(tc.name, func(t *testing.T) {
				path := os.Getenv(tc.env)
				if path == "" {
					t.Skip("set RB_DUMP=<path> to write the logf exception table")
				}
				var table []byte
				ref := make([]uint32, chunk)
				for c := range uint32((1 << 31) / chunk) {
					applelibm.LogfRange(c*chunk, ref)
					for i, r := range ref {
						x := c*chunk + uint32(i)
						if r != math.Float32bits(float32(log64(float64(math.Float32frombits(x))))) && r != 0x7fc00000 && math.Float32frombits(r) == math.Float32frombits(r) {
							table = binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(table, x), r)
						}
					}
				}
				if err := os.WriteFile(path, table, 0o644); err != nil {
					t.Fatal(err)
				}
			})
		}
	})
}
