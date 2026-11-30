package good

import "math"

type local struct{}

func (local) Log(x float64) float64 { return x }

func f(x float64) float64 {
	var math2 local
	return math.Sqrt(math.Abs(x)) + math.Floor(x) + math.FMA(x, x, x) + math.Copysign(x, -1) + math2.Log(x)
}
