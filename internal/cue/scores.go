package cue

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
	"github.com/cockroachdb/errors"
)

const (
	chunk = 59049
	pad   = 178605
)

var halves = [3]int64{3 * chunk, 2 * chunk, chunk}

type Detail struct {
	Features  [][]float32
	Kinds     []int
	Positions []int64
	Width     int
	XGBIn     []float64
	XGBOut    []float32
}

// ! CBeatAnalyzeThread::analyze @0x100154194: fmadd((double)sr*0.001, ms, 0x1.8p52), then the low
// ! 32 bits sign-extended (round-half-even of the fused product).
func beatSamples(ms []int, sr int) []int64 {
	d8 := float64(float64(sr) * 0.001)
	out := make([]int64, len(ms))
	for i, t := range ms {
		v := fp.FMA(d8, float64(t), 6755399441055744.0)
		out[i] = int64(int32(uint32(math.Float64bits(v))))
	}
	return out
}

func positions(beats []int64, sr int, phrases []Phrase) (pos []int64, kinds []int, ok bool) {
	inv := float64(1.0 / float64(sr))
	at := map[int64]int{}
	for _, p := range phrases {
		if p.Beat < 1 || p.Beat > len(beats) {
			return nil, nil, false
		}
		x := float64(float64(beats[p.Beat-1])*22050.0) * inv
		// ! fcvtas (ties away) @0x101b64034; the decompiler shows a truncation.
		k := fp.Fcvtas64(x)
		if i, seen := at[k]; seen {
			kinds[i] = p.Kind
			continue
		}
		at[k] = len(pos)
		pos = append(pos, k)
		kinds = append(kinds, p.Kind)
	}
	return pos, kinds, true
}

func window(padded []float32, pos22 int64) []float32 {
	size := int64(len(padded))
	// ! float32 sum, as the app computes it.
	p := fp.Fcvtzs64(float64(float32(float32(pos22) + float32(178605.02))))
	for _, h := range halves {
		lo := max(p, h) - h
		hi := p + h
		if hi-lo == 2*h && hi < size {
			return padded[lo:hi]
		}
	}
	return nil
}

func pad22(pcm22 []float32) []float32 {
	out := make([]float32, len(pcm22)+2*pad)
	copy(out[pad:], pcm22)
	return out
}

// ! analyzer::CuePointPredictor::getScores @0x101b63c2c
func getScores(m Models, sr int, beats []int64, mood int, phrases []Phrase, pcm22 []float32, d *Detail) ([]float32, error) {
	if sr < 1 || len(beats) == 0 || len(phrases) == 0 || len(pcm22) == 0 || mood < 1 || mood > 3 {
		return nil, nil
	}
	pos, kinds, ok := positions(beats, sr, phrases)
	if !ok {
		return nil, nil
	}
	padded := pad22(pcm22)
	var flat []float64
	width := 0
	for i, p := range pos {
		w := window(padded, p)
		var f []float32
		if len(w) > 0 {
			var err error
			if f, err = m.Features(w); err != nil {
				return nil, errors.Wrap(err, "cue")
			}
		}
		row := make([]float64, 0, 13+len(f))
		if kinds[i] >= 1 && kinds[i] <= 10 {
			for j := 1; j <= 10; j++ {
				row = append(row, b2f(j == kinds[i]))
			}
		}
		for j := 1; j <= 3; j++ {
			row = append(row, b2f(j == mood))
		}
		for _, v := range f {
			row = append(row, float64(v))
		}
		flat = append(flat, row...)
		width = len(row)
		if d != nil {
			d.Features = append(d.Features, f)
		}
	}
	n := len(pos)
	if len(flat) < n*width {
		return nil, errors.New("cue: row-length mismatch larger than buffer")
	}
	x := flat[:n*width]
	y, err := m.XGB(x, n, width)
	if err != nil {
		return nil, errors.Wrap(err, "cue")
	}
	if d != nil {
		d.Positions, d.Kinds, d.XGBIn, d.Width, d.XGBOut = pos, kinds, x, width, append([]float32(nil), y...)
	}
	if len(y) == 0 {
		return y, nil
	}
	mn := y[0]
	for _, v := range y[1:] {
		mn = fp.Fminnm32(v, mn)
	}
	out := make([]float32, len(y))
	for i, v := range y {
		out[i] = v - mn
	}
	return out, nil
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
