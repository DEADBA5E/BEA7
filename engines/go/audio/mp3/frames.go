package mp3

import (
	"bytes"

	"github.com/cockroachdb/errors"
)

var m1BR = [48]int{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448, -1,
	0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, -1,
											0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, -1} // ! @0x1038e5480
var m2BR = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, -1} // ! @0x1038e5540, scaled by 3 in the app
var m1SR = [3]int{44100, 48000, 32000}
var m2SR = [3]int{22050, 24000, 16000}

type Frame struct {
	Offset    int
	SamplePos int
	Size      int
}

type Info struct {
	Bitrate       int
	Channels      int
	FirstFed      int
	Frames        []Frame
	InfoTag, Xing bool
	SPF           int
	SampleRate    int
	TotalSamples  int
}

func hdrOK(b []byte) bool {
	return b[0] == 0xFF && b[1] > 0xEF && (b[1]>>1)&3 != 0 && b[2] > 0x0F && b[2]>>4 != 0xF && (b[2]>>2)&3 != 3
}

func frameSize(b []byte) (size, sr, spf, br, v1 int) {
	v1 = int(b[1]>>3) & 1
	layer := int(b[1]>>1) & 3
	if v1 == 1 {
		sr, spf = m1SR[(b[2]>>2)&3], 1152
		br = m1BR[(layer^3)*16+int(b[2]>>4)]
	} else {
		sr, spf = m2SR[(b[2]>>2)&3], 576
		br = m2BR[int(b[2]>>4)]
	}
	size = ((spf>>3)*br*1000)/sr + int((b[2]>>1)&1)
	return
}

func masked(b []byte) [4]byte { return [4]byte{b[0], b[1] & 0xFE, b[2] & 0x0C, b[3] & 0xC0} }

// ! Approximates FileReadMp3::checkContinuousMpegSync @0x10283ed4c (not fully traced): the next
// ! two headers must be valid and equal under the mask; EOF or "TAG" is accepted.
func continuous(d []byte, p int) bool {
	ref := masked(d[p : p+4])
	q := p
	for i := 0; i < 2; i++ {
		size, _, _, _, _ := frameSize(d[q : q+4])
		q += size
		if q+4 > len(d) || bytes.Equal(d[q:q+3], []byte("TAG")) {
			return true
		}
		h := d[q : q+4]
		if !hdrOK(h) || masked(h) != ref {
			return false
		}
	}
	return true
}

func at(d []byte, i, n int) []byte {
	if i < 0 || i >= len(d) {
		return nil
	}
	return d[i:min(i+n, len(d))]
}

// ! FileReadMp3::checkXingVbri @0x10283eb48
func checkXing(d []byte, p, side int) (xing, info bool) {
	q := p + side + 4
	switch string(at(d, q, 4)) {
	case "Xing":
		if b := at(d, q+7, 1); len(b) == 1 && b[0]&1 != 0 {
			return true, false
		}
	case "Info":
		info = true
	}
	if string(at(d, p+0x24, 4)) == "VBRI" {
		xing = true
	}
	return
}

// ! FileReadMp3::FrameAnalyzer::analyze @0x10283d140
func FrameTable(d []byte) (*Info, error) {
	var frames []Frame
	p, samplePos, bad, firstFed := 0, 0, 0, 0
	first, xing, info := true, false, false
	var ref [4]int
	sr, ch, spf, br := 0, 0, 0, 0
	n := len(d)
	for p+4 <= n {
		b := d[p : p+4]
		if bytes.Equal(b[:3], []byte("ID3")) {
			v := -1
			if p+5 <= n {
				v = int(d[p+3])*10 + int(d[p+4])
			}
			if v&0x1FFE == 0x1E || v == 20 || v == 40 {
				s := at(d, p+6, 4)
				if len(s) < 4 {
					break
				}
				p += int(s[0]&0x7F)*0x200000 + int(s[1]&0x7F)*0x4000 + int(s[2]&0x7F)*0x80 + int(s[3]&0x7F) + 10
			} else {
				p += 3
			}
			continue
		}
		if !hdrOK(b) {
			p++
			continue
		}
		size, fsr, fspf, fbr, v1 := frameSize(b)
		fields := [4]int{v1, int(b[1]>>1) & 3, int(b[2]>>2) & 3, int(b[3] >> 6)}
		if first {
			if !continuous(d, p) {
				p++
				continue
			}
			mode := int(b[3] >> 6)
			side := 9
			switch {
			case v1 == 1 && mode != 3:
				side = 0x20
			case v1 == 1 || mode != 3:
				side = 0x11
			}
			xg, inf := checkXing(d, p, side)
			frames = append(frames, Frame{Offset: p, SamplePos: samplePos, Size: size})
			if xg || inf {
				firstFed = fspf
				xing, info = xg, inf
			}
			sr, spf, br = fsr, fspf, fbr
			ch = 2
			if mode == 3 {
				ch = 1
			}
			ref = fields
			first = false
			p += size
			samplePos += fspf
			continue
		}
		if fields == ref {
			frames = append(frames, Frame{Offset: p, SamplePos: samplePos, Size: size})
			bad = 0
			p += size
			samplePos += fspf
			continue
		}
		if len(frames) < 4 {
			if len(frames) > 0 {
				p = frames[len(frames)-1].Offset + 1
			}
			frames = frames[:0]
			samplePos, bad, firstFed = 0, 0, 0
			first, xing, info = true, false, false
			continue
		}
		if bad > 3 {
			break
		}
		bad++
		p++
	}
	if len(frames) == 0 {
		return nil, errors.New("no MPEG frames found")
	}
	return &Info{Bitrate: br, Channels: ch, FirstFed: firstFed, Frames: frames, InfoTag: info, SPF: spf, SampleRate: sr, TotalSamples: samplePos, Xing: xing}, nil
}
