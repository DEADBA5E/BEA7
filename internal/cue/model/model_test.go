package model

import (
	"math"
	"math/rand"
	"slices"
	"testing"
	"testing/fstest"
)

func TestKernel(t *testing.T) {
	t.Run("asm", func(t *testing.T) {
		for _, tc := range []struct {
			iters, maxK int
			name        string
			seed        int64
		}{
			{iters: 400, maxK: 8, name: "short", seed: 1},
			{iters: 200, maxK: 300, name: "long", seed: 2},
		} {
			t.Run(tc.name, func(t *testing.T) {
				rng := rand.New(rand.NewSource(tc.seed))
				gen := func() float32 {
					switch rng.Intn(8) {
					case 0:
						return float32(rng.NormFloat64() * 1e-39)
					case 1:
						return float32(math.Copysign(0, rng.NormFloat64()))
					case 2:
						return float32(rng.NormFloat64() * 1e30)
					}
					return float32(rng.NormFloat64())
				}
				for it := 0; it < tc.iters; it++ {
					k := 1 + rng.Intn(tc.maxK)
					ldw := k + rng.Intn(5)
					w := make([]float32, 3*ldw+k)
					for i := range w {
						w[i] = gen()
					}
					x := make([]float32, 64+k*3)
					for i := range x {
						x[i] = gen()
					}
					offs := make([]int32, k)
					for i := range offs {
						offs[i] = int32(rng.Intn(len(x) - 16))
					}
					slices.Sort(offs)
					var a, b [64]float32
					kern4x16(&a, x, offs, w, ldw)
					kern4x16Go(&b, x, offs, w, ldw)
					for i := range a {
						if math.Float32bits(a[i]) != math.Float32bits(b[i]) && !(a[i] != a[i] && b[i] != b[i]) {
							t.Fatalf("iteration %d element %d: %v vs %v", it, i, a[i], b[i])
						}
					}
				}
			})
		}
	})
}

func TestMLAS(t *testing.T) {
	t.Run("samplecnn", func(t *testing.T) {
		for _, tc := range []struct {
			dop, k, m, n int
			name, want   string
			pointwise    bool
		}{
			{dop: 6, k: 3, m: 128, n: 19683, name: "layer1", want: "0-19683:0"},
			{dop: 6, k: 384, m: 128, n: 19683, name: "layer2", want: "0-19683:0,128,256"},
			{dop: 6, k: 384, m: 256, n: 2187, name: "layer4", want: "0-2187:0,128,256"},
			{dop: 16, k: 384, m: 256, n: 2187, name: "layer4-dop16", want: "0-2160:0,128,256 2160-2187:0"},
			{dop: 1, k: 768, m: 256, n: 729, name: "layer5-dop1", want: "0-729:0,128,256,384,512,640"},
			{dop: 6, k: 768, m: 256, n: 729, name: "layer5", want: "0-729:0,128,256,384,512,640"},
			{dop: 8, k: 768, m: 256, n: 729, name: "layer5-dop8", want: "0-672:0,128,256,384,512,640 672-729:0,256,512"},
			{dop: 12, k: 768, m: 256, n: 729, name: "layer5-dop12", want: "0-704:0,256,512 704-729:0,512"},
			{dop: 16, k: 768, m: 256, n: 729, name: "layer5-dop16", want: "0-720:0,256,512 720-729:0"},
			{dop: 16, k: 768, m: 256, n: 243, name: "layer6", want: "0-243:0,128,256,384,512,640"},
			{dop: 6, k: 768, m: 256, n: 27, name: "layer8", want: "0-27:0,512"},
			{dop: 6, k: 768, m: 512, n: 3, name: "layer10", want: "0-3:0"},
			{dop: 6, k: 512, m: 512, n: 1, name: "layer11", pointwise: true, want: "0-1:0"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := rangesString(convRanges(tc.m, tc.n, tc.k, tc.pointwise, tc.dop)); got != tc.want+" " {
					t.Errorf("got %q", got)
				}
			})
		}
	})
}

func TestSynthetic(t *testing.T) {
	t.Run("cnn", func(t *testing.T) {
		const features = "47c28716c4941034f9e76b3ee403fbc51a75a6d2ee8e14ffdc9b35fe3ee0a36f"
		g, err := parseModel(tinyCNN())
		if err != nil {
			t.Fatal(err)
		}
		c, err := newCNN(g)
		if err != nil {
			t.Fatal(err)
		}
		w := lcgFloats(2*59049, 5, 1)
		for _, tc := range []struct {
			dop     int
			name    string
			workers int
		}{
			{dop: 1, name: "dop1", workers: 1},
			{dop: 6, name: "dop6"},
			{dop: 16, name: "dop16", workers: 3},
		} {
			t.Run(tc.name, func(t *testing.T) {
				c := *c
				c.DOP, c.Workers = tc.dop, tc.workers
				var tapped []string
				f, err := c.Features(w, func(name string, rows int, data []float32) {
					tapped = append(tapped, name+"="+digest32(data)[:16])
				})
				if err != nil {
					t.Fatal(err)
				}
				if len(f) != 32 || digest32(f) != features {
					t.Errorf("%d features %s", len(f), digest32(f))
				}
				want := []string{"p0=ac3649c276569be2", "p1=19730b09da83bd58", "p2=9214cc2cd803cf50", "p3=d47dccde591a2df1",
					"p4=b68cf96655a079cb", "p5=cf464e79cf3df67c", "p6=d50ba825fa4367ee", "p7=40bafc73fd5449aa",
					"p8=7fe73e1473b602b4", "p9=ee42f4df50b9fcb9", "p10=47c28716c4941034"}
				if !slices.Equal(tapped, want) {
					t.Errorf("taps %v", tapped)
				}
			})
		}
	})
	t.Run("trees", func(t *testing.T) {
		g, err := parseModel(tinyTrees(8))
		if err != nil {
			t.Fatal(err)
		}
		e, err := newTreeEnsemble(g)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			n          int
			name, want string
		}{
			{n: 1, name: "1", want: "10de9ef12e6ca7ad743a1cc0970fe478be63e610ab23d4cc1f5d50555accf14e"},
			{n: 10, name: "10", want: "4e47a7ea6b00311f7dfcd986331dd6a92f7cdb265f2747d96ea227922d462bfd"},
			{n: 50, name: "50", want: "602954d9a8067fdf1468c2026b8e520b8d2a4b0e65b667478875979599818545"},
			{n: 51, name: "51-partitioned", want: "bb5579526c9fc7de89a61290ffed09eb0f011aa64038404058fb21365e9d62c8"},
			{n: 120, name: "120-partitioned", want: "d6cd2f0f7e1c556a3c6bd864b1667ab3681ec958d708a37abc1c100112ea21af"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				for _, dop := range []int{1, 6, 16} {
					e := *e
					e.DOP = dop
					y, err := e.Predict(treeInput(tc.n, 5), tc.n, 5)
					if err != nil {
						t.Fatal(err)
					}
					if digest32(y) != tc.want {
						t.Errorf("DOP %d: %s", dop, digest32(y))
					}
				}
			})
		}
	})
	t.Run("open", func(t *testing.T) {
		for _, tc := range []struct {
			fs   fstest.MapFS
			name string
			ok   bool
		}{
			{fs: fstest.MapFS{"m/" + XGBFile: {Data: tinyTrees(3)}, "m/" + CNNFile: {Data: tinyCNN()}}, name: "both", ok: true},
			{fs: fstest.MapFS{"m/" + CNNFile: {Data: tinyCNN()}}, name: "no-xgb"},
			{fs: fstest.MapFS{"m/" + XGBFile: {Data: tinyTrees(3)}}, name: "no-cnn"},
			{fs: fstest.MapFS{"m/" + XGBFile: {Data: tinyTrees(3)}, "m/" + CNNFile: {Data: tinyTrees(3)}}, name: "swapped"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				m, err := Open(tc.fs, "m")
				if (err == nil) != tc.ok {
					t.Fatalf("err %v", err)
				}
				if !tc.ok {
					return
				}
				m.SetDOP(2)
				if f, err := m.Features(make([]float32, 59049)); err != nil || len(f) != 16 {
					t.Errorf("features %d, %v", len(f), err)
				}
				if y, err := m.XGB(make([]float64, 10), 2, 5); err != nil || len(y) != 2 {
					t.Errorf("xgb %v, %v", y, err)
				}
			})
		}
	})
	t.Run("errors", func(t *testing.T) {
		g, err := parseModel(tinyCNN())
		if err != nil {
			t.Fatal(err)
		}
		c, err := newCNN(g)
		if err != nil {
			t.Fatal(err)
		}
		gt, err := parseModel(tinyTrees(3))
		if err != nil {
			t.Fatal(err)
		}
		e, err := newTreeEnsemble(gt)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			err  func() error
			name string
		}{
			{err: func() error { _, err := parseModel([]byte{0xff}); return err }, name: "bad-key"},
			{err: func() error { _, err := parseModel(pb(nil).varint(1, 7)); return err }, name: "no-graph"},
			{err: func() error {
				_, err := parseModel(pb(nil).bytes(7, pb(nil).bytes(5, onnxTensor("t", []int64{3}, []float32{1}, true))))
				return err
			}, name: "tensor-size"},
			{err: func() error { _, err := parseModel(pb(nil).bytes(7, pb(nil).key(1, 3))); return err }, name: "wire-type"},
			{err: func() error { _, err := newCNN(gt); return err }, name: "cnn-from-trees"},
			{err: func() error { _, err := newTreeEnsemble(g); return err }, name: "trees-from-cnn"},
			{err: func() error { _, err := c.Features(make([]float32, 100), nil); return err }, name: "waveform-length"},
			{err: func() error { _, err := e.Predict(make([]float64, 9), 2, 5); return err }, name: "short-input"},
			{err: func() error { _, err := e.Predict(make([]float64, 8), 2, 4); return err }, name: "narrow-input"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if tc.err() == nil {
					t.Error("no error")
				}
			})
		}
	})
}
