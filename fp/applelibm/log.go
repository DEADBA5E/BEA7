//go:build darwin && arm64 && cgo

package applelibm

/*
#include <math.h>
static void log_slice(const double *x, double *y, long n) { for (long i = 0; i < n; i++) y[i] = log(x[i]); }
*/
import "C"
import "unsafe"

func LogSlice(x, y []float64) {
	if len(x) > 0 {
		C.log_slice((*C.double)(unsafe.Pointer(&x[0])), (*C.double)(unsafe.Pointer(&y[0])), C.long(len(x)))
	}
}
