package phrase

import (
	_ "embed"
	"encoding/binary"
	"math"
	"slices"
	"sync"

	"github.com/cockroachdb/errors"
)

//go:embed libm_phrase.bin
var libmBlob []byte

var (
	constsCache    = map[int]*consts{}
	constsMu       sync.Mutex
	loadStreams    = sync.OnceValues(decodeStreams)
	supportedRates = []int{44100, 48000}
)

const (
	opTan = iota
	opExp2
	opSin
	opCos
	opSincos
)

type liveLibm interface {
	Cos(float64) float64
	Exp2(float64) float64
	Sin(float64) float64
	Sincos(float64) (float64, float64)
	Tan(float64) float64
}

type libm struct {
	h    argHash
	live liveLibm
	pos  int
	rec  []byte
	res  []byte
}

type argHash struct{ s uint64 }

func (h *argHash) add(op int, x float64) {
	if h.s == 0 {
		h.s = 14695981039346656037
	}
	b := math.Float64bits(x) ^ uint64(op)<<60
	for range 8 {
		h.s ^= b & 0xff
		h.s *= 1099511628211
		b >>= 8
	}
}

func (l *libm) next() float64 {
	if 8*l.pos >= len(l.res) {
		panic("phrase: libm table exhausted")
	}
	v := math.Float64frombits(binary.LittleEndian.Uint64(l.res[8*l.pos:]))
	l.pos++
	return v
}

func (l *libm) one(op int, x float64, f func(float64) float64) float64 {
	l.h.add(op, x)
	if l.live != nil {
		v := f(x)
		l.rec = binary.LittleEndian.AppendUint64(l.rec, math.Float64bits(v))
		return v
	}
	return l.next()
}

func (l *libm) tan(x float64) float64 {
	return l.one(opTan, x, func(v float64) float64 { return l.live.Tan(v) })
}

func (l *libm) exp2(x float64) float64 {
	return l.one(opExp2, x, func(v float64) float64 { return l.live.Exp2(v) })
}

func (l *libm) sin(x float64) float64 {
	return l.one(opSin, x, func(v float64) float64 { return l.live.Sin(v) })
}

func (l *libm) cos(x float64) float64 {
	return l.one(opCos, x, func(v float64) float64 { return l.live.Cos(v) })
}

func (l *libm) sincos(x float64) (s, c float64) {
	l.h.add(opSincos, x)
	if l.live != nil {
		s, c = l.live.Sincos(x)
		l.rec = binary.LittleEndian.AppendUint64(binary.LittleEndian.AppendUint64(l.rec, math.Float64bits(s)), math.Float64bits(c))
		return s, c
	}
	return l.next(), l.next()
}

type libmStream struct {
	hash uint64
	res  []byte
}

func (s libmStream) len() int { return len(s.res) / 8 }

func decodeStreams() (map[int]libmStream, error) {
	le := binary.LittleEndian
	raw := libmBlob
	streams := map[int]libmStream{}
	for len(raw) >= 16 {
		sr, n := int(le.Uint32(raw)), int(le.Uint32(raw[12:]))
		hash := le.Uint64(raw[4:])
		raw = raw[16:]
		if len(raw) < 8*n {
			return nil, errors.New("phrase: libm_phrase.bin is truncated")
		}
		streams[sr] = libmStream{hash: hash, res: raw[:8*n]}
		raw = raw[8*n:]
	}
	return streams, nil
}

func encodeStreams(m map[int]libmStream) []byte {
	le := binary.LittleEndian
	var raw []byte
	for _, sr := range supportedRates {
		s := m[sr]
		raw = le.AppendUint32(raw, uint32(sr))
		raw = le.AppendUint64(raw, s.hash)
		raw = le.AppendUint32(raw, uint32(s.len()))
		raw = append(raw, s.res...)
	}
	return raw
}

func getConsts(sr int) (*consts, error) {
	if !slices.Contains(supportedRates, sr) {
		return nil, errors.Newf("phrase: unsupported sample rate %d Hz", sr)
	}
	constsMu.Lock()
	defer constsMu.Unlock()
	if c := constsCache[sr]; c != nil {
		return c, nil
	}
	streams, err := loadStreams()
	if err != nil {
		return nil, err
	}
	s := streams[sr]
	lm := &libm{res: s.res}
	c := buildConsts(float64(sr), lm)
	if lm.pos != s.len() || lm.h.s != s.hash {
		return nil, errors.Newf("phrase: libm table for %d Hz does not match the code (%d of %d values used, argument hash %x, want %x)",
			sr, lm.pos, s.len(), lm.h.s, s.hash)
	}
	constsCache[sr] = c
	return c, nil
}
