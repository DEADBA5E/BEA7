package phrase

import (
	"math"
	"slices"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

func abmeloB(F *matrix) [][]float64 {
	rows, cols := F.Rows, F.Cols
	mean := make([]float64, rows)
	for i := 0; i < rows; i++ {
		if cols >= 1 {
			mean[i] = sum8(F.Row(i)) / float64(cols)
		}
	}
	B := make([][]float64, max(rows-1, 0))
	tmp := make([]float64, cols)
	for i := 0; i+1 < rows; i++ {
		B[i] = make([]float64, rows)
		Li := F.Row(i)
		mi := mean[i]
		for j := i + 1; j < rows; j++ {
			if cols < 1 {
				B[i][j] = 65535.0
				continue
			}
			Lj := F.Row(j)
			mj := mean[j]
			for k := 0; k < cols; k++ {
				tmp[k] = (mj + Li[k]) - (mi + Lj[k])
			}
			s := lane8(tmp, 0, true)
			if s == 0 {
				B[i][j] = 65535.0
			} else {
				B[i][j] = 1.0 / s
			}
		}
	}
	return B
}

func abmelo(F2 *matrix, cand []int, bp, nbeat int) [][]uint8 {
	A := append(append([]int(nil), cand...), nbeat)
	n := len(A)
	m := n - 1
	rows := F2.Rows
	var B [][]float64
	if rows >= 2 {
		B = abmeloB(F2)
	}
	Bcols := rows
	C := make([][]float64, m)
	for i := range C {
		C[i] = make([]float64, m)
	}
	P := make([]int, n)
	for i, a := range A {
		P[i] = max(1, cvt(fp.FMA(float64(a-bp), 0.5, 1.0)))
	}
	for i := 0; i < n-2; i++ {
		for j := i + 1; j < m; j++ {
			L := min(P[i+1]-P[i], P[j+1]-P[j])
			b := P[j]
			w := Bcols - b
			if L+b <= Bcols {
				w = L
			}
			s := 0.0
			for t := 0; t < w; t++ {
				s = B[t+P[i]][t+P[j]] + s
			}
			if w != 0 {
				C[i][j] = s / float64(w)
			}
		}
	}
	tot, cnt := 0.0, 0
	row := make([]float64, m)
	for i := 0; i < m; i++ {
		for j, v := range C[i] {
			if v > 0 {
				row[j] = v
				cnt++
			} else {
				row[j] = 0
			}
		}
		tot = lane8(row, tot, false)
	}
	mean := tot
	if cnt > 0 {
		mean = tot / float64(cnt)
	}
	sd := 0.0
	if m >= 1 {
		ss := 0.0
		cnt = 0
		for i := 0; i < m; i++ {
			for j, v := range C[i] {
				if v > 0 {
					d := v - mean
					row[j] = float64(d * d)
					cnt++
				} else {
					row[j] = 0
				}
			}
			ss = lane8(row, ss, false)
		}
		if cnt < 2 {
			sd = ss
		} else {
			sd = math.Sqrt(ss / float64(cnt-1))
		}
	}
	out := make([][]uint8, m)
	for i := range out {
		out[i] = make([]uint8, m)
	}
	if n >= 3 {
		thr := sd + mean
		for i := 0; i < m-1; i++ {
			for j := i + 1; j < m; j++ {
				if thr <= C[i][j] {
					out[i][j] = 1
				}
			}
		}
	}
	return out
}

func segMean(X []float64, lo, hi int) float64 {
	w := hi - lo
	if w < 0 {
		return 0
	}
	return sumRange(X, lo, hi) / float64(w+1)
}

func hooksolo(A, X []float64, cand []int, U []float64, genre int) []int {
	Xc := slices.Clone(X)
	if ext := 4*len(A) - len(X); ext != 0 && !(4*len(A) < len(X)) {
		Xc = append(Xc, make([]float64, ext)...)
	}
	An := scaleMax(A)
	Un := scaleMax(U)
	P := append([]int(nil), cand...)
	if len(P) > 0 {
		base := P[0]
		P[0] = 1
		for i := 1; i < len(P); i++ {
			P[i] = sdiv(P[i]-base, 4) + 1
		}
	}
	nc := len(cand)
	f1, f2, f3 := make([]float64, nc), make([]float64, nc), make([]float64, nc)
	if sum8(An) == 0 {
		return make([]int, len(P))
	}
	P = sortDelete0(P)
	S, _ := fsortDelete0Buf(An)
	P = append(P, len(S)-2)
	nP := len(P)
	if nP > 1 {
		for k := 0; k < nP-1; k++ {
			a, b := P[k], P[k+1]
			if 4*b-4*a-1 < 2 {
				f1[k] = Xc[4*b-5]
			} else {
				f1[k] = segMean(Xc, 4*a-4, 4*b-5)
			}
		}
		f1 = scaleMax(f1)
		for k := 0; k < nP-1; k++ {
			a, b := P[k], P[k+1]
			if 4*b-4*a-1 < 2 {
				f3[k] = Un[4*b-5]
			} else {
				f3[k] = segMean(Un, 4*a-4, 4*b-5)
			}
		}
		f3 = scaleMax(f3)
		for k := 0; k < nP-1; k++ {
			a, b := P[k], P[k+1]
			if b-a-1 < 2 {
				f2[k] = An[b-2]
			} else {
				f2[k] = segMean(An, a-1, b-2)
			}
		}
		f2 = scaleMax(f2)
	}
	n1 := nP - 1
	if n1 < 1 {
		panic("phrase: HooksoloAnalyze allocate(0)")
	}
	out := make([]int, n1)
	out[0] = 10
	f4, _ := fsortDelete0Buf(f3)
	m3, m1 := 0.0, 0.0
	if len(f4) > 0 {
		m3 = sum8(f4) / float64(len(f4))
	}
	if len(f1) > 0 {
		m1 = sum8(f1) / float64(len(f1))
	}
	if nP < 2 {
		return out
	}
	if f2[0] >= 0.4 && (m3 < 0.4 || f3[0] >= 0.4) {
		v := f1[0]
		if (m1 > 0.8 && v > 0.92) || (0.91 < v && m1 <= 0.8) || (0.8 < v && 0.88 < f3[0]) {
			out[0] = 40
		}
	}
	if n1 == 1 {
		return out
	}
	for k := 0; k < n1-1; k++ {
		e := k + 1
		if !(f2[e] >= 0.4 && (m3 < 0.4 || f3[e] >= 0.4)) {
			continue
		}
		v := f1[e]
		cond := !(m1 > 0.8 && v > 0.92) && (v <= 0.91 || 0.8 < m1) && (v <= 0.8 || f3[e] <= 0.88)
		if cond {
			fix003(f3, e)
			fix003(f3, k)
			g := f3[e]
			v = f1[e]
			if v <= 0.85 || g <= 0.65 || g/f3[k] <= 1.3 {
				if v == 0 {
					f1[e] = k003
					v = k003
				}
				fix003(f1, k)
				r := v / f1[k]
				if (v <= 0.85 || r <= 1.5) && (out[k] != 40 || r <= 0.88) {
					continue
				}
			}
		}
		out[e] = 40
	}
	if nP > 2 {
		for e := 1; e < n1; e++ {
			prev := out[e-1]
			var thr float64
			if genre == 2 {
				thr = 0.5
				if prev == 40 {
					thr = 0.6
				}
			} else {
				thr = 0.54
				if prev == 40 {
					thr = 0.62
				}
			}
			if prev == 10 && f3[e] == 0 {
				if out[e] != 40 {
					out[e] = 10
				}
			} else if out[e] != 40 && f3[e] < f3[e-1]*thr {
				out[e] = 50
			}
		}
	}
	return out
}

func tenkaimei(ab [][]uint8, hs []int) []int {
	hs = append([]int(nil), hs...)
	n := len(hs)
	flag := make([]int, n)
	label := 61
	if n >= 2 {
		for i := 0; i < n-1; i++ {
			for j := i + 1; j < n; j++ {
				if ab[i][j] == 1 {
					if hs[i] == 50 {
						if hs[j] == 40 {
							hs[i] = 0
							flag[i] = 1
						}
					} else if hs[i] == 40 && hs[j] == 50 {
						hs[j] = 0
						flag[j] = 1
					}
				}
			}
		}
		for i := 0; i < n-1; i++ {
			found := 0
			for j := i + 1; j < n; j++ {
				if ab[i][j] != 1 {
					continue
				}
				a, b := hs[i], hs[j]
				if a == 0 {
					if b < 40 {
						if b == 0 {
							hs[i], hs[j] = label, label
							found = 1
						} else if b != 10 {
							hs[i] = b
						}
					} else if b == 40 {
						if flag[i] == 0 {
							hs[i] = 40
						}
					} else if b != 50 {
						hs[i] = b
					}
				} else if b == 0 && a != 10 && a != 50 {
					if a == 40 {
						if flag[j] == 0 {
							hs[j] = 40
						}
					} else {
						hs[j] = a
					}
				}
			}
			label += found
		}
	}
	if hs[n-1] != 40 {
		hs[n-1] = 60
	}
	if n > 2 {
		for k := 1; k < n-1; k++ {
			if hs[k] == 0 {
				hs[k] = label
				label++
			}
		}
	}
	return hs
}

func yokuyo(A []float64, cand []int) (int, float64) {
	P := append([]int(nil), cand...)
	if len(P) < 3 {
		return 0, 0
	}
	flag := 0
	if len(A) < P[len(P)-1] {
		P[len(P)-1] = len(A)
	}
	V := make([]float64, len(P)-1)
	for k := range V {
		lo, hi := P[k]-1, P[k+1]-1
		if hi-lo >= 0 {
			V[k] = sumRange(A, lo, hi) / float64(hi-lo+1)
		}
	}
	nV := len(V)
	mean := 0.0
	if nV > 2 {
		mean = sumRange(V, 1, nV-2) / float64(nV-2)
	}
	v1 := V[1]
	half := mean * 0.5
	if v1 < half {
		mean = 0
		if len(P) > 3 {
			mean = sumRange(V, 2, len(P)-2) / float64(len(P)-3)
		}
	}
	start, thr := 2, 0.09
	if v1 < half && len(P) > 3 {
		start, thr = 3, 0.075
	}
	if start < nV {
		cnt := max(start, nV-1) - start + 1
		D := make([]float64, cnt)
		for t := 0; t < cnt; t++ {
			D[t] = math.Abs(mean - V[start-1+t])
		}
		var E []float64
		prev := P[start-1]
		for t := 0; t < cnt; t++ {
			nxt := P[start+t]
			if nxt-prev > 16 || mean*0.7 < V[start-1+t] {
				E = append(E, D[t])
			}
			prev = nxt
		}
		if len(E) > 0 {
			s := sumRange(E, 0, len(E)-1)
			val := s / float64(len(E))
			if thr <= val {
				flag = 1
			}
			return flag, val
		}
	}
	return flag, 0
}
