package mp3

import (
	"encoding/binary"
	"testing"
)

func frames(n int, head uint32, size int, tag string, tagAt int) []byte {
	var b []byte
	for i := range n {
		f := make([]byte, size)
		binary.BigEndian.PutUint32(f, head)
		if i == 0 && tag != "" {
			copy(f[tagAt:], tag)
		}
		b = append(b, f...)
	}
	return b
}

const (
	mpeg1Stereo = 0xfffb9000
	mpeg2Mono   = 0xfff380c0
)

func TestFrameTable(t *testing.T) {
	id3 := append([]byte{'I', 'D', '3', 3, 0, 0, 0, 0, 0, 100}, make([]byte, 100)...)
	t.Run("parse", func(t *testing.T) {
		for _, tc := range []struct {
			channels int
			data     []byte
			firstFed int
			frames   int
			info     bool
			name     string
			offset   int
			rate     int
			samples  int
			spf      int
			xing     bool
		}{
			{channels: 2, data: frames(10, mpeg1Stereo, 417, "", 0), frames: 10, name: "cbr", rate: 44100, samples: 11520, spf: 1152},
			{channels: 2, data: frames(10, mpeg1Stereo, 417, "Xing\x00\x00\x00\x01", 0x24), firstFed: 1152, frames: 10, name: "xing", rate: 44100, samples: 11520, spf: 1152, xing: true},
			{channels: 2, data: frames(10, mpeg1Stereo, 417, "Info", 0x24), firstFed: 1152, frames: 10, info: true, name: "info", rate: 44100, samples: 11520, spf: 1152},
			{channels: 2, data: append(id3, frames(6, mpeg1Stereo, 417, "", 0)...), frames: 6, name: "id3", offset: 110, rate: 44100, samples: 6912, spf: 1152},
			{channels: 2, data: append([]byte{1, 2, 0xff, 4, 5}, frames(6, mpeg1Stereo, 417, "", 0)...), frames: 6, name: "junk", offset: 5, rate: 44100, samples: 6912, spf: 1152},
			{channels: 1, data: frames(8, mpeg2Mono, 208, "", 0), frames: 8, name: "mpeg2-mono", rate: 22050, samples: 4608, spf: 576},
		} {
			t.Run(tc.name, func(t *testing.T) {
				info, err := FrameTable(tc.data)
				if err != nil {
					t.Fatal(err)
				}
				if info.Channels != tc.channels || info.FirstFed != tc.firstFed || len(info.Frames) != tc.frames ||
					info.Frames[0].Offset != tc.offset || info.SampleRate != tc.rate || info.TotalSamples != tc.samples ||
					info.SPF != tc.spf || info.Xing != tc.xing || info.InfoTag != tc.info {
					t.Errorf("got %+v", *info)
				}
			})
		}
	})
	t.Run("reject", func(t *testing.T) {
		for _, tc := range []struct {
			data []byte
			name string
		}{
			{data: nil, name: "empty"},
			{data: make([]byte, 4096), name: "zeros"},
			{data: frames(4, 0xfffbf000, 417, "", 0), name: "bad-bitrate"},
			{data: frames(4, 0xfff99000, 417, "", 0), name: "layer-reserved"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if info, err := FrameTable(tc.data); err == nil {
					t.Errorf("got %+v, want an error", *info)
				}
			})
		}
	})
}

type countingDecoder struct {
	frame int16
	n     int
}

func (d *countingDecoder) DecodeFrame() (int, []int16) {
	d.frame++
	pcm := make([]int16, 2*d.n)
	for i := range pcm {
		pcm[i] = d.frame*2 + int16(i&1)
	}
	return OK, pcm
}

func (d *countingDecoder) Feed([]byte) {}

func (d *countingDecoder) OpenFeed() { d.frame = 0 }

func TestDecode(t *testing.T) {
	t.Run("timeline", func(t *testing.T) {
		for _, tc := range []struct {
			data  []byte
			first int
			name  string
		}{
			{data: frames(6, mpeg1Stereo, 417, "", 0), first: 0, name: "cbr"},
			{data: frames(6, mpeg1Stereo, 417, "Info", 0x24), first: 1, name: "xing"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				d, err := Decode(tc.data, func(rate, channels int) Decoder { return &countingDecoder{n: 1152} })
				if err != nil {
					t.Fatal(err)
				}
				if len(d.L) != 6*1152 {
					t.Fatalf("%d samples", len(d.L))
				}
				for i := range d.L {
					f := i / 1152
					want := float32(0)
					if f >= tc.first {
						want = float32(2*(f-tc.first+1)) / 32768
					}
					if d.L[i] != want || (want != 0 && d.R[i] != want+1.0/32768) {
						t.Fatalf("sample %d: %g %g, want L %g", i, d.L[i], d.R[i], want)
					}
				}
			})
		}
	})
}
