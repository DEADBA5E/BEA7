//go:build !arm64 && !amd64

package model

func kern4x16(acc *[64]float32, x []float32, offs []int32, w []float32, ldw int) {
	kern4x16Go(acc, x, offs, w, ldw)
}
