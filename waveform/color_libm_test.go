package waveform

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
	"testing"
)

// ! Expected bits and the digest were produced by Apple libsystem_m (macOS 26, arm64).
func TestLibm(t *testing.T) {
	t.Run("cos", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			want uint64
			x    uint64
		}{
			{name: "0", want: 0x3ff0000000000000, x: 0},
			{name: "0.5", want: 0x3fec1528065b7d50, x: 0x3fe0000000000000},
			{name: "0.785", want: 0x3fe6a2ecb934b59a, x: 0x3fe91eb851eb851f},
			{name: "1", want: 0x3fe14a280fb5068c, x: 0x3ff0000000000000},
			{name: "2", want: 0xbfdaa22657537205, x: 0x4000000000000000},
			{name: "3", want: 0xbfefae04be85e5d2, x: 0x4008000000000000},
			{name: "pi", want: 0xbff0000000000000, x: 0x400921fb54442d18},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := math.Float64bits(libmCos(f64(tc.x))); got != tc.want {
					t.Errorf("cos(%x) = %x, want %x", tc.x, got, tc.want)
				}
			})
		}
	})
	t.Run("cos-digest", func(t *testing.T) {
		for _, tc := range []struct {
			name, want string
		}{{name: "waveform-inputs", want: "9293bf72df45498432710ef7d05ada9c89968a4f366ad04ce9f1b474c0078374"}} {
			t.Run(tc.name, func(t *testing.T) {
				h := sha256.New()
				step := f64(0x3f1921fb54442d18)
				var b [8]byte
				for u := uint32(0); u <= 0x47000000; u += 4093 {
					binary.LittleEndian.PutUint64(b[:], math.Float64bits(libmCos(float64(float64(math.Float32frombits(u))*step))))
					h.Write(b[:])
				}
				for v := range 32768 {
					binary.LittleEndian.PutUint64(b[:], math.Float64bits(libmCos(float64(float64(v)*step))))
					h.Write(b[:])
				}
				if got := hex.EncodeToString(h.Sum(nil)); got != tc.want {
					t.Errorf("digest %s, want %s", got, tc.want)
				}
			})
		}
	})
	t.Run("sincos", func(t *testing.T) {
		for _, tc := range []struct {
			cos  uint64
			name string
			sin  uint64
			sr   uint64
		}{
			{cos: 0x3fd235b331d8f741, name: "9000-44100", sin: 0x3feead6834909b94, sr: 44100},
			{cos: 0x3fd87de2a6aea964, name: "9000-48000", sin: 0x3fed906bcf328d46, sr: 48000},
			{cos: 0xbfead19e2535aa95, name: "9000-22050", sin: 0x3fe175059bf0d427, sr: 22050},
		} {
			t.Run(tc.name, func(t *testing.T) {
				s, c := libmSincos(float64(float64(1/float64(tc.sr)) * filterSpecs[17].omega))
				if math.Float64bits(s) != tc.sin || math.Float64bits(c) != tc.cos {
					t.Errorf("sincos = %x %x, want %x %x", math.Float64bits(s), math.Float64bits(c), tc.sin, tc.cos)
				}
			})
		}
	})
}
