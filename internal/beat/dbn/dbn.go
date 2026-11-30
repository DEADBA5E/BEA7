package dbn

import (
	"math"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/internal/assets"
	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

// ! madmom::analyze @0x10232a1a0 hard-codes the tracker's parameters at every call site.
const (
	BeatsPerBar       = 4
	FPS               = 100.0
	MaxBPM            = 180.0
	MinBPM            = 70.0
	NumTempi          = 60
	ObservationLambda = 16
)

// ! 0.05f
var Threshold = math.Float32frombits(0x3d4ccccd)

type Beat struct {
	Num  int32
	Time float32
}

type Model struct {
	logInit   float64
	logTP     []float64
	nMulti    int
	omPtr     []uint32
	pointers  []uint32
	positions []float64
	slot      []int32
	states    []uint32
}

func barStateSpace() []float64 {
	minIv := float64(60.0*FPS) / MaxBPM
	maxIv := float64(60.0*FPS) / MinBPM
	// ! nc::round is frinti: ties to even.
	lo, hi := int(fp.Frintn(minIv)), int(fp.Frintn(maxIv))
	if NumTempi < hi-lo+1 {
		panic("dbn: log-spaced tempo branch not implemented (unreachable with app parameters)")
	}
	var beat []float64
	for iv := lo; iv <= hi; iv++ {
		inv := 1.0 / float64(iv)
		for k := 0; k < iv; k++ {
			beat = append(beat, float64(float64(k)*inv))
		}
	}
	pos := make([]float64, 0, BeatsPerBar*len(beat))
	for b := 0; b < BeatsPerBar; b++ {
		for _, p := range beat {
			pos = append(pos, p+float64(b))
		}
	}
	return pos
}

// ! Apple libm log on the fixed inputs (the tables pinned by assets.TablesDigest and the initial
// ! probability); TestFixedLogsMatchApple proves it on every one.
func logFixed(x float64) float64 {
	if r, ok := logExceptions[math.Float64bits(x)]; ok {
		return math.Float64frombits(r)
	}
	return fp.LogFixed(x)
}

func initialProb(n int) float64 { return float64(1.0 * float64(1.0/float64(n))) }

func New(t *assets.Tables) (*Model, error) {
	if err := t.Check(); err != nil {
		return nil, err
	}
	pos := barStateSpace()
	ns := len(t.Pointers) - 1
	if ns != len(pos) {
		return nil, errors.Newf("dbn: transition table has %d states, state space %d", ns, len(pos))
	}
	m := &Model{pointers: t.Pointers, positions: pos, states: t.States}
	const border = 1.0 / float64(ObservationLambda)
	m.omPtr = make([]uint32, ns)
	for i, p := range pos {
		if math.Mod(p, 1.0) < border {
			m.omPtr[i] = 1
		}
		if p < border {
			m.omPtr[i] = 2
		}
	}
	m.logTP = make([]float64, len(t.Probabilities))
	for i, p := range t.Probabilities {
		m.logTP[i] = logFixed(p)
	}
	m.logInit = logFixed(initialProb(ns))
	m.slot = make([]int32, ns)
	for s := 0; s < ns; s++ {
		switch c := t.Pointers[s+1] - t.Pointers[s]; {
		case c == 0:
			return nil, errors.Newf("dbn: state %d without predecessor", s)
		case c == 1:
			m.slot[s] = -1
		case c > math.MaxUint16:
			return nil, errors.Newf("dbn: state %d has %d predecessors", s, c)
		default:
			m.slot[s] = int32(m.nMulti)
			m.nMulti++
		}
	}
	return m, nil
}

// ! ObservationModel::log_densities @0x102339470; the app multiplies by the reciprocal.
func logDensities(a []float32) []float32 {
	n := len(a) / 2
	out := make([]float32, 3*n)
	inv := float32(1) / (float32(ObservationLambda) - float32(1))
	for i := 0; i < n; i++ {
		b, d := a[2*i], a[2*i+1]
		s := b + d
		c0 := float32((float32(1) - s) * inv)
		out[3*i] = fp.Logf(c0)
		out[3*i+1] = fp.Logf(b)
		out[3*i+2] = fp.Logf(d)
	}
	return out
}

// ! HiddenMarkovModel::viterbi @0x1023257d8: (prev + density) + log_tp, first maximum wins.
func (m *Model) viterbi(dens []float32) ([]uint32, float64) {
	ns := len(m.pointers) - 1
	nf := len(dens) / 3
	prev := make([]float64, ns)
	cur := make([]float64, ns)
	for i := range prev {
		prev[i] = m.logInit
	}
	bt := make([]uint16, nf*m.nMulti)
	st, ptr, ltp, om := m.states, m.pointers, m.logTP, m.omPtr
	negInf := math.Inf(-1)
	for f := 0; f < nf; f++ {
		row := dens[3*f : 3*f+3]
		btf := bt[f*m.nMulti : (f+1)*m.nMulti]
		for s := 0; s < ns; s++ {
			d := float64(row[om[s]])
			lo, hi := ptr[s], ptr[s+1]
			best := (prev[st[lo]] + d) + ltp[lo]
			if best != best {
				best = negInf
			}
			if sl := m.slot[s]; sl >= 0 {
				bi := lo
				for p := lo + 1; p < hi; p++ {
					c := (prev[st[p]] + d) + ltp[p]
					if c > best {
						best, bi = c, p
					}
				}
				btf[sl] = uint16(bi - lo)
			}
			cur[s] = best
		}
		prev, cur = cur, prev
	}
	state := 0
	for s := 1; s < ns; s++ {
		if prev[s] > prev[state] {
			state = s
		}
	}
	logp := prev[state]
	path := make([]uint32, nf)
	for f := nf - 1; f >= 0; f-- {
		path[f] = uint32(state)
		p := ptr[state]
		if sl := m.slot[state]; sl >= 0 {
			p += uint32(bt[f*m.nMulti+int(sl)])
		}
		state = int(st[p])
	}
	return path, logp
}

// ! threshold_activations<float> @0x102325114.
func thresholdActivations(a []float32, thr float32) ([]float32, int) {
	n := len(a) / 2
	minRow, maxRow, nonzeroIdx := -1, -1, false
	for i := 0; i < n; i++ {
		if a[2*i] >= thr || a[2*i+1] >= thr {
			if minRow < 0 {
				minRow = i
			}
			maxRow = i
			if i != 0 {
				nonzeroIdx = true
			}
		}
	}
	// ! numpy idx.any() is false when the only hits are in row 0; the app then uses zeros_like.
	if nonzeroIdx {
		first := max(0, minRow)
		last := min(n, maxRow+1)
		return a[2*first : 2*last], first
	}
	return make([]float32, len(a)), 0
}

func anyNonzero(a []float32) bool {
	for _, v := range a {
		if v != 0 {
			return true
		}
	}
	return false
}

func argmaxF32(a []float32) int {
	b := 0
	if a[0] != a[0] {
		return 0
	}
	for i := 1; i < len(a); i++ {
		if a[i] != a[i] {
			return i
		}
		if a[i] > a[b] {
			b = i
		}
	}
	return b
}

// ! madmom::downbeat_tracking @0x102322f80 with correct=true.
func (m *Model) Track(acts []float32) ([]Beat, []int) {
	a, first := acts, 0
	if Threshold != 0 {
		a, first = thresholdActivations(acts, Threshold)
	}
	if !anyNonzero(a) {
		return nil, nil
	}
	path, _ := m.viterbi(logDensities(a))
	if len(path) == 0 {
		return nil, nil
	}
	inRange := func(f int) bool { return m.omPtr[path[f]] >= 1 }
	var idx []int
	anyIn := inRange(0)
	for f := 1; f < len(path); f++ {
		if inRange(f) != inRange(f-1) {
			idx = append(idx, f)
		}
		anyIn = anyIn || inRange(f)
	}
	// ! len(idx) == 0 is an early exit only the app has.
	if !anyIn || len(idx) == 0 {
		return nil, nil
	}
	if inRange(0) {
		idx = append([]int{0}, idx...)
	}
	if inRange(len(path) - 1) {
		idx = append(idx, len(path))
	}
	beats := make([]Beat, 0, len(idx)/2)
	frames := make([]int, 0, len(idx)/2)
	for k := 0; k+1 < len(idx); k += 2 {
		left, right := idx[k], idx[k+1]
		peak := argmaxF32(a[2*left:2*right])/2 + left
		frame := peak + first
		num := int32(m.positions[path[peak]]) + 1
		// ! The app multiplies by the reciprocal of the frame rate.
		t := float64(frame) * (1.0 / FPS)
		beats = append(beats, Beat{Num: int32(float32(float64(num))), Time: float32(t)})
		frames = append(frames, frame)
	}
	return beats, frames
}
