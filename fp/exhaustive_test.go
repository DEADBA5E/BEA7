package fp

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"math/rand"
	"os"
	"runtime"
	"sync"
	"testing"
)

const (
	chunk         = 1 << 22
	exp10Digest   = "95907fce658ff5697a84a337514f8bb92d07003b74fde72c836ddd3bf89fec20"
	expfDigest    = "83aeecad0f212a5ce00b2c74cc87fa0f3d4b957c51bee8cf8a5ca7255a38eae0"
	log10Digest   = "8159ad43fe14991cb29d25c105e6485e5f5618adc0420bb07afe94ceeaa6f40a"
	logfDigest    = "fc1856f51048e38c78990889d7680e451c433a7ad7ae038a80d4be1b2617910f"
	sincosfDigest = "96ac1f2d401feac7bca69ec6d1df0aa82386a6a6f348ff3fd40b1c8da8713ac5"
)

func canon(v float32) uint32 {
	if v != v {
		return 0x7fc00000
	}
	return math.Float32bits(v)
}

func float32Chunk(f func(float32) float32) func(start uint32, out []uint32) {
	return func(start uint32, out []uint32) {
		for i := range out {
			out[i] = canon(f(math.Float32frombits(start + uint32(i))))
		}
	}
}

func sincosfChunk(start uint32, s, c []uint32) {
	for i := range s {
		a, b := Sincosf(math.Float32frombits(start + uint32(i)))
		s[i], c[i] = canon(a), canon(b)
	}
}

func forChunks(f func(start uint32, out []uint32) []byte) [][]byte {
	n := (1 << 32) / chunk
	sums := make([][]byte, n)
	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.NumCPU())
	for c := range n {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			sums[c] = f(uint32(c*chunk), make([]uint32, chunk))
		}()
	}
	wg.Wait()
	return sums
}

func digest(sums [][]byte) string {
	h := sha256.New()
	for _, s := range sums {
		h.Write(s)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func chunkSum(out []uint32) []byte {
	b := make([]byte, 4*len(out))
	for i, v := range out {
		b[4*i], b[4*i+1], b[4*i+2], b[4*i+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
	}
	s := sha256.Sum256(b)
	return s[:]
}

func digestInputs(exp bool, n int) []float64 {
	r := rand.New(rand.NewSource(20261129))
	x := make([]float64, n)
	for i := range x {
		switch i & 3 {
		case 0:
			x[i] = math.Float64frombits(r.Uint64())
		case 1:
			if exp {
				x[i] = -330 + float64(642*r.Float64())
			} else {
				x[i] = math.Float64frombits(r.Uint64() & (1<<52 - 1))
			}
		default:
			if exp {
				x[i] = -20 + float64(30*r.Float64())
			} else {
				x[i] = math.Float64frombits(0x3d06849b86a12b9b + uint64(r.Int63n(0x4202a05f20000000-0x3d06849b86a12b9b)))
			}
		}
	}
	return x
}

func exhaustive(t *testing.T) {
	t.Helper()
	if os.Getenv("RB_EXHAUSTIVE") == "" {
		t.Skip("set RB_EXHAUSTIVE=1 to sweep all 2^32 inputs")
	}
}

func TestExhaustive(t *testing.T) {
	t.Run("float32", func(t *testing.T) {
		if testing.Short() {
			t.Skip("sweeps all 2^32 inputs")
		}
		exhaustive(t)
		for _, tc := range []struct {
			name string
			sum  func(start uint32, out []uint32) []byte
			want string
		}{
			{name: "Expf", sum: func(start uint32, out []uint32) []byte {
				float32Chunk(Expf)(start, out)
				return chunkSum(out)
			}, want: expfDigest},
			{name: "Logf", sum: func(start uint32, out []uint32) []byte {
				float32Chunk(Logf)(start, out)
				return chunkSum(out)
			}, want: logfDigest},
			{name: "Sincosf", sum: func(start uint32, out []uint32) []byte {
				c := make([]uint32, len(out))
				sincosfChunk(start, out, c)
				return append(chunkSum(out), chunkSum(c)...)
			}, want: sincosfDigest},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := digest(forChunks(tc.sum)); got != tc.want {
					t.Errorf("digest %s, want %s", got, tc.want)
				}
			})
		}
	})
	t.Run("float64", func(t *testing.T) {
		if testing.Short() {
			t.Skip("4M inputs per function")
		}
		for _, tc := range []struct {
			exp  bool
			f    func(float64) float64
			name string
			want string
		}{
			{exp: true, f: Exp10, name: "Exp10", want: exp10Digest},
			{exp: false, f: Log10, name: "Log10", want: log10Digest},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := digestOf(digestInputs(tc.exp, 1<<22), tc.f); got != tc.want {
					t.Errorf("digest %s, want %s", got, tc.want)
				}
			})
		}
	})
}
