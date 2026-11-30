package bad

import . "math"

func g(x float64) float64 {
	return Log(x) + Sqrt(x) // want `math.Log is not bit-identical`
}
