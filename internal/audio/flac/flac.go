package flac

import (
	"io"
	"math"

	"github.com/cockroachdb/errors"
	mflac "github.com/mewkiz/flac"
)

func DecodeFile(path string) (l, r []float32, rate int, err error) {
	s, err := mflac.ParseFile(path)
	if err != nil {
		return nil, nil, 0, errors.Wrapf(err, "flac: %s", path)
	}
	defer s.Close()
	l, r, rate, err = decode(s)
	return l, r, rate, errors.Wrapf(err, "flac: %s", path)
}

func Decode(rd io.Reader) (l, r []float32, rate int, err error) {
	s, err := mflac.New(rd)
	if err != nil {
		return nil, nil, 0, errors.Wrap(err, "flac")
	}
	l, r, rate, err = decode(s)
	return l, r, rate, errors.Wrap(err, "flac")
}

func decode(s *mflac.Stream) (l, r []float32, rate int, err error) {
	info := s.Info
	ch := int(info.NChannels)
	if ch < 1 || ch > 2 {
		return nil, nil, 0, errors.Newf("%d channels not supported", ch)
	}
	total := int(info.NSamples)
	if total <= 0 {
		return nil, nil, 0, errors.New("unknown length (total_samples = 0)")
	}
	// ! An exact power of two: 1.0f / (float)ldexp(1.0, bits-1), FileReadFlac::analyze @0x102838594.
	scale := 1 / float32(math.Ldexp(1, int(info.BitsPerSample)-1))
	l, r = make([]float32, total), make([]float32, total)
	pos := 0
	for pos < total {
		f, err := s.ParseNext()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, 0, err
		}
		a, b := f.Subframes[0].Samples, f.Subframes[len(f.Subframes)-1].Samples
		for i := 0; i < len(a) && pos < total; i++ {
			l[pos] = float32(a[i]) * scale
			r[pos] = float32(b[i]) * scale
			pos++
		}
	}
	return l, r, int(info.SampleRate), nil
}
