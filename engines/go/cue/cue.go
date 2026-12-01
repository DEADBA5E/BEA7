package cue

import "github.com/cockroachdb/errors"

type Models interface {
	Features(w []float32) ([]float32, error)
	XGB(x []float64, n, width int) ([]float32, error)
}

type Phrase struct{ Beat, Kind int }

type BeatRef struct{ Ms, Num int }

type Input struct {
	Grid     []BeatRef
	KBase    int
	L, R     []float32
	Mood     int
	Path     string
	Personal map[int]float32
	Phrases  []Phrase
	SR       int
}

type Result struct {
	Beats  []int64
	Detail Detail
	PCM22  []float32
	Pairs  []Pair
	Rows   []Row
	Scores []float32
	Total  []Pair
}

func Analyze(m Models, in Input) (*Result, error) {
	r := &Result{}
	r.PCM22, _ = resample22k(in.L, in.R, in.SR)
	ms := make([]int, len(in.Grid))
	for i, b := range in.Grid {
		ms[i] = b.Ms
	}
	r.Beats = beatSamples(ms, in.SR)
	var err error
	r.Scores, err = getScores(m, in.SR, r.Beats, in.Mood, in.Phrases, r.PCM22, &r.Detail)
	if err != nil {
		return nil, err
	}
	pb := make([]int, len(in.Phrases))
	for i, p := range in.Phrases {
		pb[i] = p.Beat
	}
	r.Pairs = candidatePairs(pb, r.Scores)
	r.Total = totalScores(r.Pairs, in.Personal)
	created := intelligentCues(in.Grid, r.Total, in.KBase)
	var mf *Mpeg
	if IsMP3(in.Path) {
		if mf, err = ScanMpegFile(in.Path); err != nil {
			return nil, errors.Wrap(err, "cue")
		}
	}
	vbr := mf != nil && mf.OK && mf.VBR
	for _, c := range created {
		ab := 0
		if vbr {
			ab = mf.InMpegAbs(c.ms)
		}
		r.Rows = append(r.Rows, cueRow(c.kind, c.ms, vbr, ab))
	}
	return r, nil
}
