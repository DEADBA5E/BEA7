package bad

import "math/cmplx"

func h(z complex128) complex128 {
	return cmplx.Exp(z) + cmplx.Conj(z) // want `cmplx.Exp is not bit-identical`
}
