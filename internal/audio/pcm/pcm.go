package pcm

import (
	"path/filepath"
	"strings"

	"github.com/cockroachdb/errors"
	mflac "github.com/mewkiz/flac"

	"github.com/DEADBA5E/DEADBEA7/internal/audio/flac"
	"github.com/DEADBA5E/DEADBEA7/internal/audio/mp3"
	"github.com/DEADBA5E/DEADBEA7/internal/audio/mpg123"
	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

type PCM struct {
	Channels int
	Data     []int16
	Length   int
	SR       int
}

// ! PcmReaderTemplate<Float2>::getStreamAt @102877c80 and CBeatAnalyzeThread::getStreamAt @1001570b4:
// ! *32768, clamp, truncate; NaN clamps to -32768.
func Sample(x float32) int16 {
	v := float32(x * 32768.0)
	switch {
	case v != v:
		return -32768
	case v > 32767.0:
		return 32767
	case v < -32768.0:
		return -32768
	}
	return int16(fp.Fcvtzs32(float64(v)))
}

func Int16(x []float32) []int16 {
	out := make([]int16, len(x))
	for i, v := range x {
		out[i] = Sample(v)
	}
	return out
}

func Interleave(L, R []float32) []int16 {
	out := make([]int16, 2*len(L))
	for i := range L {
		out[2*i], out[2*i+1] = Sample(L[i]), Sample(R[i])
	}
	return out
}

func FromFloat(L, R []float32, channels, sr int) *PCM {
	p := &PCM{Channels: channels, Length: len(L), SR: sr}
	if channels == 2 {
		p.Data = Interleave(L, R)
	} else {
		p.Data = Int16(L)
	}
	return p
}

func DecodeFile(path string) (*PCM, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3":
		d, err := mp3.DecodeFile(path, mpg123.Open)
		if err != nil {
			return nil, err
		}
		return FromFloat(d.L, d.R, d.Info.Channels, d.Info.SampleRate), nil
	case ".flac":
		s, err := mflac.Open(path)
		if err != nil {
			return nil, errors.Wrapf(err, "flac: %s", path)
		}
		ch := int(s.Info.NChannels)
		if err := s.Close(); err != nil {
			return nil, errors.Wrapf(err, "flac: %s", path)
		}
		L, R, sr, err := flac.DecodeFile(path)
		if err != nil {
			return nil, err
		}
		return FromFloat(L, R, ch, sr), nil
	}
	return nil, errors.Newf("%s: unsupported format", path)
}
