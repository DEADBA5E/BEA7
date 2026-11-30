package ba2

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

const (
	dblEps    = 2.220446049250313e-16
	fltEps    = float32(1.1920929e-07)
	int32Max  = math.MaxInt32
	negDblMax = -1.7976931348623157e308
)

var bandOffsetMs = [6]float64{-30.0, -20.0, -3.0, -3.0, -20.0, -3.0}

func fcvt(x float64) int { return int(fp.Fcvtzs32(x)) }

func fcvtas(x float64) int { return int(fp.Fcvtzs32(fp.Frinta(x))) }

func cmodA(a, b int) int {
	if b == 0 {
		return a
	}
	return a % b
}

func cdiv(a, b int) int { return a / b }

func sxth(v int) int { return int(int16(v)) }

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func abs32(x float32) float32 { return float32(math.Abs(float64(x))) }

func pyIdx(i, n int) int {
	if i < 0 {
		i += n
	}
	if i < 0 || i >= n {
		panic("ba2: list index out of range")
	}
	return i
}

func positions(L []BeatInfo) []int32 {
	P := make([]int32, len(L))
	for i, b := range L {
		P[i] = b.Pos
	}
	return P
}

func lastLE(P []int32, key int) int {
	lo, hi := 0, len(P)-1
	for hi >= lo {
		mid := lo + (hi-lo)/2
		if int(P[mid]) > key {
			hi = mid - 1
		} else {
			lo = mid + 1
		}
	}
	return hi
}

// ! BeatInfoAnalyzer::findNearPos @1011a087c
func findNear(P []int32, key, tol int) int {
	if len(P) == 0 {
		return -1
	}
	a := lastLE(P, key)
	if a == -1 {
		a = 0
	}
	b := lastLE(P, key+tol)
	if b == -1 {
		b = 0
	}
	if a > b {
		return -1
	}
	best, bi := int32Max, -1
	i := a
	d := 0
	for {
		lim := max(i, b) + 1
		found := false
		for i != lim {
			d = absInt(key - int(P[i]))
			if d <= tol {
				found = true
				break
			}
			i++
		}
		if !found {
			break
		}
		if d < best {
			bi = i
		}
		if int(P[i]) > key {
			break
		}
		if d < best {
			best = d
		}
		old := i
		i++
		if !(b > old) {
			break
		}
	}
	return bi
}

func histRepInterval(L []BeatInfo, j int, limit int) (float32, bool) {
	n := len(L)
	var h1 [400]int
	v := fcvt(600000.0/float64(L[j].Iv) + 5.0)
	// ! The binary stores the first element unchecked.
	if k := cdiv(v, 10); 0 <= k && k < 400 {
		h1[k]++
	}
	p0 := int(L[j].Pos)
	for i := j + 1; i < n; i++ {
		if int(L[i].Pos)-p0 > limit {
			break
		}
		v := fcvt(600000.0/float64(L[i].Iv) + 5.0)
		if -9 <= v && v <= 3999 {
			h1[cdiv(sxth(v), 10)&0xFFFF]++
		}
	}
	i1, best := -1, 0
	for b := 0; b < 400; b++ {
		if h1[b] > best {
			best, i1 = h1[b], b
		}
	}
	if i1 < 0 {
		return 0, false
	}
	h2 := make([]int, 4000)
	v = fcvt(6000000.0/float64(L[j].Iv) + 5.0)
	if k := cdiv(v, 10); 0 <= k && k < 4000 {
		h2[k]++
	}
	for i := j + 1; i < n; i++ {
		if int(L[i].Pos)-p0 > limit {
			break
		}
		v := fcvt(6000000.0/float64(L[i].Iv) + 5.0)
		if -9 <= v && v <= 39999 {
			h2[cdiv(v, 10)]++
		}
	}
	lo := max(fcvt((float64(float64(i1)*10.0)-10.0)/1.0), 0)
	hi := min(fcvt((float64(float64(i1)*10.0)+10.0)/1.0), 4000)
	i2 := -1
	best = 0
	for b := lo; b < hi; b++ {
		if h2[b] > best {
			best, i2 = h2[b], b
		}
	}
	if i2 < 0 {
		return 0, false
	}
	return float32(600000.0 / float64(i2)), true
}

func tolBand(x float32) (float32, float32) {
	t := float32(fp.Fminnm(float64(x)*0.04, 20.0))
	return x - t, x + t
}

func inOpen(x, lo, hi float32) bool { return lo < x && x < hi }

func near3(v, r float32) bool {
	lo, hi := tolBand(r)
	return inOpen(v, lo, hi) || inOpen(v+v, lo, hi) || inOpen(v*0.5, lo, hi)
}

func segBound(P []int32, w5 int, t8 int, other int32) float64 {
	ii := -1
	if len(P) > 0 {
		ii = lastLE(P, w5)
	}
	var w13 int
	if ii != -1 && ii >= 1 {
		w13 = int(P[ii-1]) + t8
	} else {
		w13 = int(P[0]) - t8
	}
	return fp.Fmaxnm(fp.Fminnm(fp.Fmaxnm(float64(w13), float64(other)), float64(w5)), 0.0)
}

// ! BeatInfoAnalyzer::segAdjust @1011ad878
func segAdjust(A []BeatInfo, L []BeatInfo, total int, sr int) {
	nA := len(A)
	if nA < 1 {
		return
	}
	srms := float64(float64(sr) * 0.001)
	P := positions(L)
	sr20 := cdiv(sr, 20)
	var d16, d17, d18 float64
	for k := 0; k < nA; k++ {
		iv0 := float64(A[k].Iv)
		first := true
		d20 := -1.0
		best := 0.0
		delta := 0.0
		for {
			ivd := delta + iv0
			Lb := float64(srms * ivd)
			t8 := fcvt(Lb * 0.125)
			var hi, lo float64
			if k == nA-1 {
				hi = float64(total)
			} else {
				hi = segBound(P, int(A[k+1].Pos), t8, A[k].Pos)
			}
			if k == 0 {
				lo = 0.0
			} else {
				lo = segBound(P, int(A[k].Pos), t8, A[k-1].Pos)
			}
			tol := t8
			if sr20 > t8 {
				tol = sr20
			}
			thr := float64(float64(tol)*float64(0.5*(hi-lo))) / Lb
			invL := 1.0 / Lb
			mult := 4.0
			breakAll := false
			for {
				step := float64(mult * Lb)
				pend := fp.Fminnm(step+lo, hi)
				if lo < pend {
					d8 := float64(mult * 4.0)
					ph := lo
					for {
						if ph >= hi {
							sc := 0.0
							if best < 0.0 {
								d16 = fp.Frintz(float64((ph - lo) * invL))
								d20 = fp.Fmsub(Lb, d16, ph)
								d17, d18, best = d8, ivd, sc
							}
						} else {
							sc, fm := 0.0, -1.0
							g := ph
							for {
								key := fcvt(g)
								ii := findNear(P, key, tol)
								if ii >= 0 && P[ii] >= 0 {
									sc += float64(tol - absInt(int(P[ii])-key))
									if fm < 0.0 {
										fm = float64(P[ii])
									}

									// ! scvtf d12, w13 @1011add68: the probe re-anchors on the match.
									g = float64(P[ii])
								}
								g = g + step
								if !(g < hi) {
									break
								}
							}
							if sc > best {
								x := ph
								if fm >= 0.0 {
									x = fm
								}
								d16 = fp.Frintz(float64((x - lo) * invL))
								d20 = fp.Fmsub(Lb, d16, x)
								d17, d18, best = d8, ivd, sc
							}
						}
						ph = ph + 96.0
						if ph >= pend {
							break
						}
					}
				}

				if first && d20 >= 0.0 && float64(best*mult) > thr {
					breakAll = true
					break
				}
				mult = float64(mult * 0.5)
				best = best + best
				if mult < 1.0 {
					break
				}
			}
			if breakAll {
				break
			}
			first = false
			for mult < 4.0 {
				best = float64(best * 0.5)
				mult = mult + mult
			}
			if delta != 0.0 {
				delta = -delta
			}
			if !(delta < 0.0) {
				delta = delta + 1.0
			}
			if !(delta < 3.0) {
				break
			}
		}
		if d20 >= 0.0 {
			A[k].Pos = fp.Fcvtzs32(d20)
			A[k].Iv = float32(d18)
			A[k].C = fp.Fcvtzs32(d17)
			A[k].Band = fp.Fcvtzs32(d16)
		}
	}
}

func newBeat(pos int, iv float32) BeatInfo {
	return BeatInfo{Band: -1, Iv: iv, Pos: int32(pos)}
}

// ! BeatInfoAnalyzer::gapCorrect @1011ade6c
func gapCorrect4(V []BeatInfo, total, first, last, sr int) []BeatInfo {
	f := 0
	if first > 0 {
		f = first
	}
	l := last
	if l < 0 {
		l = len(V) - 1
	}
	p0 := float64(V[f].Pos)
	pl := float64(V[l].Pos)
	m := l - f
	step := (pl - p0) / float64(m)
	q := p0 / step
	k := fcvt(q)
	x := fp.Fmsub(step, fp.Frintz(q), p0)
	bF, bL := V[f].Band, V[l].Band
	iv := float32(step / float64(float64(sr)*0.001))
	V = V[:0:0]
	if k >= 0 {
		for range k + 1 {
			V = append(V, newBeat(fcvt(x), iv))
			x = x + step
		}
	}
	V[pyIdx(k, len(V))].Flag = 1
	V[pyIdx(k, len(V))].Band = bF
	for range max(m, 0) {
		V = append(V, newBeat(fcvt(x), iv))
		x = x + step
	}
	nt := fcvt((float64(total) - pl) / step)
	V[pyIdx(m+k, len(V))].Band = bL
	for range max(nt, 0) {
		V = append(V, newBeat(fcvt(x), iv))
		x = x + step
	}
	return V
}

// ! BeatInfoAnalyzer::gapCorrect(vector<BeatInfo>&, int) @1011ae74c
func gapCorrect2(v []BeatInfo) []BeatInfo {
	insert := func(i int, e BeatInfo) {
		v = append(v, BeatInfo{})
		copy(v[i+1:], v[i:])
		v[i] = e
	}
	del := func(i int) { v = append(v[:i], v[i+1:]...) }
	for i := 0; i+3 < len(v); i++ {
		a, b, c, d := int(v[i].Pos), int(v[i+1].Pos), int(v[i+2].Pos), int(v[i+3].Pos)
		g0, g1, g2 := float64(b-a), float64(c-b), float64(d-c)
		mx := fp.Fmaxnm(g0, g2)
		mn := fp.Fminnm(g2, g0)
		if g1/mx > 1.1 {
			if mx == g0 && (g1-mx)/(mx-mn) < 4.0 {
				v[i+2].Pos = int32(b + fcvt(mx))
			} else if mn == g0 && fp.FMA(mx, 3.0, g1) > float64(mn*5.0) {
				v[i+2].Pos = int32(b + fcvt(mn))
				if int(v[i+2].Pos)+fcvt(float64(2*mn)) < d {
					e := v[i+2]
					e.Pos = int32(b + fcvt(mn+mn))
					insert(i+2, e)
				}
			} else {
				T := float64(d - a)
				s := ((g1 + g0) + g2) / mx
				if s < 3.3 {
					v[i+1].Pos = int32(a + fcvt(float64(T*(1.0/3.0))))
					v[i+2].Pos = int32(a + fcvt(float64(T*(2.0/3.0))))
				} else {
					v[i+1].Pos = int32(a + fcvt(float64(T*0.25)))
					v[i+2].Pos = int32(a + fcvt(float64(T*0.5)))
					e := v[i+2]
					e.Pos = int32(a + fcvt(float64(T*0.75)))
					insert(i+2, e)
				}
			}
		} else if g1/mn < 0.9 {
			if mn == g0 && (mn-g1)/(mx-mn) < 4.0 {
				v[i+2].Pos = int32(b + fcvt(mn))
			} else if mx == g0 && fp.FMA(mn, 4.0, g1) < float64(mx*4.0) {
				q := b + fcvt(mx)
				if q < d {
					v[i+2].Pos = int32(q)
				} else {
					del(i + 2)
				}
			} else {
				s := ((g1 + g0) + g2) / mn
				if s <= 2.7 {
					v[i+1].Pos = int32(cdiv(a+d, 2))
					del(i + 2)
				} else {
					T := float64(d - a)
					v[i+1].Pos = int32(a + fcvt(float64(T*(1.0/3.0))))
					v[i+2].Pos = int32(a + fcvt(float64(T*(2.0/3.0))))
				}
			}
		}
	}
	return v
}

// ! path 1: 1011a1e9c..1011a3838, path 2: 1011a5990..1011a7240
func generate(A []BeatInfo, L []BeatInfo, sr, total, w4, w5, w6 int) ([]BeatInfo, int, int, int) {
	nA := len(A)
	NB := w4 + w5 + w6
	srms := float64(float64(sr) * 0.001)
	segFirst := 0
	var out []BeatInfo
	P := positions(L)
	sr20 := cdiv(sr, 20)
	idx := make([]int, 4*NB+1)
	w27, l190 := -1, -1
	d12 := 0.0
	W := 4 * NB
	offs := bandOffsetMs

	push := func(pos int, iv float32, band int, flag uint8) {
		out = append(out, BeatInfo{Band: int32(band), Flag: flag, Iv: iv, Pos: int32(pos)})
	}
	noteValid := func(band int) {
		if 0 <= band && band <= 5 {
			if w27 < 0 {
				w27 = len(out) - 1
			} else {
				l190 = len(out) - 1
			}
		}
	}
	last := func() *BeatInfo { return &out[pyIdx(-1, len(out))] }
	bandAt := func(i, G int) int {
		if cmodA(i, G) == 0 {
			return idx[i]
		}
		return -1
	}

	lead := func(P128, cnt, lastpos int, d10 float64, s9 float32) int {
		x24 := P128
		w26, w28 := -1, 1
		for {
			pos := fcvt(fp.Fmsub(d12, float64(cnt+w28), d10))
			if pos < lastpos {
				if w26 >= 0 {
					x24--
				}
			} else {
				push(pos, s9, -1, 0)
				if w26 < 0 {
					x24++
				}
			}
			w26++
			w28--
			if cnt <= w26 {
				break
			}
		}
		return x24
	}

	for k := 0; k < nA; k++ {
		var end float64
		if k == nA-1 {
			end = float64(total)
		} else {
			end = float64(A[k+1].Pos)
		}
		P128 := len(out)
		d8 := 0.0
		if len(out) > 0 {
			d8 = float64(last().Pos)
		}
		seg := A[k]
		d11 := float64(seg.Pos)
		s9 := seg.Iv
		d12 = float64(srms * float64(seg.Iv))
		cnt := int(seg.Band)
		d10 := d11
		if cnt >= 1 {
			w10 := 1
			for {
				d11 = d11 + d12
				d10 = d10 + d12
				cond := d11 < end && w10 < cnt
				w10++
				if !cond {
					break
				}
			}
		}
		maxoff := negDblMax
		for _, o := range offs {
			maxoff = fp.Fmaxnm(maxoff, o)
		}
		G := int(seg.C)
		idx[0] = -1
		tol8 := fcvt(d12 * 0.125)
		tolS := tol8
		if sr20 > tol8 {
			tolS = sr20
		}
		// ! The binary tests the sign of the matched position P[r], not of the index.
		r := findNear(P, fcvt(d11), tolS)

		if r >= 0 && P[r] >= 0 {
			band := int(L[r].Band)
			idx[0] = band
			d10 = float64(offs[pyIdx(band, 6)] * srms)
			d11 = float64(P[r])
			d10 = d10 + d11
		} else {
			d10 = d10 + float64(maxoff*srms)
		}
		if k == 0 {
			segFirst = fcvt(d10)
		}
		q := 0
		d15 := float64(d12 * 0.25)
		lastpos := fcvt(d8)
		if d11 >= end {
			continue
		}
		for {

			x21 := q
			for range 4 {
				d11 = d11 + d15
				x21++
				idx[x21] = -1
				if cmodA(x21, G) == 0 {
					rr := findNear(P, fcvt(d11), tolS)
					if rr >= 0 && P[rr] >= 0 {
						d11 = float64(P[rr])
						idx[x21] = int(L[rr].Band)
					}
				}
			}
			segend := false
			if cmodA(x21, W) == 0 {

				b := idx[x21]
				off := maxoff
				if 0 <= b && b <= 5 {
					off = offs[b]
				}
				d12 = float64(fp.FMA(off, srms, d11-d10) * (1.0 / float64(NB)))
				s9 = float32(float64(d12*1000.0) * (1.0 / float64(sr)))
				nOut := len(out)
				cnt = int(seg.Band)
				if cnt+P128 >= nOut {
					if cnt >= 0 {
						P128 = lead(P128, cnt, lastpos, d10, s9)
					}
					push(fcvt(d10), s9, idx[0], 1)
					if 0 <= idx[0] && idx[0] < 6 && w27 < 0 {
						w27 = len(out) - 1
					}
				}
				nOut = len(out)
				if cnt+P128+w5 >= nOut && w5 >= 1 {
					for x28 := 0; x28 < 4*w5; x28 += 4 {
						d10 = d10 + d12
						if d10 >= end {
							break
						}
						ii := x28 + 4
						bb := bandAt(ii, G)
						push(fcvt(d10), s9, bb, 0)
						if cmodA(ii, G) == 0 {
							noteValid(bb)
						}
					}
				}
				last().Iv = s9
				if w4 >= 1 {
					d10 = float64(last().Pos)
					w26 := 4*w5 + 4
					for range w4 {
						d10 = d10 + d12
						if d10 >= end {
							break
						}
						bb := bandAt(w26, G)
						push(fcvt(d10), s9, bb, 0)
						if cmodA(w26, G) == 0 {
							noteValid(bb)
						}
						w26 += 4
					}
				}
				d10 = float64(out[pyIdx(len(out)-(w5+1), len(out))].Pos)
				q = x21 - 4*w4
				if 4*w5 <= q {
					for ii := 4 * w5; ii <= q; ii++ {
						idx[ii] = idx[ii+4*w4]
					}
				}
				if d11 >= end {
					segend = true
				}
			} else {
				q = x21
				if d11 >= end {
					segend = true
				}
			}
			if segend {
				break
			}
		}

		tailOnly := cmodA(q, W) == 0 || uint32(int32(q+3)) < 7
		if !tailOnly {
			w9 := q
			if q < 0 {
				w9 = q + 3
			}
			nOut := len(out)
			cnt = int(seg.Band)
			d15 = maxoff
			if cnt+P128 >= nOut {
				b := idx[pyIdx(q, len(idx))]
				off := maxoff
				if 0 <= b && b <= 5 {
					off = offs[b]
				}
				d12 = float64(fp.FMA(off, srms, d11-d10)*4.0) / float64(q)
				s9 = float32(float64(d12*1000.0) * (1.0 / float64(sr)))
				if cnt >= 0 {
					P128 = lead(P128, cnt, lastpos, d10, s9)
				}
				push(fcvt(d10), s9, idx[0], 1)
				if 0 <= idx[0] && idx[0] < 6 && w27 < 0 {
					w27 = len(out) - 1
				}
			}
			nOut = len(out)
			if cnt+P128+w5 >= nOut {
				b := idx[pyIdx(q, len(idx))]
				if 0 <= b && b <= 5 {
					d15 = offs[b]
				}
				d12 = float64(fp.FMA(d15, srms, d11-d10)*4.0) / float64(q)
				s9 = float32(float64(d12*1000.0) * (1.0 / float64(sr)))
				if w5 >= 1 {
					for x24 := 0; x24 < 4*w5; x24 += 4 {
						d10 = d10 + d12
						if d10 >= end {
							break
						}
						ii := x24 + 4
						bb := bandAt(ii, G)
						push(fcvt(d10), s9, bb, 0)
						if cmodA(ii, G) == 0 {
							noteValid(bb)
						}
					}
				}
			}

			nb := w9 >> 2
			d10 = float64(last().Pos)
			rem := nb - w5
			if rem >= 1 {
				w24 := 4*w5 + 4
				for range rem {
					d10 = d10 + d12
					if d10 >= end {
						break
					}
					bb := bandAt(w24, G)
					push(fcvt(d10), s9, bb, 0)
					if cmodA(w24, G) == 0 {
						noteValid(bb)
					}
					w24 += 4
				}
			}
		}

		if d10 < end {
			for {
				d10 = d10 + d12
				if d10 >= end {
					break
				}
				push(fcvt(d10), s9, -1, 0)
			}
		}
	}
	if len(out) > 0 {
		last().Iv = float32(d12 / srms)
	}
	return out, w27, l190, segFirst
}
