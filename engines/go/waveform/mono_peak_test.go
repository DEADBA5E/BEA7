package waveform

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/fp"
)

// ! The detectors, which take runs of quiet samples at once, against their one-sample-at-a-time forms.
func TestPeakRuns(t *testing.T) {
	t.Run("detectors", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			run  func(*testing.T)
		}{
			{name: "bursts", run: testPeakBursts},
			{name: "decay-start", run: testPeakDecayStart},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.run(t) })
		}
	})
}

// ! Bursts and silences long enough to decay the level, and last blocks of every alignment.
func testPeakBursts(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 13))
	for trial := range 400 {
		sr := []int{44100, 48000}[trial%2]
		blk := sr / 75
		total := 1 + rng.IntN(600*blk)
		if trial%3 == 0 {
			total -= total % blk
			total = max(total, blk)
		}
		x := make([]float32, total)
		for i := 0; i < total; {
			n := 1 + rng.IntN(1<<rng.IntN(20))
			amp := []float32{0, 0.009, 0.02, 100, 327.68, 400, 3000, 30000}[rng.IntN(8)]
			sparse := rng.IntN(2) == 0
			for ; n > 0 && i < total; n, i = n-1, i+1 {
				if !sparse || rng.IntN(5000) == 0 {
					x[i] = amp * rng.Float32()
				}
				if rng.IntN(2000) == 0 {
					x[i] = amp
				}
			}
		}
		comparePeaks(t, fmt.Sprint("trial ", trial), sr, x)
	}
}

// ! One peak and then silence, at every offset in a block, so that the sample where the level starts to decay, long
// ! after a peak, falls everywhere in a block.
func testPeakDecayStart(t *testing.T) {
	for _, sr := range []int{44100, 48000} {
		for at := range sr/75 + 8 {
			x := make([]float32, sr*19/10)
			x[at] = 1000
			for i := at + sr*17/10; i < len(x); i += 97 {
				x[i] = 1000 * 0.75 * float32(0.9938303)
			}
			comparePeaks(t, fmt.Sprint(sr, " peak at ", at), sr, x)
		}
	}
}

func comparePeaks(t *testing.T, name string, sr int, x []float32) {
	t.Helper()
	blk, total := sr/75, len(x)
	got, want := newLoudMaker(sr, total), newLoudMaker(sr, total)
	for g := range 3 {
		var d, d9, rd, rd9 detector
		for p := 0; p < total; p += blk {
			b := x[p:min(p+blk, total)]
			n, rn := got.peakDetect(b, got.peaks[g], &d, g), want.refPeakDetect(b, want.peaks[g], &rd, g)
			n9, rn9 := got.peakDetect900(b, got.peaks[g], &d9, g), want.refPeakDetect900(b, want.peaks[g], &rd9, g)
			held := func(m *loudMaker, i int64) peak { return m.peaks[g][min(i, peakCap-1)] }
			if n != rn || n9 != rn9 || d != rd || d9 != rd9 || held(got, n) != held(want, rn) || held(got, n9) != held(want, rn9) {
				t.Fatalf("%s band %d block %d: %d %d %+v %+v, want %d %d %+v %+v", name, g, p/blk, n, n9, d, d9, rn, rn9, rd, rd9)
			}
		}
		if !slices.Equal(got.peaks[g], want.peaks[g]) {
			t.Fatalf("%s band %d: peaks differ", name, g)
		}
	}
}

func (m *loudMaker) refLast(n, j int64, d *detector) bool {
	return (m.blk == n && d.blocks*n+j == m.total-1) || (m.blk > n && d.blocks*m.blk+j == m.total-1)
}

func (m *loudMaker) refPeakDetect(x []float32, p []peak, d *detector, typ int) int64 {
	n := int64(len(x))
	k := float32(0.75)
	if typ == 2 {
		k = kSnare
	}
	i, c := int64(d.idx), d.count
	cur := float32(0.75)
	if i < 1 {
		cur = p[0].v
	} else if i < peakCap {
		cur = p[i].v
	}
	var dec int64
	for j := int64(0); j < n; j++ {
		c++
		v := x[j]
		switch {
		case p[0].v == floorPD:
			if float64(v) <= floorPDd {
				break
			}
			p[0].v, p[0].a, p[0].b = v, c, 0
			c = 0
			if typ == 0 {
				d.onset = true
			}
			i, cur = 1, v
		case (float64(cur) > floorPDd && v >= cur*k) || (float64(cur) <= floorPDd && float64(v) >= floorPDd):
			if !(m.short <= float64(c)) {
				if v <= cur {
					break
				}
				if i < peakCap {
					p[i].b = c
				}
				cur = v
				break
			}
			if i < peakCap {
				p[i].a = c
			}
			if typ == 0 {
				d.onset = true
			}
			if i < 1 {
				return 0
			}
			if i <= peakCap {
				p[i-1].v = cur
			}
			c, dec, cur = 0, 0, v
			i++
		case m.long >= float64(c):
			dec = 0
		default:
			if dec++; dec < m.decayN {
				break
			}
			dec = 0
			if cur *= decayF; !(float64(cur) > floorPDd) {
				cur = floorPD
			}
		}
		if m.refLast(n, j, d) {
			if i < peakCap {
				p[i].v, p[i].a = cur, c
			}
			i++
			d.done = 1
		}
	}
	if i < peakCap {
		p[i].v = cur
	}
	d.count, d.idx = c, int32(i)
	d.blocks++
	return i
}

func (m *loudMaker) refPeakDetect900(x []float32, p []peak, d *detector, typ int) int64 {
	n := int64(len(x))
	k := float32(0.75)
	if typ == 2 {
		k = kSnare
	}
	i, c := int64(d.idx), d.count
	var cur float32
	if i < 1 {
		cur = p[0].v900
	} else if i < peakCap {
		cur = p[i].v900
	}
	var dec int64
	var acc float32
	for j := int64(0); j < n; j++ {
		c++
		v := fp.Fmaxnm32(x[j], acc)
		if c&3 != 0 && !(m.blk > n && d.blocks*m.blk+j == m.total-1) {
			acc = v
			continue
		}
		nv := cur
		switch {
		case p[0].v900 == floorPD:
			if v > floor900 {
				c = 0
				p[0].v900 = v
				i, nv = 1, v
			}
		case (cur > floor900 && v >= cur*k) || (cur <= floor900 && v >= floor900):
			if !(m.short <= float64(c)) {
				if v > cur {
					nv = v
				}
				break
			}
			if i < peakCap {
				p[i].v900 = cur
			}
			c, dec, nv = 0, 0, v
			i++
		case m.long >= float64(c):
			dec = 0
		default:
			if dec += 4; dec >= m.decayN {
				dec = 0
				nv = fp.Fmaxnm32(cur*decayF, floor900)
			}
		}
		acc = 0
		if m.refLast(n, j, d) {
			if i < peakCap {
				p[i].v900 = nv
			}
			i++
			d.done = 1
		}
		cur = nv
	}
	if i < peakCap {
		p[i].v900 = cur
	}
	d.count, d.idx = c, int32(i)
	d.blocks++
	return i
}
