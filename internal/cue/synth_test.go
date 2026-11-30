package cue

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"strings"
)

func lcg(n int, seed uint32) []float32 {
	out := make([]float32, n)
	s := seed
	for i := range out {
		s = s*1664525 + 1013904223
		out[i] = float32(int16(s >> 16))
	}
	return out
}

func digest(vals ...any) string {
	var b []byte
	le := binary.LittleEndian
	for _, v := range vals {
		switch x := v.(type) {
		case []float32:
			for _, f := range x {
				b = le.AppendUint32(b, math.Float32bits(f))
			}
		case []Pair:
			for _, p := range x {
				b = le.AppendUint32(le.AppendUint64(b, uint64(p.Key)), math.Float32bits(p.Score))
			}
		case []int:
			for _, i := range x {
				b = le.AppendUint64(b, uint64(i))
			}
		}
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

type fakeModels struct{}

func (fakeModels) Features(w []float32) ([]float32, error) {
	rows := len(w) / chunk
	out := make([]float32, rows*512)
	for r := 0; r < rows; r++ {
		for j := 0; j < 512; j++ {
			var s float32
			for k := 0; k < 10; k++ {
				s += w[r*chunk+j*115+k]
			}
			out[r*512+j] = s
		}
	}
	return out, nil
}

func (fakeModels) XGB(x []float64, n, width int) ([]float32, error) {
	out := make([]float32, n)
	for i := 0; i < n; i++ {
		var s float64
		for j := 0; j < width; j++ {
			if j%3 == 0 {
				s += x[i*width+j]
			} else {
				s -= x[i*width+j]
			}
		}
		out[i] = float32(s)
	}
	return out, nil
}

type synthSpec struct {
	beatMs, firstMs, firstNum int
	dup                       bool
	kinds                     []int
	mood                      int
	seconds, sr               int
}

func synthInput(s synthSpec) Input {
	n := s.sr * s.seconds
	in := Input{L: lcg(n, 1), Mood: s.mood, R: lcg(n, 2), SR: s.sr}
	for i, num := 0, s.firstNum; s.firstMs+i*s.beatMs < s.seconds*1000; i++ {
		in.Grid = append(in.Grid, BeatRef{Ms: s.firstMs + i*s.beatMs, Num: num})
		num = num%4 + 1
	}
	for i, k := range s.kinds {
		in.Phrases = append(in.Phrases, Phrase{Beat: 3 + 8*i, Kind: k})
	}
	if s.dup {
		in.Phrases = append(in.Phrases, Phrase{Beat: in.Phrases[len(in.Phrases)-1].Beat, Kind: 7})
	}
	return in
}

func rowsString(rows []Row) string {
	var b strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&b, "%d/%d/%d/%d/%d/%d/%d/%d/%s ", r.Kind, r.InMsec, r.InFrame, r.InMpegFrame, r.InMpegAbs, r.OutMsec, r.Color, r.ColorTableIndex, r.Comment)
	}
	return strings.TrimSpace(b.String())
}

var mpegBitrates = [15]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}

func mpegBytes(id3, xing bool, brs func(i int) int, frames int) []byte {
	var d []byte
	if id3 {
		d = append(d, 'I', 'D', '3', 3, 0, 0, 0, 0, 0, 100)
		d = append(d, make([]byte, 100)...)
	}
	d = append(d, 0, 0, 0)
	for i := 0; i < frames; i++ {
		bi := brs(i)
		pad := i % 3 & 1
		ln := 144000*mpegBitrates[bi]/44100 + pad
		f := make([]byte, ln)
		f[0], f[1], f[2], f[3] = 0xFF, 0xFB, byte(bi<<4|pad<<1), 0x40
		if i == 0 && xing {
			copy(f[0x24:], "Xing")
		}
		for k := 4; k < ln; k++ {
			if f[k] == 0 {
				f[k] = byte(k*7 + i)
				if f[k] == 0xFF {
					f[k] = 0x11
				}
			}
		}
		d = append(d, f...)
	}
	tag := make([]byte, 128)
	copy(tag, "TAG")
	return append(d, tag...)
}
