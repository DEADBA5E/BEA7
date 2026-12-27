package mp3

import (
	"os"
	"sort"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/bufpool"
)

// ! Fields named aN/bN/cN/fN are FileReadMp3 object offsets +0xN (doc/spec/08-mpg123.md §0).
type reader struct {
	a4, a8    int
	ac, b0    int
	c0        []int16
	ch        int
	d         []byte
	dec       Decoder
	fc        int
	fullBytes int
	info      *Info
	sps       []int
	total     int
	zero      []int16
}

// ! 0x38000000 at FileReadMp3+0x78
const scale = float32(1.0 / 32768.0)

func newReader(d []byte, newDecoder NewDecoder) (*reader, error) {
	info, err := FrameTable(d)
	if err != nil {
		return nil, err
	}
	dec := newDecoder(info.SampleRate, info.Channels)
	r := &reader{a4: -1, a8: -1, ch: info.Channels, d: d, dec: dec, fullBytes: info.Channels * info.SPF * 2,
		info: info, total: info.TotalSamples, zero: make([]int16, info.SPF*2)}
	r.c0 = r.zero
	r.sps = make([]int, len(info.Frames))
	for i, f := range info.Frames {
		r.sps[i] = f.SamplePos
	}
	r.primeDecoder()
	return r, nil
}

// ! FileReadMp3::decoderOpen @0x10283dafc
func (r *reader) primeDecoder() {
	for i := range r.info.Frames {
		if r.info.Frames[i].SamplePos < r.info.FirstFed {
			continue
		}
		if ret, _, _ := r.feedDecode(i); ret != NeedMore {
			return
		}
	}
}

func (r *reader) feedDecode(i int) (int, []int16, int) {
	fr := r.info.Frames[i]
	end := min(fr.Offset+min(fr.Size, 0x2000), len(r.d))
	r.dec.Feed(r.d[fr.Offset:end])
	ret, pcm := r.dec.DecodeFrame()
	nb := 2 * len(pcm)
	if nb > 0 {
		pcm = append([]int16(nil), pcm...)
	}
	return ret, pcm, nb
}

// ! FileReadMp3::decode(int pos, int startFrame, bool reopen) @0x10283e510
func (r *reader) decode(pos, start int, reopen bool) bool {
	fr := r.info.Frames
	n := len(fr)
	r.ac, r.b0 = 0, 0
	if reopen {
		r.dec.OpenFeed()
		r.fc = 0
	}
	for j := start; j < n; j++ {
		sp := fr[j].SamplePos
		if sp >= r.info.FirstFed {
			ret, pcm, nb := r.feedDecode(j)
			if ret == NeedMore && j+1 < n {
				r.fc += fr[j+1].SamplePos - fr[j].SamplePos
				r.a8++
			}
			if nb < r.fullBytes {
				nb = 0
			}
			if r.a8 <= j {
				r.a8++
				r.b0 = nb / 2
				r.ac = ((r.fc + pos) - sp) * r.ch
				if pcm != nil && nb != 0 {
					r.c0 = pcm
				} else {
					r.c0 = r.zero
				}
				return r.b0 != 0
			}
		} else if r.a8 <= j {
			r.a8++
			r.ac = ((pos - sp) + r.fc) * r.ch
			nxt := r.info.FirstFed
			if j+1 < n {
				nxt = fr[j+1].SamplePos
			}
			r.b0 = (nxt - sp) * r.ch
			r.c0 = r.zero
			return r.b0 != 0
		}
	}
	return r.b0 != 0
}

// ! AbstractFileReadDec::fileRead(int pos, Float2* out, int n) @0x1028313c0
func (r *reader) fileRead(pos int, L, R []float32) {
	n := len(L)
	clear(L)
	clear(R)
	if pos != r.a4 {
		idx := sort.Search(len(r.sps), func(i int) bool { return r.sps[i] > pos }) - 1
		tgt := max(idx, 0)
		if r.a8 != tgt {
			r.a8 = tgt
			w24 := max(idx, 5)
			if !r.decode(pos, w24-5, true) {
				k := w24 - 4
				if k >= len(r.sps) {
					return
				}
				u := r.sps[k] - r.sps[w24-5]
				if u >= n {
					return
				}
				r.a4, r.a8 = -1, -1
				r.fileRead(pos+u, L[u:], R[u:])
				return
			}
		}
	}
	k, ch := 0, r.ch
	for k < n {
		if pos >= r.total {
			pos += n - k
			break
		}
		if !(r.ac < r.b0) {
			if !r.decode(pos, r.a8, false) {
				return
			}
		}
		if r.ac < 0 {
			m := min(n-k, (-r.ac+ch-1)/ch, r.total-pos)
			r.ac += m * ch
			k += m
			pos += m
			continue
		}
		if r.ac >= r.b0 {
			k++
			pos++
			continue
		}
		m := min(n-k, (r.b0-r.ac+ch-1)/ch, r.total-pos)
		c0 := r.c0
		for i := 0; i < m; i++ {
			a := r.ac + ch*i
			L[k+i] = float32(c0[a]) * scale
			R[k+i] = float32(c0[a+ch-1]) * scale
		}
		r.ac += m * ch
		k += m
		pos += m
	}
	r.a4 = pos
}

type Decoded struct {
	Info *Info
	L, R []float32
}

func DecodeFile(path string, newDecoder NewDecoder) (*Decoded, error) {
	d, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.Wrap(err, "mp3")
	}
	dec, err := Decode(d, newDecoder)
	return dec, errors.Wrapf(err, "mp3: %s", path)
}

func Decode(d []byte, newDecoder NewDecoder) (*Decoded, error) {
	r, err := newReader(d, newDecoder)
	if err != nil {
		return nil, err
	}
	total := r.total
	L, R := bufpool.GetF32(total), bufpool.GetF32(total)
	const block = 512
	for p := 0; p < total; p += block {
		e := min(p+block, total)
		r.fileRead(p, L[p:e], R[p:e])
	}
	return &Decoded{Info: r.info, L: L, R: R}, nil
}
