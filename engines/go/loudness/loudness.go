package loudness

import (
	"math"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/fp"
)

var (
	ErrEmpty      = errors.New("loudness: no audio")
	ErrSampleRate = errors.New("loudness: unsupported sample rate: rekordbox analyzes only 44100 and 48000 Hz")
)

type Result struct {
	AutoGainDB float64
	Gain       float32
	LUFS       float64
	Peak       float32
	SamplePeak float64
}

const (
	maxStride  = 16
	targetLUFS = -10.0
)

// ! Analyze runs CBeatAnalyzeThread::analyze's loudness path on the fed int16-valued PCM: every
// ! stride-th block of 2*sr frames goes to LoudnessAnalyzer (libebur128, modes I and SAMPLE_PEAK).
// ! A nil or empty R is a mono track, fed as L on both channels.
func Analyze(L, R []float32, sr int) (*Result, error) {
	if len(R) == 0 {
		R = L
	}
	if len(R) != len(L) {
		return nil, errors.Newf("loudness: channel lengths %d and %d differ", len(L), len(R))
	}
	m, err := newMeter(sr)
	if err != nil {
		return nil, err
	}
	stride := Stride(len(L), sr)
	block := 2 * sr
	var peak float32
	fed := 0
	for b, pos := 0, 0; pos < len(L); b++ {
		n := min(block, len(L)-pos)
		if b%stride == 0 {
			l, r := L[pos:pos+n], R[pos:pos+n]
			m.add(l, r)
			peak = max(peak, absMax(l), absMax(r))
			fed++
		}
		pos += n
	}
	if fed == 0 {
		return nil, ErrEmpty
	}
	res := &Result{LUFS: m.loudness(), SamplePeak: float64(peak) / 32768}
	res.AutoGainDB = targetLUFS - res.LUFS
	res.Gain = f32FTZ(fp.Exp10(float64(res.AutoGainDB * 0.05)))
	res.Peak = float32(res.SamplePeak)
	return res, nil
}

// ! Stride is analyze's loudness decimation: min(total/sr/30 + 1, 16) in uint32 arithmetic.
func Stride(total, sr int) int {
	return int(min(uint32(total)/uint32(sr)/30+1, maxStride))
}

func absMax(x []float32) float32 {
	var m float32
	for _, v := range x {
		m = max(m, float32(math.Abs(float64(v))))
	}
	return m
}

func f32FTZ(x float64) float32 {
	f := float32(x)
	if math.Abs(float64(f)) < 0x1p-126 {
		return float32(math.Copysign(0, x))
	}
	return f
}
