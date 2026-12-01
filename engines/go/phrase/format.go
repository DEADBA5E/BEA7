package phrase

var labelKind = [6]int{7, 2, 3, 4, 5, 6}

type dfcOut struct {
	aori, beat4, fillIn, judge, kind, moriage, pos16, pos4, pos8 []int
}

func dataFormatConvert(genre int, codes, a4, a5, a6, a7, fill []int) dfcOut {
	n := len(codes)
	mk := func() []int { return make([]int, n) }
	R := dfcOut{aori: mk(), beat4: mk(), fillIn: mk(), judge: mk(), kind: mk(), moriage: mk(), pos16: mk(), pos4: mk(), pos8: mk()}
	K := R.kind
	if genre == 1 {
		fill = append([]int(nil), fill...)
		for i := 0; i < n; i++ {
			if codes[i] < 100 {
				fill[i] = 0
			}
		}
		prevU := 0
		for i := 0; i < n; i++ {
			v := codes[i]
			var h, t, u int
			if v >= 100 {
				h = cvt(float64(v) * 0.01)
				r := v - h*100
				t = cvt(float64(r) * 0.1)
				u = r - t*10
			} else {
				h = cvt(float64(v) * 0.1)
				t = v - h*10
				u = prevU
			}
			prevU = u
			b2i := func(b bool) int {
				if b {
					return 1
				}
				return 0
			}
			switch h {
			case 1, 4:
				if h == 1 {
					K[i] = 1
				} else {
					K[i] = 5
				}
				if v > 100 {
					R.fillIn[i] = b2i(fill[i] != 1)
					t = u
				}
				if t == 1 {
					R.beat4[i] = 1
				}
			case 2:
				K[i] = 4
				if v > 100 {
					R.fillIn[i] = 1
				}
			case 3:
				K[i] = 2
				sel := u
				if v < 101 {
					sel = t
				} else {
					R.fillIn[i] = b2i(fill[i] != 1)
				}
				switch sel {
				case 1:
					R.aori[i] = 1
				case 3:
					R.moriage[i], R.judge[i], R.pos4[i] = 1, 0, a7[i]
				case 2:
					R.moriage[i], R.judge[i] = 1, 1
					R.pos4[i], R.pos8[i], R.pos16[i] = a4[i], a5[i], a6[i]
				}
			case 5:
				K[i] = 3
			case 6:
				K[i] = 6
				if t == 1 {
					R.beat4[i] = 1
				}
			}
		}
	} else {
		L6 := make([]int, n)
		nxt := 1
		for i := 0; i < n; i++ {
			v := codes[i]
			switch {
			case v == 10:
				K[i] = 1
			case v == 40:
				K[i] = 9
			case v == 50:
				K[i] = 8
			case v == 60:
				K[i] = 10
			case v > 60:
				k := -1
				for j := 0; j < nxt; j++ {
					if L6[j] == v {
						k = j
						break
					}
				}
				if k < 0 {
					K[i] = labelKind[nxt%6]
					L6[nxt-1] = v
					nxt++
				} else {
					j2 := 0
					for j := 0; j < n; j++ {
						if codes[j] == L6[k] {
							j2 = j
							break
						}
					}
					K[i] = K[j2]
				}
			}
		}
	}
	return R
}
