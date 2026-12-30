package waveform

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/fp"
)

var (
	sqrt2Zoom  = math.Float64frombits(0x3ff6a09e667f3bcd)
	zoomSquash = math.Float64frombits(0x3e5f7d77e9c776bd)
)

// ! Apple libm tan(150π / sr) (ZoomViewMaker::create @10115af94) for the two rates the legacy analyzer runs at.
var zoomTan = map[int]uint64{44100: 0x3f85e29787b1e27b, 48000: 0x3f841b59cc829474}

type zoomEntry struct {
	color  int16
	height int16
}

// ! ZoomViewMaker (Analyzer+0x3af0), created with (sr, total, 150, normalize = true).
type zoomMaker struct {
	a1, a2, b0, b1, b2 float64
	blk                int
	entries            []zoomEntry
	peak               int16
	x                  [2]int16
	y                  [2]float64
}

func newZoomMaker(sr, total int) *zoomMaker {
	k := math.Float64frombits(zoomTan[sr])
	ks := float64(k * sqrt2Zoom)
	kk := float64(k * k)
	inv := 1.0 / (ks + 1.0 + kk)
	blk := sr / 150
	return &zoomMaker{
		a1:      float64((kk + kk - 2.0) * inv),
		a2:      float64((1.0 - ks + kk) * inv),
		b0:      float64(kk * inv),
		b1:      float64((kk + kk) * inv),
		b2:      float64(kk * inv),
		blk:     blk,
		entries: make([]zoomEntry, 0, (total+blk-1)/blk),
	}
}

func clampAbs16(v int32) int32 {
	if v < 0 {
		v = -v
	}
	return min(int32(uint32(v)&0xffff), 0x7fff)
}

func clampAbs32(v int32) int32 {
	u := uint32(v)
	if v < 0 {
		u = uint32(-v)
	}
	return int32(min(u, 0x7fff))
}

// ! analyzeZV @10115b3d8: block peak of the mono int16, a 150 Hz Butterworth low-pass of it, and the
// ! low-pass peak's share of the block peak in eighths as the colour.
func (z *zoomMaker) analyze(l, r []int16) {
	var hp, lp int32
	b0, b1, b2, a1, a2 := z.b0, z.b1, z.b2, z.a1, z.a2
	x2, x1 := z.x[0], z.x[1]
	y2, y1 := z.y[0], z.y[1]
	r = r[:len(l)]
	for i := range l {
		m := int16(fp.Fcvtzs32(float64((float64(r[i]) + float64(l[i])) * 0.5)))
		hp = max(hp, clampAbs16(int32(m)))
		y := float64(b0 * float64(m))
		y = fp.FMA(b1, float64(x1), y)
		y = fp.FMA(b2, float64(x2), y)
		y = fp.Fmsub(y1, a1, y)
		y = fp.Fmsub(y2, a2, y)
		x2, x1 = x1, m
		y2, y1 = y1, y
		lp = max(lp, clampAbs32(fp.Fcvtzs32(y)))
	}
	z.x[0], z.x[1] = x2, x1
	z.y[0], z.y[1] = y2, y1
	z.peak = max(z.peak, int16(hp))
	e := zoomEntry{color: 7, height: int16(hp)}
	if hp != 0 {
		ratio := float64(int16(lp)) / float64(int16(hp))
		for c, t := range [...]float64{0.875, 0.75, 0.625, 0.5, 0.375, 0.25, 0.125} {
			if ratio >= t {
				e.color = int16(c)
				break
			}
		}
	}
	z.entries = append(z.entries, e)
}

// ! putSample @10115b044, normalize branch: heights become (h·32767/max)² · 2^-25 (5 bits). The first
// ! count − (count&3 or 4) entries go through the NEON loop, which scales by 32767/max; the rest scale
// ! by 32767 and then 1/max.
func (z *zoomMaker) normalize() {
	n := len(z.entries)
	if z.peak == 0 {
		for i := range z.entries {
			z.entries[i].height = 0
		}
		return
	}
	mx := float64(z.peak)
	vec := 0
	if n > 4 {
		vec = n - 4
		if r := n & 3; r != 0 {
			vec = n - r
		}
	}
	s := 32767.0 / mx
	for i := range z.entries[:vec] {
		a := float64(int32(fp.Fcvtzs64(float64(float64(z.entries[i].height) * s))))
		z.entries[i].height = int16(fp.Fcvtzs64(float64(float64(a*a) * zoomSquash)))
	}
	inv := 1.0 / mx
	for i := vec; i < n; i++ {
		a := math.Trunc(float64(float64(float64(z.entries[i].height)*32767.0) * inv))
		z.entries[i].height = int16(fp.Fcvtzs32(float64(float64(a*a) * zoomSquash)))
	}
}

func (z *zoomMaker) run(l, r []int16) []byte {
	for p := 0; p < len(l); p += z.blk {
		e := min(p+z.blk, len(l))
		z.analyze(l[p:e], r[p:e])
	}
	z.normalize()
	out := make([]byte, len(z.entries))
	for i, e := range z.entries {
		out[i] = uint8(int32(float32(e.height)) | int32(e.color)<<5)
	}
	return out
}
