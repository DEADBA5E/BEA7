// ! SPDX-License-Identifier: Apache-2.0
// ! Port of Apple's ALAC reference decoder (dp_dec.c, the adaptive FIR predictor), copyright 2011
// ! Apple Inc.; see LICENSE. Modified: translated to Go, the 4- and 8-tap loops fold into the
// ! general one (same arithmetic), and shift counts wrap at 32 as the hardware does.

package alac

func signOf(i int32) int32 { return int32(uint32(-i)>>31) | i>>31 }

func unpcBlock(pc, out []int32, num int, coefs []int16, numActive int, chanBits, denShift uint32) {
	chanShift := (32 - chanBits) & 31
	denHalf := int32(1) << ((denShift - 1) & 31)
	denShift &= 31
	out[0] = pc[0]
	if numActive == 0 {
		if num > 1 {
			copy(out[1:num], pc[1:num])
		}
		return
	}
	if numActive == 31 {
		prev := out[0]
		for j := 1; j < num; j++ {
			prev = (pc[j] + prev) << chanShift >> chanShift
			out[j] = prev
		}
		return
	}
	for j := 1; j <= numActive; j++ {
		out[j] = (pc[j] + out[j-1]) << chanShift >> chanShift
	}
	lim := numActive + 1
	coefs = coefs[:numActive]
	for j := lim; j < num; j++ {
		top := out[j-lim]
		w := out[j-lim+1 : j]
		var sum int32
		for k, c := range coefs {
			sum += int32(c) * (w[numActive-1-k] - top)
		}
		del := pc[j]
		del0 := del
		sg := signOf(del)
		del += top + (sum+denHalf)>>denShift
		out[j] = del << chanShift >> chanShift
		switch {
		case sg > 0:
			for k := numActive - 1; k >= 0; k-- {
				dd := top - w[numActive-1-k]
				sgn := signOf(dd)
				coefs[k] -= int16(sgn)
				del0 -= int32(numActive-k) * (sgn * dd >> denShift)
				if del0 <= 0 {
					break
				}
			}
		case sg < 0:
			for k := numActive - 1; k >= 0; k-- {
				dd := top - w[numActive-1-k]
				sgn := signOf(dd)
				coefs[k] += int16(sgn)
				del0 -= int32(numActive-k) * (-sgn * dd >> denShift)
				if del0 >= 0 {
					break
				}
			}
		}
	}
}
