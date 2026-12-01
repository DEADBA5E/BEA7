package bad

import (
	"math"
	m "math"
)

var logOf = math.Log // want `math.Log is not bit-identical`

func f(x float64) float64 {
	s, c := math.Sincos(x)                            // want `math.Sincos is not bit-identical`
	return math.Exp(x) + m.Pow(x, 2) + s*c + logOf(x) // want `math.Exp is not bit-identical` `math.Pow is not bit-identical`
}
