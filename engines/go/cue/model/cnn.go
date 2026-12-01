package model

import (
	"math"
	"runtime"
	"sync"

	"github.com/cockroachdb/errors"
)

type convLayer struct {
	b, w                       []float32
	cin, cout, kw, pad, stride int
	in, out                    string
	pool                       int
}

type CNN struct {
	DOP     int
	Workers int
	input   int
	layers  []convLayer
}

// ! ORT 1.18's macOS build has no cpuinfo, so the app's session pool is
// ! PosixEnv::DefaultNumCores() = hardware_concurrency()/2 (6 on the 12-core reference Mac).
// ! MLAS plans for this network are identical for every DOP in 1..6 (doc/spec/11-autocue.md §12.5).
const DefaultDOP = 6

func attrInts(n *node, name string, want int) ([]int64, error) {
	v := n.intsAttr(name, nil)
	if len(v) != want {
		return nil, errors.Newf("samplecnn: %s %s = %v", n.name, name, v)
	}
	return v, nil
}

func newCNN(g *graph) (*CNN, error) {
	c := &CNN{DOP: DefaultDOP, input: 59049}
	cur := ""
	if len(g.inputs) > 0 {
		cur = g.inputs[0]
	}
	var pending *convLayer
	done := false
	for _, n := range g.nodes {
		if done {
			break
		}
		if len(n.inputs) == 0 || n.inputs[0] != cur {
			continue
		}
		switch n.op {
		case "Unsqueeze":
			if a, _ := attrInts(n, "axes", 1); len(a) != 1 || a[0] != 1 {
				return nil, errors.Newf("samplecnn: unexpected %s", n.name)
			}
		case "Conv":
			if len(n.inputs) < 3 {
				return nil, errors.Newf("samplecnn: %s without bias", n.name)
			}
			w, ok1 := g.inits[n.inputs[1]]
			b, ok2 := g.inits[n.inputs[2]]
			if !ok1 || !ok2 || len(w.dims) != 3 {
				return nil, errors.Newf("samplecnn: %s without constant weights/bias", n.name)
			}
			ks, err1 := attrInts(n, "kernel_shape", 1)
			st, err2 := attrInts(n, "strides", 1)
			pd, err3 := attrInts(n, "pads", 2)
			if err1 != nil || err2 != nil || err3 != nil || pd[0] != pd[1] || n.intAttr("group", 1) != 1 ||
				ks[0] != w.dims[2] {
				return nil, errors.Newf("samplecnn: unsupported conv %s", n.name)
			}
			if d := n.intsAttr("dilations", []int64{1}); len(d) != 1 || d[0] != 1 {
				return nil, errors.Newf("samplecnn: dilated conv %s", n.name)
			}
			pending = &convLayer{b: b.float, cin: int(w.dims[1]), cout: int(w.dims[0]), in: cur, kw: int(w.dims[2]),
				pad: int(pd[0]), stride: int(st[0]), w: w.float}
			if len(b.float) != pending.cout {
				return nil, errors.Newf("samplecnn: %s bias size", n.name)
			}
		case "Relu":
			if pending == nil {
				return nil, errors.New("samplecnn: Relu without Conv")
			}
		case "MaxPool":
			ks, err1 := attrInts(n, "kernel_shape", 1)
			st, err2 := attrInts(n, "strides", 1)
			if pending == nil || err1 != nil || err2 != nil || ks[0] != st[0] || n.intAttr("ceil_mode", 0) != 0 {
				return nil, errors.Newf("samplecnn: unsupported pool %s", n.name)
			}
			if p := n.intsAttr("pads", []int64{0, 0}); len(p) != 2 || p[0] != 0 || p[1] != 0 {
				return nil, errors.Newf("samplecnn: padded pool %s", n.name)
			}
			pending.pool = int(ks[0])
			pending.out = n.outputs[0]
			c.layers = append(c.layers, *pending)
			pending = nil
		case "Squeeze":
			if n.outputs[0] != "features" {
				return nil, errors.Newf("samplecnn: unexpected Squeeze %s", n.name)
			}
			done = true
		default:
			return nil, errors.Newf("samplecnn: unsupported op %s (%s)", n.op, n.name)
		}
		cur = n.outputs[0]
	}
	if !done || len(c.layers) == 0 {
		return nil, errors.New("samplecnn: features output not found")
	}
	l := c.input
	for i, ly := range c.layers {
		if i > 0 && ly.cin != c.layers[i-1].cout || i == 0 && ly.cin != 1 {
			return nil, errors.Newf("samplecnn: channel mismatch at layer %d", i)
		}
		l = ((l+2*ly.pad-ly.kw)/ly.stride + 1) / ly.pool
	}
	if l != 1 {
		return nil, errors.Newf("samplecnn: output length %d", l)
	}
	return c, nil
}

type Taps func(name string, rows int, data []float32)

const slack = 16

type scratch struct {
	in [][]float32
	y  []float32
}

var scratchPool sync.Pool

func grow(b []float32, n int) []float32 {
	if cap(b) < n {
		return make([]float32, n)
	}
	b = b[:n]
	clear(b)
	return b
}

func prepare(dst []float32, ly *convLayer, x []float32, l int) ([]float32, []int32, int) {
	lp := l + 2*ly.pad
	n := (lp-ly.kw)/ly.stride + 1
	k := ly.cin * ly.kw
	offs := make([]int32, k)
	if ly.stride == 1 {
		dst = grow(dst, ly.cin*lp+slack)
		for ci := 0; ci < ly.cin; ci++ {
			copy(dst[ci*lp+ly.pad:], x[ci*l:(ci+1)*l])
		}
		for kk := range offs {
			offs[kk] = int32((kk/ly.kw)*lp + kk%ly.kw)
		}
		return dst, offs, n
	}
	dst = grow(dst, k*n+slack)
	for ci := 0; ci < ly.cin; ci++ {
		src := x[ci*l : (ci+1)*l]
		for t := 0; t < ly.kw; t++ {
			row := dst[(ci*ly.kw+t)*n : (ci*ly.kw+t+1)*n]
			for j := range row {
				if p := j*ly.stride + t - ly.pad; p >= 0 && p < l {
					row[j] = src[p]
				}
			}
		}
	}
	for kk := range offs {
		offs[kk] = int32(kk * n)
	}
	return dst, offs, n
}

type task struct {
	ch             []int
	g              *gemm
	m0, m1, n0, n1 int
	wg             *sync.WaitGroup
}

func (c *CNN) Features(w []float32, taps Taps) ([]float32, error) {
	if len(w) == 0 || len(w)%c.input != 0 {
		return nil, errors.Newf("samplecnn: waveform length %d", len(w))
	}
	rows := len(w) / c.input
	last := c.layers[len(c.layers)-1]
	feat := make([]float32, rows*last.cout)
	workers := c.Workers
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	tch := make(chan task, 256)
	var pool sync.WaitGroup
	for i := 0; i < workers; i++ {
		pool.Go(func() {
			for t := range tch {
				t.g.compute(t.m0, t.m1, t.n0, t.n1, t.ch)
				t.wg.Done()
			}
		})
	}
	tapBuf := make([][][]float32, rows)
	var rg sync.WaitGroup
	for r := 0; r < rows; r++ {
		rg.Go(func() {
			var tb [][]float32
			if taps != nil {
				tb = make([][]float32, len(c.layers))
			}
			out := c.image(w[r*c.input:(r+1)*c.input], tch, workers, tb)
			copy(feat[r*last.cout:], out)
			tapBuf[r] = tb
		})
	}
	rg.Wait()
	close(tch)
	pool.Wait()
	if taps != nil {
		for i := range c.layers {
			var all []float32
			for r := 0; r < rows; r++ {
				all = append(all, tapBuf[r][i]...)
			}
			taps(c.layers[i].out, rows, all)
		}
	}
	return feat, nil
}

func (c *CNN) image(x []float32, tch chan<- task, workers int, taps [][]float32) []float32 {
	sc, _ := scratchPool.Get().(*scratch)
	if sc == nil {
		sc = &scratch{}
	}
	defer scratchPool.Put(sc)
	if len(sc.in) < len(c.layers) {
		sc.in = make([][]float32, len(c.layers))
	}
	l := len(x)
	cur := x
	for i := range c.layers {
		ly := &c.layers[i]
		var offs []int32
		var n int
		sc.in[i], offs, n = prepare(sc.in[i], ly, cur, l)
		k := ly.cin * ly.kw
		ranges := convRanges(ly.cout, n, k, ly.kw == 1 && ly.stride == 1 && ly.pad == 0, max(c.DOP, 1))
		sc.y = grow(sc.y, ly.cout*n)
		g := &gemm{b: ly.b, k: k, ldy: n, offs: offs, w: ly.w, x: sc.in[i], y: sc.y}
		const colTile = 256
		ncols := 0
		for _, r := range ranges {
			ncols += (r.n1 - r.n0 + colTile - 1) / colTile
		}
		rowBlock := ly.cout
		for rowBlock > 4 && ncols*(ly.cout/rowBlock) < 2*workers {
			rowBlock /= 2
		}
		var wg sync.WaitGroup
		for _, r := range ranges {
			for n0 := r.n0; n0 < r.n1; n0 += colTile {
				for m0 := 0; m0 < ly.cout; m0 += rowBlock {
					wg.Add(1)
					tch <- task{ch: r.chunks, g: g, m0: m0, m1: min(m0+rowBlock, ly.cout), n0: n0, n1: min(n0+colTile, r.n1), wg: &wg}
				}
			}
		}
		wg.Wait()
		lo := n / ly.pool
		out := make([]float32, ly.cout*lo)
		for m := 0; m < ly.cout; m++ {
			src := sc.y[m*n:]
			dst := out[m*lo : (m+1)*lo]
			for j := range dst {
				// ! MlasPool1DKernel<MLAS_MAXIMUM_POOLING>: m = lowest(); m = std::max(m, x), so a NaN
				// ! is skipped and an all-NaN window gives -FLT_MAX.
				v := float32(-math.MaxFloat32)
				for _, u := range src[j*ly.pool : (j+1)*ly.pool] {
					if v < u {
						v = u
					}
				}
				dst[j] = v
			}
		}
		if taps != nil {
			taps[i] = out
		}
		cur, l = out, lo
	}
	return cur
}

type gemm struct {
	b, w []float32
	k    int
	ldy  int
	offs []int32
	x    []float32
	y    []float32
}

// ! MLAS stores the first K chunk, adds each later one with one rounding (FMLA C, acc, 1.0), and
// ! MlasActivation adds the bias (one rounding) and applies Relu as FMAX(v, 0); Go's max has the
// ! same semantics (max(-0, +0) = +0, NaN propagates).
func finish(dst, src []float32, first, last bool, b float32) {
	switch {
	case first && last:
		for i, v := range src {
			dst[i] = max(v+b, 0)
		}
	case first:
		copy(dst, src)
	case last:
		for i, v := range src {
			v = dst[i] + v
			dst[i] = max(v+b, 0)
		}
	default:
		for i, v := range src {
			dst[i] = dst[i] + v
		}
	}
}

func (g *gemm) compute(m0, m1, n0, n1 int, chunks []int) {
	var acc [4 * 16]float32
	if maxOff := int(g.offs[len(g.offs)-1]); maxOff+n1-1+16 > len(g.x) && n1 > n0 {
		panic("cue model: input slack too small")
	}
	m := m0
	for ; m+4 <= m1; m += 4 {
		for n := n0; n < n1; n += 16 {
			cols := min(16, n1-n)
			for ci, ka := range chunks {
				kb := g.k
				if ci+1 < len(chunks) {
					kb = chunks[ci+1]
				}
				kern4x16(&acc, g.x[n:], g.offs[ka:kb], g.w[m*g.k+ka:], g.k)
				for r := 0; r < 4; r++ {
					o := (m+r)*g.ldy + n
					finish(g.y[o:o+cols], acc[r*16:r*16+cols], ci == 0, ci == len(chunks)-1, g.b[m+r])
				}
			}
		}
	}
	if m < m1 {
		g.scalar(m, m1, n0, n1, chunks)
	}
}

func (g *gemm) scalar(m0, m1, n0, n1 int, chunks []int) {
	for m := m0; m < m1; m++ {
		w := g.w[m*g.k : (m+1)*g.k]
		for n := n0; n < n1; n++ {
			var y float32
			for ci, ka := range chunks {
				kb := g.k
				if ci+1 < len(chunks) {
					kb = chunks[ci+1]
				}
				var a float32
				for kk := ka; kk < kb; kk++ {
					a = fma32(w[kk], g.x[n+int(g.offs[kk])], a)
				}
				d := []float32{y}
				finish(d, []float32{a}, ci == 0, ci == len(chunks)-1, g.b[m])
				y = d[0]
			}
			g.y[m*g.ldy+n] = y
		}
	}
}
