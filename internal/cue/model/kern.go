package model

import (
	"os"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

const EnvNoAsm = "RB_GOMODEL_NOASM"

var noAsm = os.Getenv(EnvNoAsm) != ""

func fma32(a, b, c float32) float32 { return fp.FMA32(a, b, c) }

// ! The 4x16 MLAS micro-kernel block: acc[r][j] is a fused float32 chain from zero over i, in i
// ! order, of w[r*ldw+i] * x[offs[i]+j]. The NEON FMLA and AVX VFMADD231PS kernels are IEEE fused
// ! single precision, so they give the same bits as this loop.
func kern4x16Go(acc *[64]float32, x []float32, offs []int32, w []float32, ldw int) {
	*acc = [64]float32{}
	for i, o := range offs {
		xs := x[o : o+16]
		for r := 0; r < 4; r++ {
			wr := w[r*ldw+i]
			a := acc[r*16 : r*16+16]
			for j, v := range xs {
				a[j] = fp.FMA32(wr, v, a[j])
			}
		}
	}
}
