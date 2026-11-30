package beatnet

import (
	_ "embed"
	"fmt"
	"io/fs"
	"math"
	"path"
	"regexp"
	"runtime"
	"strconv"
	"sync"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

type Model struct {
	// ! TF's intra-op thread count (the app: hardware_concurrency). It changes the result only
	// ! through Eigen's contraction planning, never through GOMAXPROCS. doc/spec/12-model-numerics.md §6.
	Threads int

	bands [3]int
	dbias [3]float32
	dense []sparseRow
	fb    [3][]sparseRow
	fft   [3]*rfftPlan
	lstm  [3][2]lstmDir
	win   [3][]float32
}

type lstmDir struct {
	b          []float32
	k          int
	pf, pi, po []float32
	u          []float32
	w          []float32
}

const (
	// ! hardware_concurrency of the 12-core Mac that produced the app's activations.
	DefaultThreads = 12
	gates          = 4 * units
	hop            = 441
	nClasses       = 3
	nFeat          = 314
	units          = 25
)

//go:embed data/hann_windows.bin
var hannRaw []byte

// ! grappler's truediv_recip: the reciprocal is an exact float division.
var recipLn10 = float32(1) / float32(2.3025851249694824)

func Load(fsys fs.FS, dir string) (*Model, error) {
	vars, err := readBundle(fsys, path.Join(dir, "variables", "variables"))
	if err != nil {
		return nil, err
	}
	fbs, err := readFilterbanks(fsys, dir)
	if err != nil {
		return nil, err
	}
	re := regexp.MustCompile(`variables/(\d+)/\.ATTRIBUTES/VARIABLE_VALUE$`)
	byIdx := map[int]tensor{}
	for k, t := range vars {
		if m := re.FindStringSubmatch(k); m != nil {
			i, _ := strconv.Atoi(m[1])
			if _, dup := byIdx[i]; dup {
				return nil, errors.Newf("beatnet: duplicate variable %d", i)
			}
			byIdx[i] = t
		}
	}
	if len(byIdx) != 38 {
		return nil, errors.Newf("beatnet: %d model variables, want 38", len(byIdx))
	}
	get := func(i int, shape ...int) ([]float32, error) {
		t, ok := byIdx[i]
		if !ok || fmt.Sprint(t.shape) != fmt.Sprint(shape) {
			return nil, errors.Newf("beatnet: variable %d has shape %v, want %v", i, t.shape, shape)
		}
		d := make([]float32, len(t.data))
		for j, v := range t.data {
			// ! FPCR.FZ: every use of a weight reads it flushed.
			d[j] = ftz(v)
		}
		return d, nil
	}
	m := &Model{}
	for s := 0; s < 3; s++ {
		n := 1024 << s
		m.fft[s] = newRFFT(n)
		off := (1024*(1<<s) - 1024) * 4
		m.win[s] = f32s(hannRaw[off : off+4*n])
		fb := fbs[s]
		m.bands[s] = fb.shape[1]
		m.fb[s] = sparseRows(fb.data, fb.shape[0], fb.shape[1], false)
	}
	if m.bands[0]+m.bands[1]+m.bands[2] != nFeat/2 {
		return nil, errors.Newf("beatnet: filterbank bands %v do not give %d features", m.bands, nFeat)
	}
	for l := 0; l < 3; l++ {
		k := 50
		if l == 0 {
			k = nFeat
		}
		for d := 0; d < 2; d++ {
			base := 12*l + 6*d
			var ld lstmDir
			ld.k = k
			if ld.w, err = get(base, k, gates); err != nil {
				return nil, err
			}
			if ld.u, err = get(base+1, units, gates); err != nil {
				return nil, err
			}
			if ld.b, err = get(base+2, gates); err != nil {
				return nil, err
			}
			if ld.pi, err = get(base+3, units); err != nil {
				return nil, err
			}
			if ld.pf, err = get(base+4, units); err != nil {
				return nil, err
			}
			if ld.po, err = get(base+5, units); err != nil {
				return nil, err
			}
			m.lstm[l][d] = ld
		}
	}
	dw, err := get(36, 2*units, nClasses)
	if err != nil {
		return nil, err
	}
	db, err := get(37, nClasses)
	if err != nil {
		return nil, err
	}
	m.dense = sparseRows(dw, 2*units, nClasses, true)
	copy(m.dbias[:], db)
	return m, nil
}

func (m *Model) threads() int {
	if m.Threads > 0 {
		return m.Threads
	}
	return DefaultThreads
}

func (m *Model) Run(x []float32) ([]float32, error) { return m.run(x, nil) }

var ErrTooShort = errors.New("beatnet: input shorter than one hop (441 samples): TF fails on 1-frame inputs")

type Trace struct {
	Abs     [3][]float32
	BiLSTM  [3][]float32
	Dense   []float32
	FB      [3][]float32
	Feat    []float32
	Out     []float32
	RFFT    [3][]float32
	Softmax []float32
	Spec    [3][]float32
}

func (m *Model) RunTrace(x []float32) (*Trace, error) {
	tr := &Trace{}
	_, err := m.run(x, tr)
	return tr, err
}

func (m *Model) run(x []float32, tr *Trace) ([]float32, error) {
	feat, err := m.features(x, tr)
	if err != nil {
		return nil, err
	}
	T := len(feat) / nFeat
	h, k := feat, nFeat
	for l := 0; l < 3; l++ {
		h = m.bilstm(l, h, T, k)
		k = 2 * units
		if tr != nil {
			tr.BiLSTM[l] = h
		}
	}
	out, err := m.denseSoftmax(h, T, tr)
	if tr != nil {
		tr.Out = out
	}
	return out, err
}

func (m *Model) features(x []float32, tr *Trace) ([]float32, error) {
	T := len(x)/hop + 1
	if T < 2 {
		return nil, ErrTooShort
	}
	feat := make([]float32, T*nFeat)
	col := 0
	for s := 0; s < 3; s++ {
		spec, err := m.spectrum(s, x, T, tr)
		if err != nil {
			return nil, err
		}
		nb := m.bands[s]
		lag := 1
		if s == 2 {
			lag = 2
		}
		for t := 0; t < T; t++ {
			row := feat[t*nFeat:]
			for b := 0; b < nb; b++ {
				v := spec[t*nb+b]
				row[col+b] = v
				d := float32(0)
				if t >= lag {
					d = subz(v, spec[(t-lag)*nb+b])
				} else {
					// ! tf_spec_diff pads with a Fill(inf) row: -inf, or NaN for inf input.
					d = v - float32(math.Inf(1))
				}
				if d < 0 || math.IsInf(float64(d), 1) {
					d = 0
				}
				row[col+nb+b] = d
			}
		}
		col += 2 * nb
	}
	if tr != nil {
		tr.Feat = feat
	}
	return feat, nil
}

func (m *Model) spectrum(s int, x []float32, T int, tr *Trace) ([]float32, error) {
	n := 1024 << s
	pad := n / 2
	nb := m.bands[s]
	plan, err := planContraction(nb, T, n/2, m.threads())
	if err != nil {
		return nil, err
	}
	out := make([]float32, T*nb)
	if tr != nil {
		tr.RFFT[s] = make([]float32, T*(n+2))
		tr.Abs[s] = make([]float32, T*n/2)
	}
	parallel(T, func(t0, t1 int) {
		fr := make([]float32, n)
		buf := make([]float32, n)
		mag := make([]float32, n/2)
		rows := m.fb[s]
		var dense []sparseRow
		for t := t0; t < t1; t++ {
			start := t*hop - pad
			for i := 0; i < n; i++ {
				var v float32
				if j := start + i; j >= 0 && j < len(x) {
					v = x[j]
				}
				fr[i] = mulz(ftz(v), m.win[s][i])
			}
			r := m.fft[s].forward(fr, buf)
			mag[0] = hypotz(r[0], 0)
			finite := !isNonFinite(mag[0])
			for b := 1; b < n/2; b++ {
				mag[b] = hypotz(r[2*b-1], r[2*b])
				if isNonFinite(mag[b]) {
					finite = false
				}
			}
			if tr != nil {
				c := tr.RFFT[s][t*(n+2):]
				c[0] = r[0]
				for b := 1; b < n/2; b++ {
					c[2*b], c[2*b+1] = r[2*b-1], r[2*b]
				}
				c[n] = r[n-1]
				copy(tr.Abs[s][t*n/2:], mag)
			}
			// ! Skipping zero weights would hide Inf*0 = NaN.
			if !finite {
				if dense == nil {
					dense = denseRows(rows, n/2)
				}
				plan.contractCol(dense, mag, t, out[t*nb:(t+1)*nb])
			} else {
				plan.contractCol(rows, mag, t, out[t*nb:(t+1)*nb])
			}
		}
	})
	if tr != nil {
		tr.FB[s] = append([]float32(nil), out...)
	}
	for i := range out {
		out[i] = addz(mulz(out[i], 1), 1)
	}
	cwise(out, out, plogf, slogf)
	for i := range out {
		out[i] = mulz(out[i], recipLn10)
	}
	if tr != nil {
		tr.Spec[s] = out
	}
	return out, nil
}

func hypotz(re, im float32) float32 { return fp.Hypotf(re, im) }

func isNonFinite(v float32) bool { return math.IsInf(float64(v), 0) || v != v }

func denseRows(rows []sparseRow, k int) []sparseRow {
	out := make([]sparseRow, len(rows))
	for i, r := range rows {
		w := make([]float32, k)
		for t, kk := range r.ks {
			w[kk] = r.ws[t]
		}
		for kk := 0; kk < k; kk++ {
			out[i].ks = append(out[i].ks, int32(kk))
			out[i].ws = append(out[i].ws, w[kk])
		}
	}
	return out
}

func (m *Model) bilstm(l int, x []float32, T, k int) []float32 {
	out := make([]float32, T*2*units)
	var wg sync.WaitGroup
	for d := 0; d < 2; d++ {
		wg.Add(1)
		go func(d int) {
			defer wg.Done()
			ld := &m.lstm[l][d]
			xp := make([]float32, T*gates)
			parallel(T, func(t0, t1 int) {
				for t := t0; t < t1; t++ {
					gemvColMajor(ld.w, x[t*k:(t+1)*k], xp[t*gates:(t+1)*gates])
				}
			})
			h := make([]float32, units)
			c := make([]float32, units)
			z := make([]float32, gates)
			hp := make([]float32, gates)
			tmp := make([]float32, units)
			ig := make([]float32, units)
			fg := make([]float32, units)
			og := make([]float32, units)
			gg := make([]float32, units)
			for step := 0; step < T; step++ {
				t := step
				if d == 1 {
					t = T - 1 - step
				}
				gemvColMajor(ld.u, h, hp)
				xpt := xp[t*gates:]
				for j := 0; j < gates; j++ {
					z[j] = addz(addz(xpt[j], hp[j]), ld.b[j])
				}
				for j := 0; j < units; j++ {
					tmp[j] = addz(z[j], mulz(ld.pi[j], c[j]))
				}
				cwise(ig, tmp, psigmoidf, ssigmoidf)
				for j := 0; j < units; j++ {
					tmp[j] = addz(z[units+j], mulz(ld.pf[j], c[j]))
				}
				cwise(fg, tmp, psigmoidf, ssigmoidf)
				cwise(gg, z[2*units:3*units], ptanhf, stanhf)
				for j := 0; j < units; j++ {
					c[j] = addz(mulz(fg[j], c[j]), mulz(ig[j], gg[j]))
				}
				for j := 0; j < units; j++ {
					tmp[j] = addz(z[3*units+j], mulz(ld.po[j], c[j]))
				}
				cwise(og, tmp, psigmoidf, ssigmoidf)
				cwise(tmp, c, ptanhf, stanhf)
				o := out[t*2*units+d*units:]
				for j := 0; j < units; j++ {
					h[j] = mulz(og[j], tmp[j])
					o[j] = h[j]
				}
			}
		}(d)
	}
	wg.Wait()
	return out
}

// ! Eigen general_matrix_vector_product<ColMajor> over W^T: columns in blocks of 16 when
// ! len(x) >= 128, a fused chain per block, then res += chain.
func gemvColMajor(w, x, res []float32) {
	k := len(x)
	n := len(res)
	bc := k
	if k >= 128 {
		bc = 16
	}
	for i := range res {
		res[i] = 0
	}
	for j0 := 0; j0 < k; j0 += bc {
		j1 := min(j0+bc, k)
		for i := 0; i < n; i++ {
			var c float32
			for j := j0; j < j1; j++ {
				c = fmaz(w[j*n+i], x[j], c)
			}
			res[i] = addz(res[i], c)
		}
	}
}

func (m *Model) denseSoftmax(x []float32, T int, tr *Trace) ([]float32, error) {
	plan, err := planContraction(nClasses, T, 2*units, m.threads())
	if err != nil {
		return nil, err
	}
	logits := make([]float32, T*nClasses)
	parallel(T, func(t0, t1 int) {
		for t := t0; t < t1; t++ {
			o := logits[t*nClasses : (t+1)*nClasses]
			plan.contractCol(m.dense, x[t*2*units:(t+1)*2*units], t, o)
			for c := range o {
				o[c] = addz(o[c], m.dbias[c])
			}
		}
	})
	if tr != nil {
		tr.Dense = logits
	}
	return softmax(logits, T, tr), nil
}

// ! Rows per block of Eigen's tiled executor for exp(logits - max); each block's last size%4
// ! coefficients take the scalar exp.
const softmaxExpBlockRows = 1317

func softmax(logits []float32, T int, tr *Trace) []float32 {
	n := T * nClasses
	e := make([]float32, n)
	for blk := 0; blk*softmaxExpBlockRows < T; blk++ {
		r0 := blk * softmaxExpBlockRows
		r1 := min(T, r0+softmaxExpBlockRows)
		i0, i1 := r0*nClasses, r1*nClasses
		size := i1 - i0
		for i := i0; i < i1; i++ {
			row := logits[(i/nClasses)*nClasses:]
			mx := row[0]
			for c := 1; c < nClasses; c++ {
				if row[c] > mx {
					mx = row[c]
				}
			}
			s := subz(logits[i], mx)
			if i-i0 >= size-size%4 {
				e[i] = sexpf(s)
			} else {
				e[i] = pexpf(s)
			}
		}
	}
	inv := make([]float32, T)
	for t := 0; t < T; t++ {
		var s float32
		for c := 0; c < nClasses; c++ {
			s = addz(s, e[t*nClasses+c])
		}
		inv[t] = s
	}
	cwise(inv, inv, precip, func(a float32) float32 { return divz(1, a) })
	out := make([]float32, 2*T)
	if tr != nil {
		tr.Softmax = make([]float32, T*nClasses)
	}
	for t := 0; t < T; t++ {
		for c := 0; c < nClasses; c++ {
			v := mulz(e[t*nClasses+c], inv[t])
			if c > 0 {
				out[2*t+c-1] = v
			}
			if tr != nil {
				tr.Softmax[t*nClasses+c] = v
			}
		}
	}
	return out
}

func parallel(n int, f func(i0, i1 int)) {
	w := runtime.GOMAXPROCS(0)
	if w > n {
		w = n
	}
	if w <= 1 {
		f(0, n)
		return
	}
	var wg sync.WaitGroup
	chunk := (n + w - 1) / w
	for i0 := 0; i0 < n; i0 += chunk {
		wg.Add(1)
		go func(i0 int) {
			defer wg.Done()
			f(i0, min(n, i0+chunk))
		}(i0)
	}
	wg.Wait()
}
