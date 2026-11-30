package phrase

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
)

type field struct {
	f    *float64
	f64  *[]float64
	i    *int
	ints *[]int
	m    *matrix
	name string
	u8   *[]uint8
}

func fieldsOf(d *features) []field {
	return []field{
		{f64: &d.LP16, name: "lp16"},
		{f64: &d.AllPow16, name: "allpow16"},
		{f64: &d.Pow16b, name: "pow16b"},
		{f64: &d.LowPeak, name: "lowpeak"},
		{m: &d.FFT1, name: "fft1"},
		{f64: &d.MidPeak, name: "midpeak"},
		{f64: &d.LowPeak2, name: "lowpeak2"},
		{name: "hihat", u8: &d.HiHat},
		{name: "rp_hp", u8: &d.RPHP},
		{f64: &d.LowLevel, name: "lowlevel"},
		{name: "rp2_hp", u8: &d.RP2HP},
		{f64: &d.LowPeak4, name: "lowpeak4"},
		{f64: &d.MidLevel, name: "midlevel"},
		{f64: &d.Band1, name: "band1"},
		{f64: &d.Band2, name: "band2"},
		{m: &d.FFT2, name: "fft2"},
		{f64: &d.LP16At40, name: "lp16_40"},
		{m: &d.IntroEnd, name: "introend"},
		{f64: &d.AllLevel, name: "alllevel"},
		{f64: &d.HighPeak32, name: "highpeak32"},
		{ints: &d.Beats8, name: "beats8"},
		{ints: &d.SnarePos, name: "snare_pos"},
		{i: &d.NumBeats, name: "se90"},
		{i: &d.IntroCols, name: "s10a8"},
		{i: &d.IntroFirst, name: "s10ac"},
		{i: &d.IntroFlag, name: "s10f0"},
		{i: &d.FirstMs, name: "s200"},
		{i: &d.BeatPos, name: "s204"},
		{i: &d.Dotted, name: "s208"},
		{i: &d.SnareCount, name: "s250"},
		{i: &d.SnareFirst, name: "s254"},
		{i: &d.BarPos, name: "s258"},
		{i: &d.Key, name: "sb0"},
		{i: &d.Total, name: "sb8"},
		{f: &d.BPM, name: "sa8"},
		{f: &d.FS, name: "s80"},
		{f: &d.FS8, name: "s90"},
	}
}

func (f field) append(b []byte) []byte {
	le := binary.LittleEndian
	floats := func(b []byte, v []float64) []byte {
		b = le.AppendUint64(b, uint64(len(v)))
		for _, x := range v {
			b = le.AppendUint64(b, math.Float64bits(x))
		}
		return b
	}
	switch {
	case f.f != nil:
		return le.AppendUint64(b, math.Float64bits(*f.f))
	case f.f64 != nil:
		return floats(b, *f.f64)
	case f.i != nil:
		return le.AppendUint64(b, uint64(*f.i))
	case f.ints != nil:
		b = le.AppendUint64(b, uint64(len(*f.ints)))
		for _, x := range *f.ints {
			b = le.AppendUint64(b, uint64(x))
		}
		return b
	case f.m != nil:
		b = le.AppendUint64(b, uint64(f.m.Rows))
		b = le.AppendUint64(b, uint64(f.m.Cols))
		return floats(b, f.m.Data)
	}
	b = le.AppendUint64(b, uint64(len(*f.u8)))
	return append(b, *f.u8...)
}

func digest(d *features) string {
	var b []byte
	for _, f := range fieldsOf(d) {
		b = f.append(b)
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func diffFeatures(got, want *features) []string {
	var out []string
	w := fieldsOf(want)
	for i, g := range fieldsOf(got) {
		gb, wb := g.append(nil), w[i].append(nil)
		if string(gb) == string(wb) {
			continue
		}
		n := min(len(gb), len(wb))
		k := 0
		for k < n && gb[k] == wb[k] {
			k++
		}
		out = append(out, fmt.Sprintf("%s (first difference at byte %d of %d/%d)", g.name, k, len(gb), len(wb)))
	}
	return out
}
