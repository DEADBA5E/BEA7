package model

// ! The caller guarantees x[offs[i]+15] for every i (offs ascending, checked in gemm.compute).
func kern4x16(acc *[64]float32, x []float32, offs []int32, w []float32, ldw int) {
	if noAsm || len(offs) == 0 {
		kern4x16Go(acc, x, offs, w, ldw)
		return
	}
	_ = w[3*ldw+len(offs)-1]
	_ = x[int(offs[len(offs)-1])+15]
	kern4x16NEON(acc, &x[0], &offs[0], len(offs), &w[0], ldw)
}

//go:noescape
func kern4x16NEON(acc *[64]float32, x *float32, offs *int32, n int, w *float32, ldw int)
