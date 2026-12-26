package alac

import (
	"encoding/binary"
	"github.com/cockroachdb/errors"
	"testing"
)

func cookie(frameLength uint32, bits, channels uint8) []byte {
	b := binary.BigEndian.AppendUint32(nil, frameLength)
	b = append(b, 0, bits, 40, 10, 14, channels)
	b = binary.BigEndian.AppendUint16(b, 255)
	return binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(b, 0), 0), 44100)
}

func atom(typ string, body []byte) []byte {
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(12+len(body))), typ...), append(make([]byte, 4), body...)...)
}

func TestConfig(t *testing.T) {
	want := Config{BitDepth: 24, FrameLength: 4096, KB: 14, MB: 10, MaxRun: 255, NumChannels: 2, PB: 40, SampleRate: 44100}
	t.Run("parse", func(t *testing.T) {
		bare := cookie(4096, 24, 2)
		frma := append(append(binary.BigEndian.AppendUint32(nil, 12), "frmaalac"...), atom("alac", bare)...)
		for _, tc := range []struct {
			cookie []byte
			name   string
		}{
			{cookie: bare, name: "bare"},
			{cookie: atom("alac", bare), name: "alac-atom"},
			{cookie: frma, name: "frma-atom"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got, err := ParseConfig(tc.cookie); err != nil || got != want {
					t.Errorf("got %+v, %v", got, err)
				}
			})
		}
	})
	t.Run("reject", func(t *testing.T) {
		v1 := cookie(4096, 16, 2)
		v1[4] = 1
		for _, tc := range []struct {
			cookie []byte
			name   string
		}{
			{cookie: cookie(4096, 16, 2)[:23], name: "short"},
			{cookie: v1, name: "version-1"},
			{cookie: cookie(4096, 8, 2), name: "8-bit"},
			{cookie: cookie(4096, 16, 0), name: "no-channels"},
			{cookie: cookie(4096, 16, 9), name: "nine-channels"},
			{cookie: cookie(0, 16, 2), name: "empty-frames"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if c, err := ParseConfig(tc.cookie); !errors.Is(err, ErrConfig) {
					t.Errorf("parsed %+v, %v", c, err)
				}
			})
		}
	})
}

type bitWriter struct {
	b []byte
	n int
}

func (w *bitWriter) put(v uint32, n int) {
	for i := n - 1; i >= 0; i-- {
		if w.n%8 == 0 {
			w.b = append(w.b, 0)
		}
		if v>>uint(i)&1 != 0 {
			w.b[len(w.b)-1] |= 0x80 >> uint(w.n%8)
		}
		w.n++
	}
}

func (w *bitWriter) escape(tag uint32, bits int, frames ...[]int32) {
	w.put(tag, 3)
	w.put(0, 4+12)
	w.put(0b1001, 4)
	w.put(uint32(len(frames)), 32)
	for _, f := range frames {
		for _, s := range f {
			w.put(uint32(s), bits)
		}
	}
}

func decode(t *testing.T, cookie, packet []byte) []int32 {
	t.Helper()
	c, err := ParseConfig(cookie)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]int32, int(c.FrameLength)*int(c.NumChannels))
	n, err := NewDecoder(c).Decode(packet, out)
	if err != nil {
		t.Fatal(err)
	}
	return out[:n*int(c.NumChannels)]
}

func TestDecode(t *testing.T) {
	t.Run("rice", func(t *testing.T) {
		for _, tc := range []struct {
			bits     uint8
			channels int
			frames   int
			mixBits  uint32
			mixRes   int32
			name     string
			shifted  uint32
		}{
			{bits: 16, channels: 2, frames: 64, mixBits: 2, mixRes: 2, name: "stereo-16-mixed"},
			{bits: 16, channels: 2, frames: 64, name: "stereo-16"},
			{bits: 16, channels: 1, frames: 64, name: "mono-16"},
			{bits: 20, channels: 1, frames: 50, name: "mono-20-partial"},
			{bits: 20, channels: 2, frames: 64, mixBits: 2, mixRes: 1, name: "stereo-20-mixed"},
			{bits: 24, channels: 2, frames: 64, mixBits: 2, mixRes: 3, name: "stereo-24-shifted-mixed", shifted: 1},
			{bits: 24, channels: 2, frames: 64, name: "stereo-24"},
			{bits: 24, channels: 1, frames: 40, name: "mono-24-shifted-partial", shifted: 1},
			{bits: 32, channels: 2, frames: 64, mixBits: 2, mixRes: 2, name: "stereo-32-shifted-mixed", shifted: 2},
			{bits: 32, channels: 1, frames: 64, name: "mono-32-shifted", shifted: 2},
		} {
			t.Run(tc.name, func(t *testing.T) {
				want := signal(tc.frames, tc.channels, tc.bits)
				var w bitWriter
				w.compressed(want, tc.channels, 64, tc.bits, tc.shifted, tc.mixBits, tc.mixRes)
				w.put(7, 3)
				got := decode(t, cookie(64, tc.bits, uint8(tc.channels)), w.b)
				if len(got) != len(want) {
					t.Fatalf("%d samples, want %d", len(got), len(want))
				}
				for i := range got {
					if got[i] != want[i] {
						t.Fatalf("sample %d: %d, want %d", i, got[i], want[i])
					}
				}
			})
		}
	})
	t.Run("escape", func(t *testing.T) {
		for _, tc := range []struct {
			bits     uint8
			channels uint8
			name     string
			packet   func(*bitWriter)
			want     []int32
		}{
			{
				bits: 16, channels: 1, name: "mono-16",
				packet: func(w *bitWriter) { w.escape(0, 16, []int32{-32768}, []int32{32767}, []int32{-1}) },
				want:   []int32{-32768, 32767, -1},
			},
			{
				bits: 24, channels: 2, name: "stereo-24",
				packet: func(w *bitWriter) { w.escape(1, 24, []int32{-8388608, 8388607}, []int32{-2, 1}) },
				want:   []int32{-8388608, 8388607, -2, 1},
			},
			{
				bits: 20, channels: 3, name: "three-channels-20",
				packet: func(w *bitWriter) {
					w.escape(0, 20, []int32{-524288}, []int32{524287})
					w.escape(1, 20, []int32{1, -1}, []int32{-3, 3})
				},
				want: []int32{-524288, 1, -1, 524287, -3, 3},
			},
			{
				bits: 16, channels: 4, name: "missing-channels",
				packet: func(w *bitWriter) { w.escape(1, 16, []int32{5, 6}) },
				want:   []int32{5, 6, 0, 0},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var w bitWriter
				tc.packet(&w)
				w.put(7, 3)
				got := decode(t, cookie(16, tc.bits, tc.channels), w.b)
				if len(got) != len(tc.want) {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
				for i := range got {
					if got[i] != tc.want[i] {
						t.Fatalf("got %v, want %v", got, tc.want)
					}
				}
			})
		}
	})
	t.Run("corrupt", func(t *testing.T) {
		var stereo, long bitWriter
		stereo.compressed(signal(64, 2, 16), 2, 64, 16, 0, 2, 2)
		stereo.put(7, 3)
		long.escape(0, 16, make([][]int32, 65)...)
		for _, tc := range []struct {
			name   string
			packet []byte
		}{
			{name: "empty", packet: nil},
			{name: "truncated", packet: stereo.b[:len(stereo.b)/2]},
			{name: "header-only", packet: stereo.b[:4]},
			{name: "too-long", packet: long.b},
			{name: "coupling", packet: []byte{0x40, 0, 0, 0}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				c, _ := ParseConfig(cookie(64, 16, 2))
				if n, err := NewDecoder(c).Decode(tc.packet, make([]int32, 128)); !errors.Is(err, ErrCorrupt) {
					t.Errorf("decoded %d frames, %v", n, err)
				}
			})
		}
	})
}

func signal(frames, ch int, bits uint8) []int32 {
	out := make([]int32, frames*ch)
	x := uint32(12345)
	for i := range out {
		f := i / ch
		x = x*1664525 + 1013904223
		switch {
		case f < 12 || f >= 36 && f < 39:
		case f == 30:
			out[i] = int32(uint32(1)<<(bits-1) - 1)
		case f == 31:
			out[i] = -1 << (bits - 1)
		default:
			out[i] = int32(x) >> (32 - uint32(bits) + uint32(f%4)*3)
		}
	}
	return out
}

func (w *bitWriter) code(n, m, k, escapeBits uint32) {
	pre, rem := n/m, n%m
	if pre >= maxPrefix32 {
		w.put(1<<maxPrefix32-1, maxPrefix32)
		w.put(n, int(escapeBits))
		return
	}
	w.put(1<<pre-1, int(pre))
	w.put(0, 1)
	if rem == 0 {
		w.put(0, int(k)-1)
	} else {
		w.put(rem+1, int(k))
	}
}

func (w *bitWriter) rice(vals []int32, maxBits uint32) {
	const pb, kb = 40, 14
	mb, zmode := uint32(10), uint32(0)
	for c := 0; c < len(vals); {
		k := min(lg3a(mb>>qbShift), kb)
		nd := uint32(2 * vals[c])
		if vals[c] < 0 {
			nd = uint32(-2*vals[c] - 1)
		}
		n := nd - zmode
		w.code(n, 1<<k-1, k, maxBits)
		c++
		mb = pb*(n+zmode) + mb - pb*mb>>qbShift
		if n > nMaxMean {
			mb = nMeanClamped
		}
		zmode = 0
		if mb<<mmulShift < qb && c < len(vals) {
			zmode = 1
			k := lead(mb) - bitOff + (mb+moff)>>mdenShift
			run := 0
			for c+run < len(vals) && vals[c+run] == 0 {
				run++
			}
			w.code(uint32(run), (1<<k-1)&(1<<kb-1), k, maxDatatype)
			c += run
			mb = 0
		}
	}
}

func (w *bitWriter) compressed(s []int32, ch, frameLength int, bits uint8, shifted, mixBits uint32, mixRes int32) {
	frames := len(s) / ch
	sh := shifted * 8
	tag, chanBits := uint32(0), uint32(bits)-sh
	if ch == 2 {
		tag, chanBits = 1, chanBits+1
	}
	w.put(tag, 3)
	w.put(0, 4+12)
	var partial uint32
	if frames < frameLength {
		partial = 1
	}
	w.put(partial<<3|shifted<<1, 4)
	if partial != 0 {
		w.put(uint32(frames), 32)
	}
	w.put(mixBits, 8)
	w.put(uint32(uint8(mixRes)), 8)
	for range ch {
		w.put(9, 8)
		w.put(4<<5, 8)
	}
	if shifted != 0 {
		for _, x := range s {
			w.put(uint32(x)&(1<<sh-1), int(sh))
		}
	}
	u, v := make([]int32, frames), make([]int32, frames)
	for f := range frames {
		if ch == 1 {
			u[f] = s[f] >> sh
			continue
		}
		l, r := s[2*f]>>sh, s[2*f+1]>>sh
		u[f], v[f] = l, r
		if mixRes != 0 {
			v[f] = l - r
			u[f] = r + mixRes*v[f]>>mixBits
		}
	}
	w.rice(u, chanBits)
	if ch == 2 {
		w.rice(v, chanBits)
	}
}

func BenchmarkDecode(b *testing.B) {
	var w bitWriter
	w.compressed(signal(4096, 2, 16), 2, 4096, 16, 0, 2, 2)
	w.put(7, 3)
	c, _ := ParseConfig(cookie(4096, 16, 2))
	d := NewDecoder(c)
	out := make([]int32, 2*int(c.FrameLength))
	for b.Loop() {
		if _, err := d.Decode(w.b, out); err != nil {
			b.Fatal(err)
		}
	}
}
