package mpg123_test

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"math"

	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/mp3"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/mpg123"
)

type stream struct {
	bitrate int
	crc     bool
	frames  int
	id3     bool
	layer   int
	mode    int
	rate    int
	seed    uint64
	version int
}

var bitrates = [2][3][16]int{
	{
		{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448},
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384},
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320},
	},
	{
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
	},
}

var rates = map[int][3]int{1: {44100, 48000, 32000}, 2: {22050, 24000, 16000}, 25: {11025, 12000, 8000}}

func (s stream) sampleRate() int { return rates[s.version][s.rate] }

func (s stream) channels() int {
	if s.mode == 3 {
		return 1
	}
	return 2
}

func (s stream) bytes() []byte {
	x := s.seed
	next := func() byte {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		return byte(x >> 32)
	}
	var out []byte
	if s.id3 {
		out = append(out, 'I', 'D', '3', 3, 0, 0, 0, 0, 0, 20)
		out = append(out, make([]byte, 20)...)
		out = append(out, 0x12, 0xff, 0x00, 0x47, 0x11, 0xfe, 0x01)
	}
	lsf := 0
	vbits := uint32(3)
	switch s.version {
	case 2:
		lsf, vbits = 1, 2
	case 25:
		lsf, vbits = 1, 0
	}
	kbps := bitrates[lsf][s.layer-1][s.bitrate] * 1000
	size := 144 * kbps / s.sampleRate()
	switch {
	case s.layer == 1:
		size = 12 * kbps / s.sampleRate() * 4
	case s.layer == 3 && lsf == 1:
		size = 72 * kbps / s.sampleRate()
	}
	for range s.frames {
		h := uint32(0x7ff)<<21 | vbits<<19 | uint32(4-s.layer)<<17 | uint32(s.bitrate)<<12 | uint32(s.rate)<<10 | uint32(s.mode)<<6
		if !s.crc {
			h |= 1 << 16
		}
		h |= uint32(next()&3) << 4
		f := binary.BigEndian.AppendUint32(nil, h)
		for len(f) < size {
			f = append(f, next())
		}
		out = append(out, f...)
	}
	return out
}

func feedDigest(data []byte, rate, channels int) (string, int) {
	h := sha256.New()
	d := mpg123.New(rate, channels)
	samples := 0
	chunk := 0
	for off := 0; off < len(data); off += chunk {
		chunk = 700 + off%1300
		d.Feed(data[off:min(off+chunk, len(data))])
		for {
			ret, pcm := d.DecodeFrame()
			binary.Write(h, binary.LittleEndian, int32(ret))
			binary.Write(h, binary.LittleEndian, pcm)
			samples += len(pcm)
			if ret == mpg123.NeedMore || ret == mpg123.Done || ret == mpg123.Err {
				break
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil)), samples
}

func floatDigest(h hash.Hash, l, r []float32) string {
	b := make([]byte, 0, 8*len(l))
	for i := range l {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(l[i]))
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(r[i]))
	}
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

func readerDigest(data []byte) (string, error) {
	d, err := mp3.Decode(data, mpg123.Open)
	if err != nil {
		return "", err
	}
	return floatDigest(sha256.New(), d.L, d.R), nil
}
