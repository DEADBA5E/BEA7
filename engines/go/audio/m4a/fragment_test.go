package m4a

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/cockroachdb/errors"
)

type fragments struct {
	defaults  bool
	moofBase  bool
	otherTrak bool
	perMoof   int
}

func (f fragments) build(m movie) []byte {
	empty := m
	empty.packets = 0
	d := empty.build()
	d = d[:bytes.LastIndex(d, []byte("mdat"))-4]
	moov := bytes.Index(d, []byte("moov")) - 4
	trak := bytes.Index(d, []byte("trak")) - 4
	tkhd := box("tkhd", u32s(0, 0, 0, 7))
	trex := box("mvex", box("trex", u32s(0, 7, 1, m.dur, 100, 0)))
	d = append(d[:trak+8:trak+8], append(tkhd, append(d[trak+8:], trex...)...)...)
	binary.BigEndian.PutUint32(d[trak:], binary.BigEndian.Uint32(d[trak:])+uint32(len(tkhd)))
	binary.BigEndian.PutUint32(d[moov:], uint32(len(d)-moov))
	for first := 0; first < m.packets; first += f.perMoof {
		n := min(f.perMoof, m.packets-first)
		var payload, samples []byte
		for i := first; i < first+n; i++ {
			size := 100 + 7*i
			if f.defaults {
				size = 100
			} else {
				samples = append(samples, u32s(m.dur, uint32(size), 0)...)
			}
			payload = append(payload, bytes.Repeat([]byte{byte(i)}, size)...)
		}
		moof := func(offset uint32) []byte {
			flags, head := uint32(trunDataOffset|trunDuration|trunSize|trunFlags), u32s(tfhdBaseIsMoof, 7)
			if f.defaults {
				flags = trunDataOffset
			}
			if !f.moofBase {
				head = u32s(tfhdBaseOffset, 7, 0, uint32(len(d)))
			}
			var other []byte
			if f.otherTrak {
				other = box("traf", box("tfhd", u32s(tfhdBaseIsMoof, 9)), box("trun", u32s(trunDataOffset, 1, 0)))
			}
			return box("moof", box("mfhd", u32s(0, 1)), other, box("traf", box("tfhd", head), box("trun", u32s(flags, uint32(n), offset), samples)))
		}
		d = append(d, append(moof(uint32(len(moof(0))+8)), box("mdat", payload)...)...)
	}
	return d
}

func TestFragments(t *testing.T) {
	sbr := lc
	sbr.asc, sbr.timescale = hierarchical(), 22050
	t.Run("frames", func(t *testing.T) {
		for _, tc := range []struct {
			dur       int
			fragments fragments
			movie     movie
			name      string
		}{
			{dur: 1024, fragments: fragments{moofBase: true, perMoof: 4}, movie: lc, name: "moof-base"},
			{dur: 1024, fragments: fragments{perMoof: 3}, movie: lc, name: "absolute-base"},
			{dur: 1024, fragments: fragments{defaults: true, moofBase: true, perMoof: 4}, movie: lc, name: "track-defaults"},
			{dur: 1024, fragments: fragments{moofBase: true, otherTrak: true, perMoof: 4}, movie: lc, name: "other-track"},
			{dur: 2048, fragments: fragments{moofBase: true, perMoof: 10}, movie: sbr, name: "sbr"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				d := tc.fragments.build(tc.movie)
				info, err := Parse(d)
				if err != nil {
					t.Fatal(err)
				}
				if len(info.Frames) != tc.movie.packets || info.Length != tc.dur*tc.movie.packets || info.MaxDur != tc.dur {
					t.Fatalf("got %v", info)
				}
				for i, f := range info.Frames {
					size := 100 + 7*i
					if tc.fragments.defaults {
						size = 100
					}
					if f.Dur != tc.dur || f.Pos != i*tc.dur || f.Size != size || d[f.Offset] != byte(i) || d[f.Offset+int64(size)-1] != byte(i) {
						t.Fatalf("frame %d: %+v", i, f)
					}
				}
			})
		}
	})
	t.Run("reject", func(t *testing.T) {
		good := fragments{moofBase: true, perMoof: 4}.build(lc)
		run := bytes.Index(good, []byte("trun"))
		edit := func(at int, v uint32) []byte {
			d := bytes.Clone(good)
			binary.BigEndian.PutUint32(d[at:], v)
			return d
		}
		farBase := fragments{perMoof: 4}.build(lc)
		tfhd, trun := bytes.Index(farBase, []byte("tfhd")), bytes.Index(farBase, []byte("trun"))
		binary.BigEndian.PutUint64(farBase[tfhd+12:], 1<<63-1)
		binary.BigEndian.PutUint32(farBase[trun+12:], 0)
		for name, d := range map[string][]byte{
			"base-overflow":  farBase,
			"offset-outside": edit(run+12, 0x7fffffff),
			"sample-count":   edit(run+8, 0xffffffff),
			"sample-size":    edit(run+20, 0xffffffff),
		} {
			t.Run(name, func(t *testing.T) {
				if info, err := Parse(d); !errors.Is(err, errFragment) {
					t.Errorf("parsed %v, %v, want errFragment", info, err)
				}
			})
		}
	})
	t.Run("truncated", func(t *testing.T) {
		d := fragments{moofBase: true, perMoof: 4}.build(lc)
		for n := range d {
			_, _ = Parse(d[:n])
		}
	})
}
