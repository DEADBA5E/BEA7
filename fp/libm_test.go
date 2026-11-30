package fp

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
	"slices"
	"testing"
)

func TestLibm(t *testing.T) {
	t.Run("Logf", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"one", b32(Logf(1)), 0},
			{"two", b32(Logf(2)), 0x3f317218},
			{"half", b32(Logf(0.5)), 0xbf317218},
			{"1e-30", b32(Logf(1e-30)), 0xc28a27b5},
			{"max", b32(Logf(math.MaxFloat32)), 0x42b17218},
			{"min-subnormal", b32(Logf(f32(1))), 0xc2ce8ed0},
			{"exception-subnormal", b32(Logf(f32(0x2f4de))), 0xc2b6358a},
			{"exception-mid", b32(Logf(f32(0x3f7fa6b5))), 0xbab2b52d},
			{"exception-last", b32(Logf(f32(0x7f6cd440))), 0x42b14a3d},
			{"zero", b32(Logf(0)), 0xff800000},
			{"-zero", b32(Logf(f32(0x80000000))), 0xff800000},
			{"negative", b32(Logf(-1)), 0x7fc00000},
			{"+inf", b32(Logf(f32(0x7f800000))), 0x7f800000},
			{"nan", b32(Logf(f32(0x7fc00001))), 0x7fc00001},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("LogfFTZ", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"subnormal", b32(LogfFTZ(f32(0x2f4de))), 0xff800000},
			{"-subnormal", b32(LogfFTZ(f32(0x80000001))), 0xff800000},
			{"normal", b32(LogfFTZ(f32(0x00800000))), 0xc2aeac50},
			{"exception", b32(LogfFTZ(f32(0x3f7fa6b5))), 0xbab2b52d},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("LogFixed", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"one", b64(LogFixed(1)), 0},
			{"ten", b64(LogFixed(10)), 0x40026bb1bbb55516},
			{"sample-rate", b64(LogFixed(44100)), 0x40256370281281e3},
			{"1e-300", b64(LogFixed(1e-300)), 0xc085963447f87fb5},
			{"subnormal", b64(LogFixed(5e-324)), 0xc0874385446d71c3},
			{"zero", b64(LogFixed(0)), 0xfff0000000000000},
			{"negative", b64(LogFixed(-1)), 0x7ff8000000000001},
			{"+inf", b64(LogFixed(math.Inf(1))), 0x7ff0000000000000},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("Expf", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"zero", b32(Expf(0)), 0x3f800000},
			{"one", b32(Expf(1)), 0x402df854},
			{"-one", b32(Expf(-1)), 0x3ebc5ab2},
			{"0.1", b32(Expf(0.1)), 0x3f8d763e},
			{"88.7", b32(Expf(88.7)), 0x7f7a37fc},
			{"89", b32(Expf(89)), 0x7f800000},
			{"-87.5", b32(Expf(-87.5)), 0x6cb2bc},
			{"-100", b32(Expf(-100)), 0x1b},
			{"-104", b32(Expf(-104)), 0},
			{"-200", b32(Expf(-200)), 0},
			{"128", b32(Expf(128)), 0x7f800000},
			{"subnormal", b32(Expf(f32(1))), 0x3f800000},
			{"-inf", b32(Expf(f32(0xff800000))), 0},
			{"-nan", b32(Expf(f32(0xffc00000))), 0xffc00000},
			{"nan", b32(Expf(f32(0x7fc00000))), 0x7fc00000},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("ExpfFTZ", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"subnormal", b32(ExpfFTZ(f32(0x80000001))), 0x3f800000},
			{"-87.5", b32(ExpfFTZ(-87.5)), 0},
			{"-100", b32(ExpfFTZ(-100)), 0},
			{"-87", b32(ExpfFTZ(-87)), 0xb33687},
			{"two", b32(ExpfFTZ(2)), 0x40ec7326},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("Sincosf", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"0.5", pair(Sincosf(0.5)), 0x3ef577443f60a940},
			{"one", pair(Sincosf(1)), 0x3f576aa43f0a5140},
			{"pi", pair(Sincosf(3.14159)), 0x362a2217bf800000},
			{"-7.25", pair(Sincosf(-7.25)), 0xbf52b56e3f11637b},
			{"100", pair(Sincosf(100)), 0xbf01a12e3f5cc0ee},
			{"130", pair(Sincosf(130)), 0xbf6e1b6cbebc0d9c},
			{"200", pair(Sincosf(200)), 0xbf5f90693ef970aa},
			{"1e6", pair(Sincosf(1e6)), 0xbeb332593f6fcefd},
			{"max", pair(Sincosf(math.MaxFloat32)), 0xbf0599b33f5a5f96},
			{"1e-5", pair(Sincosf(1e-5)), 0x3727c5ac3f800000},
			{"-zero", pair(Sincosf(f32(0x80000000))), 0x800000003f800000},
			{"subnormal", pair(Sincosf(f32(5))), 0x53f800000},
			{"+inf", pair(Sincosf(f32(0x7f800000))), 0x7fc000007fc00000},
			{"nan", pair(Sincosf(f32(0x7fc00000))), 0x7fc000007fc00000},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("Hypotf", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"3-4", b32(Hypotf(3, 4)), 0x40a00000},
			{"1-1", b32(Hypotf(1, 1)), 0x3fb504f3},
			{"large", b32(Hypotf(3e38, 3e38)), 0x7f800000},
			{"tiny", b32(Hypotf(f32(1), f32(3))), 0x3},
			{"inf-nan", b32(Hypotf(f32(0xff800000), f32(0x7fc00000))), 0x7f800000},
			{"nan", b32(Hypotf(f32(0x7fc00000), 1)), 0x7fc00000},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("Log10", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"one", b64(Log10(1)), 0},
			{"ten", b64(Log10(10)), 0x3ff0000000000000},
			{"tenth", b64(Log10(0.1)), 0xbff0000000000000},
			{"two", b64(Log10(2)), 0x3fd34413509f79ff},
			{"near-one", b64(Log10(1.2345)), 0x3fb76bf5d9c18ff5},
			{"below-one", b64(Log10(0.987)), 0xbf7746e5b6e9c374},
			{"1e-12", b64(Log10(1e-12)), 0xc028000000000000},
			{"max", b64(Log10(math.MaxFloat64)), 0x40734413509f79ff},
			{"subnormal", b64(Log10(f64(0x000123456789abcd))), 0xc0734ccfbdc962f6},
			{"zero", b64(Log10(0)), 0xfff0000000000000},
			{"negative", b64(Log10(-1)), 0x7ff8000000000000},
			{"+inf", b64(Log10(math.Inf(1))), 0x7ff0000000000000},
			{"nan", b64(Log10(f64(0x7ff8000000000001))), 0x7ff8000000000001},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("Exp10", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"zero", b64(Exp10(0)), 0x3ff0000000000000},
			{"one", b64(Exp10(1)), 0x4024000000000000},
			{"-one", b64(Exp10(-1)), 0x3fb999999999999a},
			{"half", b64(Exp10(0.5)), 0x40094c583ada5b53},
			{"-12.3", b64(Exp10(-12.3)), 0x3d61a24b1437279c},
			{"308", b64(Exp10(308)), 0x7fe1ccf385ebc8a0},
			{"overflow", b64(Exp10(308.3)), 0x7ff0000000000000},
			{"subnormal", b64(Exp10(-310.5)), 0x5d23ccb7dce},
			{"-323.6", b64(Exp10(-323.6)), 0x1},
			{"underflow", b64(Exp10(-400)), 0},
			{"-inf", b64(Exp10(math.Inf(-1))), 0},
			{"nan", b64(Exp10(f64(0x7ff8000000000000))), 0x7ff8000000000000},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
}

func strideDigest(f func(x uint32, h []byte) []byte) string {
	h := sha256.New()
	var buf []byte
	for i := range uint32(1 << 16) {
		buf = f(i*65537+12345, buf[:0])
		h.Write(buf)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func digestOf(x []float64, f func(float64) float64) string {
	h := sha256.New()
	var b [8]byte
	for _, v := range x {
		binary.LittleEndian.PutUint64(b[:], math.Float64bits(f(v)))
		h.Write(b[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func TestSampleDigests(t *testing.T) {
	t.Run("float32", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			sum  func(x uint32, h []byte) []byte
			want string
		}{
			{"Expf", func(x uint32, h []byte) []byte {
				return binary.LittleEndian.AppendUint32(h, canon(Expf(f32(x))))
			}, "faafc575bb48de8ab4637f0a3c1a0403811f037841af78786e847bd1d7a2794b"},
			{"ExpfFTZ", func(x uint32, h []byte) []byte {
				return binary.LittleEndian.AppendUint32(h, canon(ExpfFTZ(f32(x))))
			}, "60e1a68277da3c0f76a91b6b0e366bd02411230d173af56d409b9ebbf039110f"},
			{"Hypotf", func(x uint32, h []byte) []byte {
				return binary.LittleEndian.AppendUint32(h, canon(Hypotf(f32(x), f32(x*2654435761))))
			}, "6055fd7e5fe66ad132b8b3f9386dfe27013520bd0e097921e633b04b36afd0c1"},
			{"Logf", func(x uint32, h []byte) []byte {
				return binary.LittleEndian.AppendUint32(h, canon(Logf(f32(x))))
			}, "33437edb36f91c2fee1e5f21540f89fe8a11b0472463cb70a887d76d78de4938"},
			{"LogfFTZ", func(x uint32, h []byte) []byte {
				return binary.LittleEndian.AppendUint32(h, canon(LogfFTZ(f32(x))))
			}, "e31ec9e69f91ff8f2879a65a80ba998a20be1b02698cf45e39633fbbe8cde910"},
			{"Sincosf", func(x uint32, h []byte) []byte {
				s, c := Sincosf(f32(x))
				return binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(h, canon(s)), canon(c))
			}, "16a04fcb04e0ffe4434bedd22fcb71e60ca44aaa083f0ee42c5f09a98cbd016c"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := strideDigest(tc.sum); got != tc.want {
					t.Errorf("digest %s, want %s", got, tc.want)
				}
			})
		}
	})
	t.Run("float64", func(t *testing.T) {
		for _, tc := range []struct {
			exp  bool
			f    func(float64) float64
			name string
			want string
		}{
			{exp: true, f: Exp10, name: "Exp10", want: "6c6ff74fe6a5397a6a2b939b91207826087ea784d5f8403673e0f537b1e3b3e0"},
			{exp: false, f: Log10, name: "Log10", want: "f2dc514e6b61d59bd9a9ea75d4bcc9c8f1858d06cfb241cbc01df3cbcb173400"},
			{exp: false, f: LogFixed, name: "LogFixed", want: "d1db674d3fc53f6b98cd772e39f2bf3c8dcc55d75a0e951270ff1ed219db4611"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := digestOf(digestInputs(tc.exp, 1<<14), tc.f); got != tc.want {
					t.Errorf("digest %s, want %s", got, tc.want)
				}
			})
		}
	})
}

func TestLogfExceptions(t *testing.T) {
	t.Run("table", func(t *testing.T) {
		for _, tc := range []struct {
			check func() bool
			name  string
		}{
			{check: func() bool { return len(logfExceptionX) == 13537 && len(logfExceptionR) == 13537 }, name: "count"},
			{check: func() bool { return slices.IsSorted(logfExceptionX) }, name: "sorted"},
			{check: func() bool {
				for i, x := range logfExceptionX {
					d := int64(logfExceptionR[i]) - int64(math.Float32bits(float32(log64(float64(f32(x))))))
					if d != 1 && d != -1 {
						return false
					}
				}
				return true
			}, name: "neighbours"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if !tc.check() {
					t.Error("logf exception table check failed")
				}
			})
		}
	})
}
