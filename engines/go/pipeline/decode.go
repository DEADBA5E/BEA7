package pipeline

import (
	"path/filepath"
	"strings"
	"sync"

	"github.com/cockroachdb/errors"
	mflac "github.com/mewkiz/flac"

	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/flac"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/m4a"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/mp3"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/mpg123"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/resample"
	"github.com/DEADBA5E/DEADBEA7/engines/go/cue"
)

var ErrFormat = errors.New("pipeline: unsupported format (MP3, FLAC, M4A/MP4)")

type PCM struct {
	Channels int
	L, R     []float32
	SR       int
}

type Decoded struct {
	Legacy   PCM
	ML       PCM
	ReaderSR int

	fedL, fedR []float32
	fedOnce    sync.Once
}

func (d *Decoded) Fed() (L, R []float32) {
	d.fedOnce.Do(func() { d.fedL, d.fedR = cue.Fed(d.Legacy.L), cue.Fed(d.Legacy.R) })
	return d.fedL, d.fedR
}

// ! The two readers of one analysis (doc/spec/13-aac.md §6): Legacy is CBeatAnalyzeThread's
// ! (legacy beat feed, key, phrase, cue), ML is madmom::analyze's. They differ only when the file's
// ! nominal rate is 44.1/48 kHz but the reader runs at another rate (HE-AAC).
func Decode(path string, be m4a.Backend) (*Decoded, error) {
	L, R, ch, sr, fileSR, err := decodeFile(path, be)
	if err != nil {
		return nil, err
	}
	t := resample.DecodeRate(fileSR)
	ml := PCM{Channels: ch, L: L, R: R, SR: sr}
	if t != sr {
		if ml.L, ml.R, err = resample.Track(L, R, sr, t); err != nil {
			return nil, errors.Wrapf(err, "pipeline: %s", path)
		}
		ml.SR = t
	}
	leg, readerSR := ml, ml.SR
	if fileSR == 44100 || fileSR == 48000 {
		leg, readerSR = PCM{Channels: ch, L: L, R: R, SR: fileSR}, sr
	}
	return &Decoded{Legacy: leg, ML: ml, ReaderSR: readerSR}, nil
}

func decodeFile(path string, be m4a.Backend) (L, R []float32, channels, sr, fileSR int, err error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3":
		d, err := mp3.DecodeFile(path, mpg123.Open)
		if err != nil {
			return nil, nil, 0, 0, 0, err
		}
		return d.L, d.R, d.Info.Channels, d.Info.SampleRate, d.Info.SampleRate, nil
	case ".flac":
		s, err := mflac.Open(path)
		if err != nil {
			return nil, nil, 0, 0, 0, errors.Wrapf(err, "flac: %s", path)
		}
		channels = int(s.Info.NChannels)
		if err := s.Close(); err != nil {
			return nil, nil, 0, 0, 0, errors.Wrapf(err, "flac: %s", path)
		}
		L, R, sr, err := flac.DecodeFile(path)
		return L, R, channels, sr, sr, err
	case ".m4a", ".mp4":
		d, err := m4a.DecodeFile(path, be)
		if err != nil {
			return nil, nil, 0, 0, 0, err
		}
		return d.L, d.R, d.Info.Channels, d.Info.SampleRate, d.Info.FileSampleRate, nil
	}
	return nil, nil, 0, 0, 0, errors.Wrap(ErrFormat, path)
}
