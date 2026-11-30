package cue

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

func TestResample(t *testing.T) {
	t.Run("lagrange", func(t *testing.T) {
		for _, tc := range []struct {
			bits uint32
			name string
			x    float32
		}{
			{bits: 0x3f000000, name: "0", x: 0},
			{bits: 0x3f171f00, name: "0.125", x: 0.125},
			{bits: 0x3f48999a, name: "0.5", x: 0.5},
			{bits: 0x3f4a8131, name: "0.9", x: 0.9},
			{bits: 0x3f370b97, name: "third", x: 0.33333334},
		} {
			t.Run(tc.name, func(t *testing.T) {
				h := [5]float32{0.1, -0.25, 0.5, 0.75, -1}
				v := lagrange(h[0], h[1], h[2], h[3], h[4], tc.x)
				if math.Float32bits(v) != tc.bits {
					t.Errorf("got %#08x, want %#08x", math.Float32bits(v), tc.bits)
				}
				ref := 0.0
				for k := 0; k < 5; k++ {
					c := 1.0
					for j := 0; j < 5; j++ {
						if j != k {
							c *= (float64(tc.x) - float64(j-2)) / float64(k-j)
						}
					}
					ref += c * float64(h[k])
				}
				if math.Abs(float64(v)-ref) > 1e-6 {
					t.Errorf("%v is not Lagrange interpolation (%v)", v, ref)
				}
			})
		}
	})
	t.Run("pcm22", func(t *testing.T) {
		for _, tc := range []struct {
			digest, name string
			mono         bool
			n, sr, want  int
		}{
			{digest: "5944a4dce1d1cd7bf241b5b0b5d3c77fc8d2d7b7897513644175ad725ff26070", n: 3 * 44100, name: "44100", sr: 44100, want: 66150},
			{digest: "73c9db9c5685c38f276811c9a9038d2c9955fed2c3a323e5b03d1ca3ac01d414", n: 3 * 48000, name: "48000", sr: 48000, want: 66150},
			{digest: "b3abf79e3b446759479604f5f73910a4c6f95bfedf19cab9d2513340c261f2b4", mono: true, n: 2*44100 + 17, name: "mono", sr: 44100, want: 44108},
			{digest: "d454c20d4300a6d50811c36bf655723a78114e4492da2d1cd4de813496b03cc9", n: 32000 + 5, name: "32000", sr: 32000, want: 22053},
			{n: 100, name: "no-rate"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				L, R := lcg(tc.n, 3), lcg(tc.n, 4)
				if tc.mono {
					R = nil
				}
				out, over := resample22k(L, R, tc.sr)
				if len(out) != tc.want || over != 0 {
					t.Fatalf("%d samples (overread %d), want %d", len(out), over, tc.want)
				}
				if tc.digest != "" && digest(out) != tc.digest {
					t.Errorf("digest %s", digest(out))
				}
			})
		}
	})
	t.Run("fed", func(t *testing.T) {
		for _, tc := range []struct {
			in, want []float32
			name     string
		}{
			{name: "empty"},
			{in: []float32{0.5}, name: "one", want: []float32{}},
			{in: []float32{0.5, -1, 1, float32(math.NaN()), 3.0517578e-05, 0}, name: "clamp", want: []float32{16384, -32768, 32767, -32768, 1}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := Fed(tc.in); !slices.Equal(got, tc.want) && len(got)+len(tc.want) > 0 {
					t.Errorf("got %v, want %v", got, tc.want)
				}
			})
		}
	})
}

func TestScores(t *testing.T) {
	t.Run("beats", func(t *testing.T) {
		ms := []int{0, 1, 230, 1000, 59999, 123457, 359999}
		for _, tc := range []struct {
			name string
			sr   int
			want []int64
		}{
			{name: "44100", sr: 44100, want: []int64{0, 44, 10143, 44100, 2645956, 5444454, 15875956}},
			{name: "48000", sr: 48000, want: []int64{0, 48, 11040, 48000, 2879952, 5925936, 17279952}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := beatSamples(ms, tc.sr); !slices.Equal(got, tc.want) {
					t.Errorf("got %v", got)
				}
			})
		}
	})
	t.Run("positions", func(t *testing.T) {
		beats := beatSamples([]int{230, 730, 1230, 1730, 2230}, 48000)
		for _, tc := range []struct {
			kinds   []int
			name    string
			ok      bool
			phrases []Phrase
			pos     []int64
		}{
			{kinds: []int{1, 5, 9}, name: "duplicate", ok: true, phrases: []Phrase{{1, 1}, {3, 2}, {3, 5}, {5, 9}}, pos: []int64{5072, 27122, 49172}},
			{name: "out-of-range", phrases: []Phrase{{6, 1}}},
			{name: "zero-beat", phrases: []Phrase{{0, 1}}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				pos, kinds, ok := positions(beats, 48000, tc.phrases)
				if ok != tc.ok || !slices.Equal(pos, tc.pos) || !slices.Equal(kinds, tc.kinds) {
					t.Errorf("got %v %v %v", pos, kinds, ok)
				}
			})
		}
	})
	t.Run("window", func(t *testing.T) {
		padded := pad22(make([]float32, 400000))
		for _, tc := range []struct {
			lo, n int
			name  string
			pos   int64
		}{
			{lo: 1458, n: 354294, name: "start", pos: 0},
			{lo: 2458, n: 354294, name: "1000", pos: 1000},
			{lo: 101458, n: 354294, name: "middle", pos: 100000},
			{lo: 401457, n: 354294, name: "last", pos: 399999},
			{lo: -1, name: "past-pad", pos: 400000 + 178605},
			{lo: -1, name: "far", pos: 700000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w := window(padded, tc.pos)
				lo := -1
				if w != nil {
					lo = cap(padded) - cap(w)
				}
				if len(w) != tc.n || lo != tc.lo {
					t.Errorf("window [%d, +%d)", lo, len(w))
				}
			})
		}
	})
}

func TestSelect(t *testing.T) {
	t.Run("sort", func(t *testing.T) {
		for _, tc := range []struct {
			digest, name string
			mod, mul, n  int
		}{
			{digest: "9423ba5a393e6de7e2fd88bebf7358ba4b002d35ac289249920a97153bc11031", mod: 4, mul: 5, n: 29, name: "insertion"},
			{digest: "afcc6d64c45e1af7e42509eff38cec24f837f44415f670a46d62cda4a1e3180e", mod: 5, mul: 7, n: 64, name: "introsort"},
			{digest: "6773f6f5403546d2bd281500c74795f4b2de5777f997a1abcd2b911060ecffe9", mod: 11, mul: 37, n: 1200, name: "ninther"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				a := make([]Pair, tc.n)
				for i := range a {
					a[i] = Pair{Key: i, Score: float32((i * tc.mul) % tc.mod)}
				}
				libcxxSort(a, byScoreDesc)
				if d := digest(a); d != tc.digest {
					t.Errorf("tie order differs from libc++: %s", d)
				}
			})
		}
	})
	t.Run("total", func(t *testing.T) {
		pairs := make([]Pair, 40)
		s := uint32(9)
		for i := range pairs {
			s = s*1664525 + 1013904223
			pairs[i] = Pair{Key: int(s>>24) % 200, Score: float32(int(s>>8)%13) * 0.25}
		}
		personal := map[int]float32{3: 0.5, 5: 0.25, 10: 1, 11: 1, 40: 0.75, 46: 0.125, 120: 2}
		for _, tc := range []struct {
			name, want string
			pairs      []Pair
			personal   map[int]float32
		}{
			{name: "candidates", pairs: pairs, want: "d2f7284916f563c72ac76bb042eb3a2421f330cc46a1950f0a569303ac0105ff"},
			{name: "personal", pairs: pairs, personal: personal, want: "affc7b581f019649ea35a4b6f8e674efe4907969378efcd37054cb5f72de872e"},
			{name: "personal-only", personal: personal, want: "1723c36f29035597f47b357b90265982c4f41752c7f27a17fea587de518a135e"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if d := digest(totalScores(tc.pairs, tc.personal)); d != tc.want {
					t.Errorf("digest %s", d)
				}
			})
		}
	})
	t.Run("candidates", func(t *testing.T) {
		for _, tc := range []struct {
			beats      []int
			name, want string
			scores     []float32
		}{
			{beats: []int{3, 19, 35, 51, 67, 83}, name: "fewer-scores", scores: []float32{0.5, 0, 1.25, 0.5, 2}, want: "7e6e9ff142b1b9086987a604dcf07b57b8f3e8f1e538a90f53ac71e501eaf3ec"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if d := digest(candidatePairs(tc.beats, tc.scores)); d != tc.want {
					t.Errorf("digest %s", d)
				}
			})
		}
	})
	t.Run("cues", func(t *testing.T) {
		grid := []BeatRef{{230, 3}, {730, 4}, {1230, 1}, {1730, 2}, {2230, 3}, {2730, 4}, {3230, 1}, {3730, 2}}
		cand := []Pair{{6, 1}, {2, 0.9}, {7, 0.8}, {1, 0.7}, {20, 0.6}, {4, 0.5}}
		for _, tc := range []struct {
			cand       []Pair
			grid       []BeatRef
			kbase      int
			name, want string
		}{
			{cand: cand, grid: grid, name: "fresh", want: "[{1 1230} {2 730} {3 3230} {5 3730}]"},
			{cand: cand, grid: grid, kbase: 4, name: "second-run", want: "[{6 1230} {7 730} {8 3230} {9 3730}]"},
			{cand: cand, grid: grid, kbase: 14, name: "slots-full", want: "[{16 1230} {17 730} {0 3230} {0 3730}]"},
			{cand: cand[:2], grid: grid[:2], name: "no-downbeat", want: "[{1 0} {2 0}]"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := fmt.Sprint(intelligentCues(tc.grid, tc.cand, tc.kbase)); got != tc.want {
					t.Errorf("got %s", got)
				}
			})
		}
	})
	t.Run("rows", func(t *testing.T) {
		for _, tc := range []struct {
			abs, kind, ms int
			name, want    string
			vbr           bool
		}{
			{kind: 1, ms: 1230, name: "flac", want: "1/1230/184/0/0/-1/255/0/CUE(Auto)"},
			{abs: 12345, kind: 2, ms: 99999, name: "vbr-mp3", vbr: true, want: "2/99999/14999/7499/12345/-1/255/0/CUE(Auto)"},
			{kind: 5, ms: 7, name: "vbr-start", vbr: true, want: "5/7/1/0/0/-1/255/0/CUE(Auto)"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := rowsString([]Row{cueRow(tc.kind, tc.ms, tc.vbr, tc.abs)}); got != tc.want {
					t.Errorf("got %s", got)
				}
			})
		}
	})
}

func TestMpeg(t *testing.T) {
	t.Run("synthetic", func(t *testing.T) {
		for _, tc := range []struct {
			abs                                   []int
			audLen, frames, n, srCode, start, ver int
			brs                                   func(int) int
			id3, ok, vbr, xing                    bool
			name, pvbr                            string
			total                                 int
		}{
			{
				abs: []int{0, 0, 0, 0, 11327, 802816, 1540175, 0}, audLen: 1550667, brs: func(i int) int { return 5 + i%7 }, frames: 4000, id3: true,
				n: 1550908, name: "xing", ok: true, pvbr: "edf98dc275ea98e9d1cd392192b16e5dbbfce925766f27fd36aa7a2a2b95ee1d",
				srCode: 4, start: 113, total: 4608000, vbr: true, ver: 1, xing: true,
			},
			{
				abs: make([]int, 8), audLen: 1669333, brs: func(int) int { return 9 }, n: 1669464, name: "cbr", ok: true,
				pvbr: "5a312281df4bd8dfbb4d4a94ad0bf44d01bb8cfced1206b90e21b4ca0568cdb1", srCode: 4, start: 3, ver: 1,
			},
			{
				abs: []int{0, 0, 0, 0, 12520, 1077817, 2072545, 0}, audLen: 2083813, brs: func(i int) int { return 9 + (i/40)%3 }, frames: 4000, id3: true,
				n: 2084054, name: "bitrate-change", ok: true, pvbr: "76475a79fc109c37b3952a0f88ddc13e11495feaed9d8930d7edd321aff5b1d5",
				srCode: 4, start: 113, total: 4608000, vbr: true, ver: 1,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				d := mpegBytes(tc.id3, tc.xing, tc.brs, 4000)
				if len(d) != tc.n {
					t.Fatalf("synthetic file has %d bytes, want %d", len(d), tc.n)
				}
				f := ScanMpeg(d)
				if f.OK != tc.ok || f.VBR != tc.vbr || f.Start != tc.start || f.AudLen != tc.audLen || f.Ver != tc.ver ||
					f.SRCode != tc.srCode || len(f.FrameOffsets) != tc.frames {
					t.Errorf("scan %+v", *f)
				}
				total, tab := f.PVBR()
				if total != tc.total || digest(tab) != tc.pvbr {
					t.Errorf("PVBR total %d, table %s", total, digest(tab))
				}
				var abs []int
				for _, ms := range []int{0, 100, 209, 210, 1000, 54321, 104000, 200000} {
					abs = append(abs, f.InMpegAbs(ms))
				}
				if !slices.Equal(abs, tc.abs) {
					t.Errorf("InMpegAbs %v", abs)
				}
			})
		}
	})
	t.Run("not-mpeg", func(t *testing.T) {
		for _, tc := range []struct {
			d    []byte
			name string
		}{
			{d: []byte("ID3"), name: "short"},
			{d: make([]byte, 4096), name: "zeros"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if f := ScanMpeg(tc.d); f.OK || f.InMpegAbs(100000) != 0 {
					t.Errorf("scan %+v", *f)
				}
			})
		}
	})
	t.Run("extension", func(t *testing.T) {
		for _, tc := range []struct {
			name, path string
			want       bool
		}{
			{name: "mp3", path: "a/b.mp3", want: true},
			{name: "upper", path: "B.MP3", want: true},
			{name: "flac", path: "b.flac"},
			{name: "empty"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if IsMP3(tc.path) != tc.want {
					t.Errorf("IsMP3(%q) = %v", tc.path, !tc.want)
				}
			})
		}
	})
}

func TestAnalyze(t *testing.T) {
	t.Run("synthetic", func(t *testing.T) {
		for _, tc := range []struct {
			name, pairs, pcm22, rows, scores, total string
			spec                                    synthSpec
		}{
			{
				name:   "44100",
				pairs:  "4a52dd204cf7ba5b501d23772d0a334a13cde1dd8bd0c329b08923bfc3f8cf6c",
				pcm22:  "caf2ea3bd998ec1c3368a93f047cbb95e1d7a2c4106fe0ed298c4e5b5ed6fb6c",
				rows:   "1/1230/184/0/0/-1/255/0/CUE(Auto) 2/17230/2584/0/0/-1/255/0/CUE(Auto) 3/21230/3184/0/0/-1/255/0/CUE(Auto) 5/37230/5584/0/0/-1/255/0/CUE(Auto)",
				scores: "3d7b010abead2f576cc35f9afb52aef536c952f59c47cb17b5c67bce8d3aec1c",
				spec:   synthSpec{beatMs: 500, firstMs: 230, firstNum: 3, kinds: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, mood: 2, seconds: 40, sr: 44100},
				total:  "4c24f465e9051e89297da4da97751c38829ab6d55670eed1482c8ef9aaf9f341",
			},
			{
				name:   "48000-duplicate",
				pairs:  "5f96a2132c8a974c57c5d9fb06d57c85b4e66bf13a63a2223d76d1857102d62f",
				pcm22:  "ba63c09641b7518327b299c55eddb099dad8dea3f00a027f06d80c910616fe0b",
				rows:   "1/0/0/0/0/-1/255/0/CUE(Auto) 2/4690/703/0/0/-1/255/0/CUE(Auto) 3/8442/1266/0/0/-1/255/0/CUE(Auto) 5/15946/2391/0/0/-1/255/0/CUE(Auto)",
				scores: "aa392a091745e6228b3de2f39fa272768aeabcbe64c4ab00c3661f06389f5be3",
				spec:   synthSpec{beatMs: 469, dup: true, firstNum: 1, kinds: []int{3, 1, 1, 2, 5, 9, 4}, mood: 2, seconds: 30, sr: 48000},
				total:  "71bbc4f3b1aea2dacab2c0f0d359d8a2cbcb900c945cd73b6915bc81a98e63e3",
			},
			{
				name:   "bad-mood",
				pairs:  digest(),
				pcm22:  "97f9d29ec31bbea174af9e91b16ca6dc102e9e75097428756554d001c4acdbcf",
				rows:   "1/1600/240/0/0/-1/255/0/CUE(Auto)",
				scores: digest(),
				spec:   synthSpec{beatMs: 500, firstMs: 100, firstNum: 2, kinds: []int{1, 2}, mood: 4, seconds: 20, sr: 44100},
				total:  digest(),
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				r, err := Analyze(fakeModels{}, synthInput(tc.spec))
				if err != nil {
					t.Fatal(err)
				}
				for _, c := range []struct{ got, name, want string }{
					{got: digest(r.PCM22), name: "pcm22", want: tc.pcm22},
					{got: digest(r.Scores), name: "scores", want: tc.scores},
					{got: digest(r.Pairs), name: "pairs", want: tc.pairs},
					{got: digest(r.Total), name: "total", want: tc.total},
					{got: rowsString(r.Rows), name: "rows", want: tc.rows},
				} {
					if c.got != c.want {
						t.Errorf("%s: %s", c.name, c.got)
					}
				}
			})
		}
	})
}
