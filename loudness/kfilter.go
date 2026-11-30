package loudness

import (
	"math"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/fp"
)

type kFilter struct {
	a, b [5]float64
}

// ! Apple libm tan(0x1.4a4141dbaf1bap+12 / sr) and tan(0x1.df39763fa798bp+6 / sr), the
// ! pre-filter and RLB high-pass prewarps of ebur128_init; rechecked by kfilter_darwin_test.go.
var kTan = map[int][2]uint64{
	44100: {0x3fbed2583e83fa24, 0x3f664154798cb911},
	48000: {0x3fbc4bd06cc4cb8c, 0x3f64726b7f4e3487},
}

const (
	kHighArg  = 0x1.df39763fa798bp+6
	kInvQ     = 0x1.6a00eda24c22cp+0
	kInvQ2    = 0x1.ffaa533e0bf11p+0
	kShelfArg = 0x1.4a4141dbaf1bap+12
	kVbInvQ   = 0x1.c7a95abe25cafp+0
	kVh       = 0x1.95b9b16bf11c6p+0
)

// ! kWeighting transcribes ebur128_init's filter design as compiled (K/Q folded into K*(1/Q)).
func kWeighting(sr int) (kFilter, error) {
	t, ok := kTan[sr]
	if !ok {
		return kFilter{}, errors.Wrapf(ErrSampleRate, "%d Hz", sr)
	}
	k := math.Float64frombits(t[0])
	kq := float64(k * kInvQ)
	k2 := float64(k * k)
	inv := 1 / ((kq + 1) + k2)
	kv := float64(k * kVbInvQ)
	pb0 := float64(((kv + kVh) + k2) * inv)
	kk := k2 + k2
	pb1 := float64((kk - 2*kVh) * inv)
	pb2 := float64(((kVh - kv) + k2) * inv)
	pa1 := float64((kk - 2) * inv)
	pa2 := float64(((1 - kq) + k2) * inv)

	h := math.Float64frombits(t[1])
	h2 := float64(h * h)
	hq := float64(h * kInvQ2)
	den := (hq + 1) + h2
	ra1 := ((h2 + h2) - 2) / den
	ra2 := ((1 - hq) + h2) / den

	return kFilter{
		a: [5]float64{1, ra1 + pa1, fp.FMA(ra1, pa1, ra2+pa2), fp.FMA(ra2, pa1, float64(ra1*pa2)), float64(ra2 * pa2)},
		b: [5]float64{pb0, pb1 - (pb0 + pb0), (pb2 + pb0) - (pb1 + pb1), pb1 - (pb2 + pb2), pb2},
	}, nil
}
