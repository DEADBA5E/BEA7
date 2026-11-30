//go:build darwin && arm64 && cgo

package applelibm

/*
#include <math.h>
#include <stdint.h>
static void logf_range(uint32_t start, uint32_t n, uint32_t *out) {
	for (uint32_t i = 0; i < n; i++) { union { uint32_t u; float f; } a, r; a.u = start + i; r.f = logf(a.f); out[i] = r.u; }
}
static void expf_range(uint32_t start, uint32_t n, uint32_t *out) {
	for (uint32_t i = 0; i < n; i++) { union { uint32_t u; float f; } a, r; a.u = start + i; r.f = expf(a.f); out[i] = r.u; }
}
static void hypotf_vec(uint32_t n, const float *x, const float *y, float *out) {
	for (uint32_t i = 0; i < n; i++) out[i] = hypotf(x[i], y[i]);
}
static void sincosf_range(uint32_t start, uint32_t n, uint32_t *s, uint32_t *c) {
	for (uint32_t i = 0; i < n; i++) { union { uint32_t u; float f; } a, rs, rc; a.u = start + i; struct __float2 r = __sincosf_stret(a.f); rs.f = r.__sinval; rc.f = r.__cosval; s[i] = rs.u; c[i] = rc.u; }
}
static void cos_slice(const double *x, double *y, long n) { for (long i = 0; i < n; i++) y[i] = cos(x[i]); }
static void log10_slice(const double *x, double *y, long n) { for (long i = 0; i < n; i++) y[i] = log10(x[i]); }
static void exp10_slice(const double *x, double *y, long n) { for (long i = 0; i < n; i++) y[i] = __exp10(x[i]); }
static void sincos_stret(double x, double *s, double *c) { struct __double2 r = __sincos_stret(x); *s = r.__sinval; *c = r.__cosval; }
*/
import "C"
import "unsafe"

func Cos(x float64) float64 { return float64(C.cos(C.double(x))) }

func CosSlice(x, y []float64) {
	if len(x) > 0 {
		C.cos_slice((*C.double)(unsafe.Pointer(&x[0])), (*C.double)(unsafe.Pointer(&y[0])), C.long(len(x)))
	}
}

func Exp(x float64) float64 { return float64(C.exp(C.double(x))) }

func Exp10Slice(x, y []float64) {
	if len(x) > 0 {
		C.exp10_slice((*C.double)(unsafe.Pointer(&x[0])), (*C.double)(unsafe.Pointer(&y[0])), C.long(len(x)))
	}
}

func Exp2(x float64) float64 { return float64(C.exp2(C.double(x))) }

func Exp2f(x float32) float32 { return float32(C.exp2f(C.float(x))) }

func ExpfRange(start uint32, out []uint32) {
	if len(out) == 0 {
		return
	}
	C.expf_range(C.uint32_t(start), C.uint32_t(len(out)), (*C.uint32_t)(unsafe.Pointer(&out[0])))
}

func Hypotf(x, y, out []float32) {
	if len(out) == 0 {
		return
	}
	C.hypotf_vec(C.uint32_t(len(out)), (*C.float)(unsafe.Pointer(&x[0])), (*C.float)(unsafe.Pointer(&y[0])), (*C.float)(unsafe.Pointer(&out[0])))
}

func Log(x float64) float64 { return float64(C.log(C.double(x))) }

func Log10f(x float32) float32 { return float32(C.log10f(C.float(x))) }

func Log10Slice(x, y []float64) {
	if len(x) > 0 {
		C.log10_slice((*C.double)(unsafe.Pointer(&x[0])), (*C.double)(unsafe.Pointer(&y[0])), C.long(len(x)))
	}
}

func LogfRange(start uint32, out []uint32) {
	if len(out) == 0 {
		return
	}
	C.logf_range(C.uint32_t(start), C.uint32_t(len(out)), (*C.uint32_t)(unsafe.Pointer(&out[0])))
}

func Sin(x float64) float64 { return float64(C.sin(C.double(x))) }

func Sincos(x float64) (s, c float64) {
	var cs, cc C.double
	C.sincos_stret(C.double(x), &cs, &cc)
	return float64(cs), float64(cc)
}

func SincosfRange(start uint32, s, c []uint32) {
	if len(s) == 0 {
		return
	}
	C.sincosf_range(C.uint32_t(start), C.uint32_t(len(s)), (*C.uint32_t)(unsafe.Pointer(&s[0])), (*C.uint32_t)(unsafe.Pointer(&c[0])))
}

func Sinh(x float64) float64 { return float64(C.sinh(C.double(x))) }

func Tan(x float64) float64 { return float64(C.tan(C.double(x))) }

func Tanf(x float32) float32 { return float32(C.tanf(C.float(x))) }
