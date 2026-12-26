package m4a

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func hierarchical() []byte {
	var w bitWriter
	w.put(5, 5)
	w.put(7, 4)
	w.put(2, 4)
	w.put(4, 4)
	w.put(2, 5)
	w.put(0, 3)
	return w.bytes()
}

func TestASC(t *testing.T) {
	he := []byte{0x13, 0x90, 0x56, 0xe5, 0xa0}
	core := []byte{0x13, 0x90, 0x56, 0xe5, 0x00}
	t.Run("parse", func(t *testing.T) {
		for _, tc := range []struct {
			asc  []byte
			name string
			want ascInfo
		}{
			{asc: []byte{0x12, 0x10}, name: "lc", want: ascInfo{aot: 2, ch: 2, sr: 44100}},
			{asc: he, name: "he-explicit", want: ascInfo{aot: 2, ch: 2, sr: 22050}},
			{asc: hierarchical(), name: "he-hierarchical", want: ascInfo{aot: 2, ch: 2, extSR: 44100, sr: 22050}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := parseASC(tc.asc); got != tc.want {
					t.Errorf("got %+v, want %+v", got, tc.want)
				}
			})
		}
	})
	t.Run("core", func(t *testing.T) {
		for _, tc := range []struct {
			asc, want []byte
			name      string
		}{
			{asc: []byte{0x12, 0x10}, name: "lc", want: []byte{0x12, 0x10, 0x56, 0xe5, 0x00}},
			{asc: he, name: "he-explicit", want: core},
			{asc: hierarchical(), name: "he-hierarchical", want: core},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := coreASC(tc.asc); !bytes.Equal(got, tc.want) {
					t.Errorf("got %x, want %x", got, tc.want)
				}
			})
		}
	})
}

func box(typ string, parts ...[]byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, 0)
	b = append(b, typ...)
	for _, p := range parts {
		b = append(b, p...)
	}
	binary.BigEndian.PutUint32(b, uint32(len(b)))
	return b
}

func u32s(v ...uint32) []byte {
	var b []byte
	for _, x := range v {
		b = binary.BigEndian.AppendUint32(b, x)
	}
	return b
}

type movie struct {
	alac      []byte
	asc       []byte
	bits      uint16
	channels  uint16
	co64      bool
	dur       uint32
	mdatFirst bool
	noEsds    bool
	packets   int
	perChunk  int
	timescale uint32
}

func (m movie) build() []byte {
	sizes := make([]uint32, m.packets)
	var payload []byte
	for i := range sizes {
		sizes[i] = uint32(100 + 7*i)
		payload = append(payload, bytes.Repeat([]byte{byte(i)}, int(sizes[i]))...)
	}
	trak := func(mdatAt int) []byte {
		var offs []byte
		var n uint32
		for i, off := 0, mdatAt+8; i < m.packets; i += m.perChunk {
			if m.co64 {
				offs = append(offs, u32s(0, uint32(off))...)
			} else {
				offs = append(offs, u32s(uint32(off))...)
			}
			n++
			for k := i; k < min(i+m.perChunk, m.packets); k++ {
				off += int(sizes[k])
			}
		}
		co := box("stco", u32s(0, n), offs)
		if m.co64 {
			co = box("co64", u32s(0, n), offs)
		}
		esds := box("esds", u32s(0), []byte{3, 25, 0, 1, 0, 4, 17, 0x40, 0x15}, make([]byte, 11), []byte{5, byte(len(m.asc))}, m.asc)
		entry := append(make([]byte, 16), byte(m.channels>>8), byte(m.channels), byte(m.bits>>8), byte(m.bits), 0, 0, 0, 0, byte(m.timescale>>8), byte(m.timescale), 0, 0)
		sample := box("mp4a", entry, esds)
		if m.noEsds {
			sample = box("alac", entry)
		}
		if m.alac != nil {
			sample = box("alac", entry, box("alac", u32s(0), m.alac))
		}
		stbl := box("stbl", box("stsd", u32s(0, 1), sample), box("stts", u32s(0, 1, uint32(m.packets), m.dur)),
			box("stsc", u32s(0, 1, 1, uint32(m.perChunk), 1)), box("stsz", u32s(0, 0, uint32(m.packets)), u32s(sizes...)), co)
		mdhd := box("mdhd", u32s(0, 0, 0, m.timescale, 0, 0))
		return box("moov", box("trak", box("mdia", mdhd, box("minf", stbl))))
	}
	ftyp := box("ftyp", []byte("M4A "), u32s(0))
	if m.mdatFirst {
		return append(append(ftyp, box("mdat", payload)...), trak(len(ftyp))...)
	}
	moov := trak(0)
	return append(append(ftyp, trak(len(ftyp)+len(moov))...), box("mdat", payload)...)
}

func alacCookie(rate uint32, channels byte) []byte {
	return append([]byte{0, 0, 0x10, 0, 0, 16, 40, 10, 14, channels, 0, 255}, u32s(0, 0, rate)...)
}

var lc = movie{asc: []byte{0x12, 0x10}, bits: 16, channels: 2, dur: 1024, packets: 10, perChunk: 4, timescale: 44100}

func TestParse(t *testing.T) {
	he, sbr := lc, lc
	he.asc, he.dur = []byte{0x13, 0x90, 0x56, 0xe5, 0xa0}, 2048
	sbr.asc, sbr.timescale = hierarchical(), 22050
	wide, first := lc, lc
	wide.co64, first.mdatFirst = true, true
	lossless, hires := lc, lc
	lossless.alac, lossless.dur = alacCookie(44100, 2), 4096
	hires.alac, hires.dur, hires.timescale = alacCookie(96000, 2), 4096, 96000
	t.Run("frames", func(t *testing.T) {
		for _, tc := range []struct {
			dur      int
			fileRate int
			movie    movie
			name     string
			rate     int
			sbr      bool
		}{
			{dur: 1024, fileRate: 44100, movie: lc, name: "lc", rate: 44100},
			{dur: 2048, fileRate: 44100, movie: he, name: "he-implicit", rate: 44100},
			{dur: 2048, fileRate: 22050, movie: sbr, name: "he-hierarchical", rate: 44100, sbr: true},
			{dur: 1024, fileRate: 44100, movie: wide, name: "co64", rate: 44100},
			{dur: 1024, fileRate: 44100, movie: first, name: "mdat-first", rate: 44100},
			{dur: 4096, fileRate: 44100, movie: lossless, name: "alac", rate: 44100},
			{dur: 4096, fileRate: 96000, movie: hires, name: "alac-96k", rate: 96000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				d := tc.movie.build()
				info, err := Parse(d)
				if err != nil {
					t.Fatal(err)
				}
				if info.SampleRate != tc.rate || info.FileSampleRate != tc.fileRate || info.SBR != tc.sbr ||
					info.Channels != 2 || len(info.Frames) != tc.movie.packets || info.Length != tc.dur*tc.movie.packets {
					t.Fatalf("got %v", info)
				}
				for i, f := range info.Frames {
					if f.Dur != tc.dur || f.Pos != i*tc.dur || f.Size != 100+7*i || d[f.Offset] != byte(i) || d[f.Offset+int64(f.Size)-1] != byte(i) {
						t.Fatalf("frame %d: %+v", i, f)
					}
				}
			})
		}
	})
	t.Run("reject", func(t *testing.T) {
		alac, surround, eight, alacSurround := lc, lc, lc, lc
		alac.noEsds, surround.channels, eight.bits, alacSurround.alac = true, 6, 8, alacCookie(44100, 6)
		for _, tc := range []struct {
			movie movie
			name  string
		}{
			{movie: alac, name: "alac-no-cookie"},
			{movie: alacSurround, name: "alac-six-channels"},
			{movie: surround, name: "six-channels"},
			{movie: eight, name: "8-bit"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if info, err := Parse(tc.movie.build()); err == nil {
					t.Errorf("parsed %v, want an error", info)
				}
			})
		}
	})
}

type rampBackend struct{ rate float64 }

type rampDecoder struct {
	ch     int
	packet int
	rate   float64
}

func (b rampBackend) Open(_ string, _ []byte, info *Info) (Decoder, error) {
	return &rampDecoder{ch: info.Channels, rate: b.rate}, nil
}

func (d *rampDecoder) Close() {}

func (d *rampDecoder) Decode(frames int) []int16 {
	pcm := make([]int16, frames*d.ch)
	for i := range pcm {
		pcm[i] = int16(d.packet*100 + i)
	}
	d.packet++
	return pcm
}

func (d *rampDecoder) Format() (float64, int, int) { return d.rate, 1024, d.ch }

func (d *rampDecoder) Reset(packet int) { d.packet = packet }

func (d *rampDecoder) SetOutputRate(int) error { return nil }

func TestDecodeFile(t *testing.T) {
	he := lc
	he.asc, he.dur = []byte{0x13, 0x90, 0x56, 0xe5, 0xa0}, 2048
	t.Run("timeline", func(t *testing.T) {
		for _, tc := range []struct {
			decoder float64
			dur     int
			movie   movie
			name    string
			rate    int
		}{
			{decoder: 44100, dur: 1024, movie: lc, name: "lc", rate: 44100},
			{decoder: 22050, dur: 1024, movie: he, name: "he-core", rate: 22050},
		} {
			t.Run(tc.name, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "x.m4a")
				if err := os.WriteFile(path, tc.movie.build(), 0o644); err != nil {
					t.Fatal(err)
				}
				d, err := DecodeFile(path, rampBackend{rate: tc.decoder})
				if err != nil {
					t.Fatal(err)
				}
				if d.Info.SampleRate != tc.rate || len(d.L) != tc.dur*tc.movie.packets {
					t.Fatalf("got %v, %d samples", d.Info, len(d.L))
				}
				for i := range d.L {
					p, k := i/tc.dur, i%tc.dur
					l, r := float32(int16(p*100+2*k))/32768, float32(int16(p*100+2*k+1))/32768
					if d.L[i] != l || d.R[i] != r {
						t.Fatalf("sample %d: %g %g, want %g %g", i, d.L[i], d.R[i], l, r)
					}
				}
			})
		}
	})
}
