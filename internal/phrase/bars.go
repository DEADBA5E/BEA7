package phrase

import (
	"slices"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

func nbars4(m int) int {
	v := m + 4
	if v < 0 {
		return (m + 7) >> 2
	}
	return v >> 2
}

func sum4(a []float64, s int) float64 { return sum8(a[s : s+4]) }

func lowlevelB(ll []float64, bp int) ([]float64, []uint8) {
	m := len(ll) - bp
	nb := max(nbars4(m), 0)
	bars := make([]float64, nb)
	flag := make([]uint8, nb)
	if m+4 >= 12 {
		s := bp - 1
		for k := 0; k < max(nb, 3)-2; k++ {
			bars[k] = sum4(ll, s)
			s += 4
		}
		for k := 0; k < max(nb, 3)-2; k++ {
			a, b := bars[k], bars[k+1]
			if (a > b && a > b*1.2) || (a < b && b > a*1.2) {
				flag[k+1] = 1
			}
			if a <= 750.0 && b <= 750.0 {
				if ll[4*k+3] <= 0.09 && ll[4*k+4] <= 0.09 {
					flag[k+1] = 0
				}
			}
		}
	}
	return bars, flag
}

func middlelevelB(ml []float64, bp int) ([]uint8, []float64) {
	m := len(ml) - bp
	nb := max(nbars4(m), 0)
	bars := make([]float64, nb)
	flag := make([]uint8, nb)
	if m+4 >= 8 {
		s := bp - 1
		for k := 0; k < max(nb-1, 1); k++ {
			bars[k] = sum4(ml, s)
			s += 4
		}
	}
	if m+4 >= 12 {
		for k := 1; k < max(nb-1, 2); k++ {
			a, b := bars[k-1], bars[k]
			if b == 0 {
				b = k003
			}
			if a == 0 {
				a = k003
			}
			if b > a {
				if b/a > 1.2 {
					flag[k] = 1
				}
			} else if b < a {
				if a/b > 1.21 {
					flag[k] = 1
				}
			}
		}
	}
	return flag, bars
}

func middlepeakB(mp []float64, nbeat, bp int) []float64 {
	inv := invMax(firstMax(mp))
	if nbeat > 1 {
		for i := 0; i < nbeat-1; i++ {
			mp[i] = mp[i] * inv
		}
	}
	m := len(mp) - bp
	nb := max(sdiv(m+1, 4), 0)
	out := make([]float64, nb)
	if m+1 >= 8 {
		s := bp - 1
		for k := 0; k < max(nb, 2)-1; k++ {
			out[k] = sum4(mp, s) * 0.25
			s += 4
		}
	}
	return out
}

func alllevelB(al []float64, bp int) ([]float64, []float64) {
	inv := 1.0 / firstMax(al)
	if inv == 0 {
		inv = 0.003
	}
	c := make([]float64, len(al))
	for i, v := range al {
		c[i] = v * inv
	}
	m := len(al) - bp
	nb := max(nbars4(m), 0)
	out := make([]float64, nb)
	if m+4 >= 8 {
		s := bp - 1
		for k := 0; k < max(nb, 2)-1; k++ {
			out[k] = sum4(c, s) * 0.25
			s += 4
		}
	}
	return out, c
}

func hihatB(hh []uint8, bp int) []uint8 {
	m := len(hh) - bp
	nb := max(nbars4(m), 0)
	out := make([]uint8, nb)
	if m < 0 {
		return out
	}
	cnt := make([]uint8, nb)
	for i := 0; i <= m; i++ {
		cnt[i>>2] = cnt[i>>2] + hh[bp-1+i]
	}
	lv := make([]uint8, max(nb, 1))
	for k := 0; k < max(nb, 1) && k < nb; k++ {
		c := cnt[k]
		switch {
		case c <= 2:
			lv[k] = 0
		case c <= 6:
			lv[k] = 4
		case c <= 11:
			lv[k] = 8
		default:
			lv[k] = 16
		}
	}
	if m >= 8 {
		hhSmooth(lv, 1, max(nb, 3)-1)
		if m >= 12 {
			hhSmooth(lv, 2, max(nb, 4)-2)
			if m >= 16 {
				hhSmooth(lv, 3, max(nb, 5)-3)
			}
		}
	}
	if m >= 4 {
		for k := 1; k < max(nb, 2) && k < nb; k++ {
			if lv[k-1] != lv[k] {
				out[k] = 1
			}
		}
	}
	return out
}

func hhSmooth(lv []uint8, w, end int) {
	for {
		ch := false
		for k := 1; k < end; k++ {
			a := lv[k-1]
			if a != lv[k+w] {
				continue
			}
			eq := false
			for j := 0; j < w; j++ {
				if lv[k+j] == a {
					eq = true
					break
				}
			}
			if eq {
				continue
			}
			for j := 0; j < w; j++ {
				lv[k+j] = a
			}
			ch = true
		}
		if !ch {
			return
		}
	}
}

func highpeak32B(hp []float64, bp int) ([]float64, int) {
	out := slices.Clone(hp)
	off := bp*8 - 8
	L := len(out) - off
	mx := 0.0
	if L > 0 {
		mx = firstMax(out[off : off+L])
	}
	inv := invMax(mx)
	if L > 24 {
		for i := 0; i < L-24; i++ {
			out[i] = out[i+off] * inv
		}
	}
	return out, sdiv(L, 8)
}

func introEndFindB(M *matrix, cols, start, nb int) ([]uint8, []uint8, []float64) {
	mx := firstMax(M.Data)
	if !(mx > 0) {
		return make([]uint8, 1), make([]uint8, 1), make([]float64, 1)
	}
	s := 1.0 / mx
	for i := range M.Data {
		M.Data[i] *= s
	}
	cnt := make([]int, cols)
	tmp := make([]float64, 72*cols)
	for j := 0; j < cols; j++ {
		col := func(r int) float64 { return M.Data[r*M.Cols+j] }
		cur := col(0)
		up, flag := false, false
		for r := 1; r < 72; r++ {
			a, b := col(r), col(r-1)
			if a > b {
				up = true
				continue
			}
			if up {
				if cur < b {
					cur = b
					flag = true
				}
			} else if flag {
				if a >= cur*0.9 {
					flag = true
				} else {
					if a > 0.001 {
						tmp[cnt[j]*cols+j] = cur
						cnt[j]++
					}
					flag = false
					cur = 0
				}
			} else {
				flag = false
			}
			up = false
		}
	}
	mc := 0
	for _, c := range cnt {
		if c > mc {
			mc = c
		}
	}
	if mc == 0 {
		mc = 1
	}
	cnt2 := make([]int, cols)
	for j := 0; j < cols; j++ {
		for r := 0; r < mc; r++ {
			if tmp[r*cols+j] > 0.1 {
				cnt2[j]++
			}
		}
	}
	nb4 := max(sdiv(nb, 4), 0)
	sums := make([]float64, nb4)
	if nb >= 4 {
		c4 := float64(cols) * 4.0
		inv := 1.0 / float64(nb)
		prev, i := 0, start
		for k := 0; k < nb4; k++ {
			e := cvt(fp.FMA(float64(c4*float64(k+1)), inv, 0.5))
			if prev < e {
				ck := e - prev
				t := 0
				for q := i; q < i+ck && q < len(cnt2); q++ {
					t += cnt2[q]
				}
				sums[k] = float64(t)
				i += ck
			}
			prev = i
		}
	}
	mi := cvt(firstMax(sums))
	if mi == 0 {
		mi = 1
	}
	ni := 1.0 / float64(mi)
	norm := make([]float64, nb4)
	for k := range sums {
		norm[k] = sums[k] * ni
	}
	o1 := make([]uint8, 4*nb4)
	o2 := make([]uint8, 4*nb4)
	o3 := make([]float64, 4*nb4)
	if nb >= 4 {
		if norm[0] > 0.36 {
			o1[0] = 1
		}
		for k := 1; k < nb4; k++ {
			if norm[k] > 0.36 {
				o1[k] = 1
			}
			if o1[k-1] < o1[k] {
				if norm[k] > norm[k-1]*1.2 {
					o2[k] = 1
				}
			} else if norm[k] > 0.2 && norm[k]/norm[k-1] > 1.8 {
				o2[k] = 1
			}
		}
		for k := 0; k < nb4; k++ {
			for q := 0; q < 4; q++ {
				o3[4*k+q] = norm[k]
			}
		}
	}
	return o1, o2, o3
}
