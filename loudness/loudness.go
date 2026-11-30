package loudness

import "github.com/cockroachdb/errors"

var ErrNotImplemented = errors.New("loudness: not implemented")

type Result struct {
	AutoGainDB float64
	Gain       float32
	LUFS       float64
	Peak       float32
	SamplePeak float64
}

func Analyze(L, R []float32, sr int) (*Result, error) {
	return nil, ErrNotImplemented
}
