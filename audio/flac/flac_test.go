package flac

import (
	"bytes"
	"testing"

	mflac "github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
)

func encode(t *testing.T, bits uint8, rate uint32, channels [][]int32) []byte {
	t.Helper()
	n := len(channels[0])
	var b bytes.Buffer
	info := &meta.StreamInfo{BitsPerSample: bits, BlockSizeMax: 4096, BlockSizeMin: 4096, NChannels: uint8(len(channels)), NSamples: uint64(n), SampleRate: rate}
	enc, err := mflac.NewEncoder(&b, info)
	if err != nil {
		t.Fatal(err)
	}
	layout := map[int]frame.Channels{1: frame.ChannelsMono, 2: frame.ChannelsLR, 3: frame.ChannelsLRC}[len(channels)]
	for num, start := 0, 0; start < n; num, start = num+1, start+4096 {
		end := min(start+4096, n)
		f := &frame.Frame{Header: frame.Header{BitsPerSample: bits, BlockSize: uint16(end - start), Channels: layout, HasFixedBlockSize: true, Num: uint64(num), SampleRate: rate}}
		for _, c := range channels {
			f.Subframes = append(f.Subframes, &frame.Subframe{NSamples: end - start, Samples: c[start:end], SubHeader: frame.SubHeader{Pred: frame.PredVerbatim}})
		}
		if err := enc.WriteFrame(f); err != nil {
			t.Fatal(err)
		}
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func ramp(n int, step, limit int32) []int32 {
	s := make([]int32, n)
	v := -limit
	for i := range s {
		s[i] = v
		v += step
		switch {
		case v >= limit:
			v -= 2 * limit
		case v < -limit:
			v += 2 * limit
		}
	}
	return s
}

func TestDecode(t *testing.T) {
	t.Run("samples", func(t *testing.T) {
		for _, tc := range []struct {
			bits     uint8
			channels [][]int32
			name     string
			rate     uint32
		}{
			{bits: 16, channels: [][]int32{ramp(9000, 37, 1<<15), ramp(9000, -91, 1<<15)}, name: "16-bit-stereo", rate: 44100},
			{bits: 24, channels: [][]int32{ramp(5000, 4099, 1<<23), ramp(5000, 777, 1<<23)}, name: "24-bit-stereo", rate: 96000},
			{bits: 16, channels: [][]int32{ramp(6000, 13, 1<<15)}, name: "16-bit-mono", rate: 48000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				l, r, rate, err := Decode(bytes.NewReader(encode(t, tc.bits, tc.rate, tc.channels)))
				if err != nil {
					t.Fatal(err)
				}
				if rate != int(tc.rate) || len(l) != len(tc.channels[0]) {
					t.Fatalf("rate %d, %d samples", rate, len(l))
				}
				scale := float32(1) / float32(int32(1)<<(tc.bits-1))
				last := tc.channels[len(tc.channels)-1]
				for i := range l {
					if l[i] != float32(tc.channels[0][i])*scale || r[i] != float32(last[i])*scale {
						t.Fatalf("sample %d: %g %g", i, l[i], r[i])
					}
				}
			})
		}
	})
	t.Run("reject", func(t *testing.T) {
		for _, tc := range []struct {
			data func(*testing.T) []byte
			name string
		}{
			{data: func(t *testing.T) []byte {
				return encode(t, 16, 44100, [][]int32{ramp(100, 1, 9), ramp(100, 1, 9), ramp(100, 1, 9)})
			}, name: "three-channels"},
			{data: func(*testing.T) []byte { return []byte("RIFF\x00\x00\x00\x00WAVE") }, name: "not-flac"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if _, _, _, err := Decode(bytes.NewReader(tc.data(t))); err == nil {
					t.Error("decoded, want an error")
				}
			})
		}
	})
}
