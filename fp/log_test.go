package fp

import (
	"math"
	"testing"
)

const logDigest = "740b17a5845e0835282901408b013b0266073053a3a7966bcde2382e506eaebb"

func TestLog(t *testing.T) {
	t.Run("bits", func(t *testing.T) {
		for _, tc := range []bitsCase{
			{"one", b64(Log(1)), 0},
			{"two", b64(Log(2)), 0x3fe62e42fefa39ef},
			{"e", b64(Log(math.E)), 0x3ff0000000000000},
			{"half", b64(Log(0.5)), 0xbfe62e42fefa39ef},
			{"near-one", b64(Log(1.2345)), 0x3fcaf71abe30f48f},
			{"below-one", b64(Log(0.987)), 0xbf8acc6f1f5fd940},
			{"1e-7", b64(Log(1e-7)), 0xc0301e3b843eaa73},
			{"3.9", b64(Log(3.9)), 0x3ff5c68f59a57181},
			{"max", b64(Log(math.MaxFloat64)), 0x40862e42fefa39ef},
			{"subnormal", b64(Log(f64(0x000123456789abcd))), 0xc0863851c6ee5d29},
			{"min-subnormal", b64(Log(f64(1))), 0xc0874385446d71c3},
			{"zero", b64(Log(0)), 0xfff0000000000000},
			{"negative", b64(Log(-1)), 0x7ff8000000000000},
			{"+inf", b64(Log(math.Inf(1))), 0x7ff0000000000000},
			{"nan", b64(Log(f64(0x7ff8000000000001))), 0x7ff8000000000001},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("digest", func(t *testing.T) {
		if got := digestOf(digestInputs(false, 1<<14), Log); got != "380d7b6edcc2c548f92d35c2327f4a28123b7839a0320d877062d8887da27dbc" {
			t.Errorf("digest %s", got)
		}
	})
	t.Run("full-digest", func(t *testing.T) {
		if testing.Short() {
			t.Skip("4M inputs")
		}
		if got := digestOf(digestInputs(false, 1<<22), Log); got != logDigest {
			t.Errorf("digest %s, want %s", got, logDigest)
		}
	})
}
