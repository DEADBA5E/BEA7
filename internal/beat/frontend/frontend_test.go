package frontend

import (
	"math"
	"slices"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/internal/beat/stages"
)

func f32(b uint32) float32 { return math.Float32frombits(b) }

func TestAnalysisWindow(t *testing.T) {
	t.Run("cases", func(t *testing.T) {
		for _, tc := range []struct {
			hendou               bool
			n, offset, sr        int
			name                 string
			wantCount, wantStart int
		}{
			{n: 0, name: "empty", offset: 7, sr: 44100, wantStart: 7},
			{hendou: true, n: 10000000, name: "hendou", offset: 5, sr: 44100, wantCount: 9999999},
			{n: 2000000, name: "short", offset: 5, sr: 44100, wantCount: 1999999},
			{n: 2646001, name: "exact-minute", offset: 0, sr: 44100, wantCount: 2646000},
			{n: 3000000, name: "tail", offset: 400000, sr: 44100, wantCount: 2646000, wantStart: 353999},
			{n: 9000000, name: "48k", offset: 1000, sr: 48000, wantCount: 2880000, wantStart: 1000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				start, count := AnalysisWindow(tc.n, tc.sr, tc.hendou, tc.offset)
				if start != tc.wantStart || count != tc.wantCount {
					t.Errorf("window (%d, %d), want (%d, %d)", start, count, tc.wantStart, tc.wantCount)
				}
			})
		}
	})
	t.Run("wired", func(t *testing.T) {
		for _, tc := range []struct {
			n, offset, sr        int
			name                 string
			wantCount, wantStart int
		}{
			{n: 10502784, name: "110014017", offset: 404852, sr: 44100, wantCount: 2646000, wantStart: 404852},
			{n: 6522624, name: "15495181", offset: 0, sr: 44100, wantCount: 2646000, wantStart: 0},
			{n: 18949248, name: "17765000", offset: 921200, sr: 44100, wantCount: 2646000, wantStart: 921200},
			{n: 10593792, name: "186220684", offset: 0, sr: 44100, wantCount: 2646000, wantStart: 0},
			{n: 11799936, name: "209453219", offset: 117339, sr: 44100, wantCount: 2646000, wantStart: 117339},
			{n: 8498304, name: "230060979", offset: 719021, sr: 44100, wantCount: 2646000, wantStart: 719021},
			{n: 18752256, name: "241389004", offset: 633230, sr: 44100, wantCount: 2646000, wantStart: 633230},
			{n: 9168768, name: "258455905", offset: 404852, sr: 44100, wantCount: 2646000, wantStart: 404852},
			{n: 8469504, name: "2905472", offset: 0, sr: 44100, wantCount: 2646000, wantStart: 0},
			{n: 7251840, name: "3151758", offset: 651217, sr: 44100, wantCount: 2646000, wantStart: 651217},
			{n: 14185728, name: "64852368", offset: 1978680, sr: 44100, wantCount: 2646000, wantStart: 1978680},
			{n: 8856576, name: "69443345", offset: 28451, sr: 44100, wantCount: 2646000, wantStart: 28451},
			{n: 7613568, name: "72790926", offset: 0, sr: 44100, wantCount: 2646000, wantStart: 0},
			{n: 9045504, name: "75837571", offset: 0, sr: 44100, wantCount: 2646000, wantStart: 0},
			{n: 6433920, name: "76160460", offset: 257575, sr: 44100, wantCount: 2646000, wantStart: 257575},
			{n: 9347328, name: "79570927", offset: 1456340, sr: 44100, wantCount: 2646000, wantStart: 1456340},
		} {
			t.Run(tc.name, func(t *testing.T) {
				start, count := AnalysisWindow(tc.n, tc.sr, false, tc.offset)
				if start != tc.wantStart || count != tc.wantCount {
					t.Errorf("window (%d, %d), want (%d, %d)", start, count, tc.wantStart, tc.wantCount)
				}
			})
		}
	})
}

func TestChunkPlan(t *testing.T) {
	t.Run("cases", func(t *testing.T) {
		for _, tc := range []struct {
			hendou bool
			n, sr  int
			name   string
			want   []Chunk
		}{
			{n: 1000, name: "single", sr: 44100, want: []Chunk{{Kind: KindSingle, Length: 1000}}},
			{hendou: true, n: 2000000, name: "under-a-minute", sr: 44100, want: []Chunk{{Kind: KindPen, Length: 2000000}}},
			{hendou: true, n: 0, name: "empty", sr: 44100, want: []Chunk{{Kind: KindPen}}},
			{hendou: true, n: 7938000, name: "whole-minutes", sr: 44100, want: []Chunk{
				{Kind: KindLoop, Length: 2646000},
				{Kind: KindLoop, Length: 2646000, Start: 2646000, TOffset: f32(0x42700000)},
				{Kind: KindPen, Length: 2646000, Start: 5292000, TOffset: f32(0x42f00000)},
			}},
			{hendou: true, n: 7938100, name: "short-rest", sr: 44100, want: []Chunk{
				{Kind: KindLoop, Length: 2646000},
				{Kind: KindLoop, Length: 2646000, Start: 2646000, TOffset: f32(0x42700000)},
				{Kind: KindPen, Length: 1323050, Start: 5292000, TOffset: f32(0x42f00000)},
				{Kind: KindLast, Length: 1323050, Start: 6615050, TOffset: f32(0x4316004a)},
			}},
			{hendou: true, n: 6692000, name: "long-rest", sr: 44100, want: []Chunk{
				{Kind: KindLoop, Length: 2646000},
				{Kind: KindPen, Length: 2646000, Start: 2646000, TOffset: f32(0x42700000)},
				{Kind: KindLast, Length: 1400000, Start: 5292000, TOffset: f32(0x42f00000)},
			}},
			{hendou: true, n: 9000000, name: "48k", sr: 48000, want: []Chunk{
				{Kind: KindLoop, Length: 2880000},
				{Kind: KindLoop, Length: 2880000, Start: 2880000, TOffset: f32(0x42829cbc)},
				{Kind: KindPen, Length: 1620000, Start: 5760000, TOffset: f32(0x43029cbc)},
				{Kind: KindLast, Length: 1620000, Start: 7380000, TOffset: f32(0x432758d1)},
			}},
			{hendou: true, n: 5000000, name: "96k-under-a-minute", sr: 96000, want: []Chunk{{Kind: KindPen, Length: 5000000}}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := ChunkPlan(tc.n, tc.sr, tc.hendou); !slices.Equal(got, tc.want) {
					t.Errorf("got %+v, want %+v", got, tc.want)
				}
			})
		}
	})
}

func TestSamples(t *testing.T) {
	t.Run("mono", func(t *testing.T) {
		for _, tc := range []struct {
			l, r float32
			name string
			want uint32
		}{
			{l: f32(0x3f800001), name: "sum-rounds-first", r: f32(0x33800000), want: 0x3f000002},
			{l: 0.5, name: "opposite", r: -0.5, want: 0},
			{l: math.MaxFloat32, name: "overflow", r: math.MaxFloat32, want: 0x7f800000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := MonoMix([]float32{tc.l}, []float32{tc.r}); math.Float32bits(got[0]) != tc.want {
					t.Errorf("got %#x, want %#x", math.Float32bits(got[0]), tc.want)
				}
			})
		}
	})
	t.Run("int16", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			want int16
			x    float32
		}{
			{name: "nan", want: -32768, x: float32(math.NaN())},
			{name: "clip-high", want: 32767, x: 1.5},
			{name: "clip-low", want: -32768, x: -1.5},
			{name: "truncate", want: -32767, x: -0.99999},
			{name: "one", want: 32767, x: 1},
			{name: "half", want: 16384, x: 0.5},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := ToInt16Scale([]float32{tc.x}); got[0] != tc.want {
					t.Errorf("got %d, want %d", got[0], tc.want)
				}
			})
		}
	})
}

func TestWired(t *testing.T) {
	if testing.Short() {
		t.Skip("mixes the 16 Wired tracks' decoded PCM")
	}
	t.Run("model-input", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			want string
		}{
			{name: "110014017", want: "15e0c4f925d4e782af44e69f5d9d6a9aeb9589cb5cdbc5ffe5159da4690c65dc"},
			{name: "15495181", want: "c8895c7b0c24cc363b88068c5ffbf5cdcee23cf0ac5764d7ec9f4e94c2b198ed"},
			{name: "17765000", want: "a0efc091b6754d685ab2ad3536b93b01c2bc3ef3cc048f4ea6c51c706a2d0d26"},
			{name: "186220684", want: "d2ebb5e09ff6a9c6639faa1cde0399c764d81ca82b52e190b1d5d94a96e7a245"},
			{name: "209453219", want: "95085cacb595fe2fa2f7429c5d234d7bd134596ea05f5c783c257332271eb41c"},
			{name: "230060979", want: "e9b4e3dccd84c6b234d6bf556108177424b8be4b7de7142ffe1622e910ffb092"},
			{name: "241389004", want: "ecc8598185a298446c5383e15e565259522c1ae98f360e76b99ebbc4c7c2fa8a"},
			{name: "258455905", want: "bedf6dc318860d9b45a076c76494a51dc6b776a5d91ae7e284703bad5fd88bbd"},
			{name: "2905472", want: "c8ed5b234d8fa9f0f67ce7001ebac81fce9470b67326a0513940b7cf93e5d41c"},
			{name: "3151758", want: "c61d5f7bb9775f7856ca1052c21b9f0af6ba1ab25e6b6be72e057846ea3c8f53"},
			{name: "64852368", want: "1c25ac581ad8a7ccbb5000cf230795bb3091c3a297d544c63f4c99090d412b57"},
			{name: "69443345", want: "af66ae3f3d148e6a28015ab04cdcb3dc33bcb67d84425dd9ba49e1e946a6861e"},
			{name: "72790926", want: "4bdd7c37c5f2c945b3eab6a68b6ae78dbac1d13b6793ba5ce0232d710e9c8f90"},
			{name: "75837571", want: "f3d38f78c03a31c47a648db55544589c017f4c6df1068819082016014b5cbd61"},
			{name: "76160460", want: "90ad022f53ff9e4c75939ed02e126f7208b0c5ce9cb62ec107c80373e7bb49f8"},
			{name: "79570927", want: "4ffadbbc18c75f51d7fa479745467feaa6c63922b83d1e5c30a0c95fe67cf67b"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				tr := stages.Load(t, "wired", tc.name)
				start, count := AnalysisWindow(tr.Int("n"), tr.Int("sr"), false, tr.Int("offset"))
				pcm := tr.I16(t, "pcm.s16")
				L, R := make([]float32, count), make([]float32, count)
				for i := range count {
					L[i] = float32(pcm[2*(start+i)]) * (1.0 / 32768)
					R[i] = float32(pcm[2*(start+i)+1]) * (1.0 / 32768)
				}
				b := make([]byte, 0, 4*count)
				for _, v := range MonoMix(L, R) {
					b = append(b, byte(math.Float32bits(v)), byte(math.Float32bits(v)>>8), byte(math.Float32bits(v)>>16), byte(math.Float32bits(v)>>24))
				}
				if got := stages.SHA256(b); got != tc.want {
					t.Errorf("model input %s, want %s", got, tc.want)
				}
			})
		}
	})
}
