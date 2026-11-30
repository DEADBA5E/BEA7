package m4a

import (
	"os"
	"sort"

	"github.com/cockroachdb/errors"
)

type Backend interface {
	Open(path string, data []byte, info *Info) (Decoder, error)
}

type Decoder interface {
	Close()

	Decode(frames int) []int16

	Format() (rate float64, framesPerPacket, channels int)

	Reset(packet int)
	SetOutputRate(rate int) error
}

// ! FileReadMp4::decode @0x102844fc8 and AbstractFileReadDec::fileRead @0x1028313c0; fields named
// ! aN/bN are object offsets +0xN (doc/spec/13-aac.md §4).
type reader struct {
	a4, a8 int
	ac, b0 int
	buf    []int16
	ch     int
	dec    Decoder
	fpp    int
	info   *Info
	sps    []int
	total  int
}

// ! FileReadMp4+0x78: 1 / ldexpf(1, 15), both channels.
const scale = float32(1.0 / 32768.0)

func (r *reader) decode(pos, start int, reopen bool) bool {
	fr := r.info.Frames
	r.ac, r.b0 = 0, 0
	if reopen {
		r.dec.Reset(start)
	}
	for j := start; j < len(fr); j++ {
		req := fr[j].Dur
		if req < 2 {
			req = r.fpp
		}
		pcm := r.dec.Decode(req)
		if len(pcm) == 0 {
			break
		}
		if r.a8 <= j {
			r.a8++
			r.ac = (pos - fr[j].Pos) * r.ch
			r.b0 = len(pcm)
			r.buf = pcm
			break
		}
	}
	return r.b0 != 0
}

func (r *reader) fileRead(pos int, L, R []float32) {
	n := len(L)
	if pos != r.a4 {
		idx := sort.Search(len(r.sps), func(i int) bool { return r.sps[i] > pos }) - 1
		tgt := max(idx, 0)
		if r.a8 != tgt {
			r.a8 = tgt
			w := max(idx, 5)
			if !r.decode(pos, w-5, true) {
				clear(L)
				clear(R)
				k := w - 4
				if k >= len(r.sps) {
					return
				}
				u := r.sps[k] - r.sps[w-5]
				if u >= n {
					return
				}
				r.a4 = -1
				r.fileRead(pos+u, L[u:], R[u:])
				return
			}
		}
	}
	ch := r.ch
	for k := 0; k < n; k++ {
		if pos >= r.total {
			L[k], R[k] = 0, 0
			pos++
			continue
		}
		if r.ac >= r.b0 {
			if !r.decode(pos, r.a8, false) {
				clear(L[k:])
				clear(R[k:])
				return
			}
		}
		switch {
		case r.ac < 0:
			L[k], R[k] = 0, 0
			r.ac += ch
		case r.ac >= r.b0:
			L[k], R[k] = 0, 0
		default:
			L[k] = float32(r.buf[r.ac]) * scale
			R[k] = float32(r.buf[r.ac+ch-1]) * scale
			r.ac += ch
		}
		pos++
	}
	r.a4 = pos
}

type Decoded struct {
	Info *Info
	L, R []float32
}

func DecodeFile(path string, be Backend) (*Decoded, error) {
	d, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	info, err := Parse(d)
	if err != nil {
		return nil, errors.Wrapf(err, "m4a: %s", path)
	}
	if be == nil {
		be = DefaultBackend()
	}
	if be == nil {
		return nil, errors.Newf("m4a: %s: no AAC decoder on this platform", path)
	}
	dec, err := be.Open(path, d, info)
	if err != nil {
		return nil, errors.Wrapf(err, "m4a: %s", path)
	}
	defer dec.Close()
	rate, fpp, ch := dec.Format()
	if ch != info.Channels {
		if ch < 1 || ch > 2 {
			return nil, errors.Wrapf(ErrFormat, "%s", path)
		}
		info.Channels = ch
	}

	if rate+rate == float64(info.SampleRate) {
		info.SampleRate /= 2
		info.Length /= 2
		for i := range info.Frames {
			info.Frames[i].Pos /= 2
			info.Frames[i].Dur /= 2
		}
	}
	if err := dec.SetOutputRate(info.SampleRate); err != nil {
		return nil, errors.Wrapf(err, "m4a: %s", path)
	}
	r := &reader{a4: -1, a8: -1, ch: info.Channels, dec: dec, fpp: fpp, info: info, total: info.Length}
	r.sps = make([]int, len(info.Frames))
	for i, f := range info.Frames {
		r.sps[i] = f.Pos
	}
	total := info.Length
	L, R := make([]float32, total), make([]float32, total)
	const block = 512
	for p := 0; p < total; p += block {
		e := min(p+block, total)
		r.fileRead(p, L[p:e], R[p:e])
	}
	return &Decoded{Info: info, L: L, R: R}, nil
}
