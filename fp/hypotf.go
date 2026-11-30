package fp

import "math"

// ! Apple hypotf: sqrt of x*x + y*y in double (both squares exact, the sum rounded once), then
// ! rounded to float.
func Hypotf(x, y float32) float32 {
	if math.IsInf(float64(x), 0) || math.IsInf(float64(y), 0) {
		return float32(math.Inf(1))
	}
	dx, dy := float64(x), float64(y)
	return float32(math.Sqrt(float64(dx*dx) + float64(dy*dy)))
}
