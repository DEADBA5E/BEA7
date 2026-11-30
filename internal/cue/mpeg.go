package cue

import (
	"math"
	"os"
	"strings"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
	"github.com/cockroachdb/errors"
)

var mpegFreq = [3][4]int{{44100, 48000, 32000, 0}, {22050, 24000, 16000, 0}, {11025, 12000, 8000, 0}}

var mpegBitrate = [2][3][16]int{
	{{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448, 0},
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 0},
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}},
	{{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256, 0},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}}}

var mpegSampleRate = [12]int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000}

var mpegSRCode = map[int]int{8000: 11, 11025: 10, 12000: 9, 16000: 8, 22050: 7, 24000: 6, 32000: 5, 44100: 4, 48000: 3, 64000: 2}

func frameLen(b1, b2 byte, ver int) int {
	layer := int(b1>>1) & 3
	fr := mpegFreq[ver-1][(b2>>2)&3]
	if fr == 0 {
		return 0
	}
	pad := int(b2>>1) & 1
	br := mpegBitrate[ver-1][3-layer][b2>>4]
	switch layer {
	case 1, 2:
		sh := 0
		if ver != 1 {
			sh = 1
		}
		return (((br * 144000) / fr) & 0xFFFF >> sh) + pad
	case 3:
		return ((br*12000)/fr + pad) * 4
	}
	return 0
}

func badHeader(b1, b2 byte) bool {
	return (b2>>2)&3 == 3 || b2>>4 == 0 || b2>>4 == 15 || (b1>>1)&3 == 0 || b1&0x18 == 8
}

type Mpeg struct {
	AudLen       int
	FrameOffsets []int
	OK, VBR      bool
	SRCode       int
	Start        int
	Ver          int
	tmpl         [3]byte
}

func ScanMpegFile(path string) (*Mpeg, error) {
	d, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.Wrap(err, "mpeg")
	}
	return ScanMpeg(d), nil
}

// ! file_analyze @0x10224af9c / mp3_analyze: ID3v1 trim, ID3v2 skip, mp3_sync_chk, VBR flag from
// ! a Xing/VBRI tag or vbr_chk @0x10224d494, then a full frm_ck frame scan for VBR files. This is
// ! the app's legacy MPEG library, separate from FileReadMp3 (internal/audio/mp3).
func ScanMpeg(d []byte) *Mpeg {
	f := &Mpeg{AudLen: len(d)}
	if len(d) < 0x18 {
		return f
	}
	if len(d) > 0x80 && string(d[len(d)-128:len(d)-125]) == "TAG" {
		f.AudLen -= 0x80
	}
	if len(d) >= 10 && string(d[:3]) == "ID3" {
		v := int(d[4]) + int(d[3])*10
		if v == 20 || v == 30 || v == 31 || v == 40 {
			sz := int(d[9]) + (int(d[8])+(int(d[7])+int(d[6])*0x80)*0x80)*0x80
			if sz != 0 {
				f.Start = sz + 10
			}
		}
	}
	if !f.sync(d) {
		return f
	}
	f.vbrHead(d)
	if !f.VBR {
		f.vbrChk(d, f.Start)
		if !f.VBR {
			f.vbrChk(d, f.Start+(f.AudLen>>1))
		}
	}
	f.OK = true
	if f.VBR {
		f.FrameOffsets = f.frames(d)
	}
	return f
}

func (f *Mpeg) sync(d []byte) bool {
	base, p := f.Start, f.Start
	found, junk, first := 0, 0, 0
	var t1, t2, t3 byte
	n := len(d)
	for {
		if p+3 >= n || p-base > 0x80000+0x800 {
			return false
		}
		hit := false
		var b1, b2, b3 byte
		if d[p] == 0xFF && d[p+1] >= 0xE0 {
			b1, b2, b3 = d[p+1], d[p+2], d[p+3]
			if !badHeader(b1, b2) {
				if found == 0 {
					first, t1, t2, t3 = p, b1, b2, b3
				}
				if b1^t1 <= 1 && (b2^t2)&0xC == 0 && (b3^t3)&0xCF == 0 {
					hit = true
				}
			}
		}
		if hit {
			ln := frameLen(b1, b2, 2-int((b1>>3)&1))
			found++
			if found == 3 {
				break
			}
			p += ln
			continue
		}
		if found >= 1 {
			if junk >= 10 {
				p = first + 1
				found, junk = 0, 0
				continue
			}
			junk++
		}
		p++
	}
	f.Ver = 2 - int((t1>>3)&1)
	fr := mpegFreq[f.Ver-1][(t2>>2)&3]
	code, ok := mpegSRCode[fr]
	if !ok {
		return false
	}
	f.SRCode = code
	f.AudLen -= first
	f.Start = first
	f.tmpl = [3]byte{t1, t2, t3}
	return true
}

func (f *Mpeg) vbrHead(d []byte) {
	end := min(f.Start+0x800, len(d))
	b := d[f.Start:end]
	for _, off := range []int{0xD, 0x15, 0x24, 0xB, 0x13, 0x22} {
		if off+4 <= len(b) && string(b[off:off+4]) == "Xing" {
			f.VBR = true
			return
		}
	}
	if 0x28 <= len(b) && string(b[0x24:0x28]) == "VBRI" {
		f.VBR = true
	}
}

func (f *Mpeg) vbrChk(d []byte, pos int) {
	win := func(p int) []byte {
		if p >= len(d) {
			return nil
		}
		return d[p:min(p+0x800, len(d))]
	}
	b := win(pos)
	t1, t2, t3 := f.tmpl[0], f.tmpl[1], f.tmpl[2]
	bi0 := t2 >> 4
	cnt := 0
	for i := 0; i < len(b); i++ {
		if b[i] != 0xFF || i+3 >= len(b) || b[i+1] < 0xE0 {
			continue
		}
		b1, b2, b3 := b[i+1], b[i+2], b[i+3]
		if badHeader(b1, b2) || t1^b1 > 1 || (t2^b2)&0xC != 0 || (t3^b3)&0xCF != 0 {
			continue
		}
		if b2>>4 != bi0 {
			f.VBR = true
			return
		}
		ln := frameLen(b1, b2, 2-int((b1>>3)&1))
		cnt++
		if cnt > 50 {
			return
		}
		i += ln - 1
		if i > len(b)-5 {
			pos += i
			b = win(pos)
			if len(b) < 1 {
				return
			}
			i = -1
		}
	}
}

func (f *Mpeg) frmCk(d []byte, p int) int {
	if d[p] != 0xFF {
		return 0
	}
	b1, b2, b3 := d[p+1], d[p+2], d[p+3]
	if f.tmpl[0]^b1 >= 2 || (f.tmpl[1]^b2)&0xC != 0 || (f.tmpl[2]^b3)&0xCF != 0 || b1 <= 0xDF {
		return 0
	}
	if badHeader(b1, b2) {
		return 0
	}
	ln := frameLen(b1, b2, 2-int((b1>>3)&1))
	if ln >= 24 && ln <= 1441 {
		return ln
	}
	return 0
}

func (f *Mpeg) frames(d []byte) []int {
	var out []int
	end := f.Start + f.AudLen - 8
	for p := f.Start; p < end; {
		if ln := f.frmCk(d, p); ln != 0 {
			out = append(out, p-f.Start)
			p += ln
		} else {
			p++
		}
	}
	return out
}

func (f *Mpeg) spf() int {
	if f.Ver == 1 {
		return 1152
	}
	return 576
}

// ! vbr_tbl_create @0x10224d2dc (= ANLZ PVBR): entry i holds the offset of frame i*F/400 - 8.
func (f *Mpeg) PVBR() (int, []int) {
	F := len(f.FrameOffsets)
	tab := make([]int, 400)
	for i := 1; i <= 400; i++ {
		v := F * i
		if v < 0xE10 {
			continue
		}
		if k := v/400 - 8; k >= 0 && k < F {
			tab[i-1] = f.FrameOffsets[k]
		}
	}
	return F * f.spf(), tab
}

// ! getMpegFrameOffset @0x10180bf38 (75 fps quantisation) + GetMpegFrmOfst @0x10180bc20.
func (f *Mpeg) InMpegAbs(ms int) int {
	if !f.OK || !f.VBR {
		return 0
	}
	t := fp.Fcvtzs64(math.Ceil(float64(math.Trunc(float64(float64(ms)*0.075)) * 13.333333333333334)))
	n := fp.Fcvtzs64(float64(float64(float64(t)*0.001) * float64(mpegSampleRate[f.SRCode])))
	fr := int(n) / f.spf()
	F := len(f.FrameOffsets)
	if fr < 8 || F == 0 {
		return 0
	}
	if k := fr - 8; k < F {
		return f.FrameOffsets[k]
	}
	return 0
}

func IsMP3(path string) bool { return strings.HasSuffix(strings.ToLower(path), ".mp3") }
