package cue

import "sort"

type less func(a, b Pair) bool

func sort3(a []Pair, i, j, k int, c less) int {
	if !c(a[j], a[i]) {
		if !c(a[k], a[j]) {
			return 0
		}
		a[j], a[k] = a[k], a[j]
		if c(a[j], a[i]) {
			a[i], a[j] = a[j], a[i]
			return 2
		}
		return 1
	}
	if c(a[k], a[j]) {
		a[i], a[k] = a[k], a[i]
		return 1
	}
	a[i], a[j] = a[j], a[i]
	if c(a[k], a[j]) {
		a[j], a[k] = a[k], a[j]
		return 2
	}
	return 1
}

func sort4(a []Pair, i, j, k, l int, c less) int {
	r := sort3(a, i, j, k, c)
	if c(a[l], a[k]) {
		a[k], a[l] = a[l], a[k]
		r++
		if c(a[k], a[j]) {
			a[j], a[k] = a[k], a[j]
			r++
			if c(a[j], a[i]) {
				a[i], a[j] = a[j], a[i]
				r++
			}
		}
	}
	return r
}

func sort5(a []Pair, i, j, k, l, m int, c less) int {
	r := sort4(a, i, j, k, l, c)
	if c(a[m], a[l]) {
		a[l], a[m] = a[m], a[l]
		r++
		if c(a[l], a[k]) {
			a[k], a[l] = a[l], a[k]
			r++
			if c(a[k], a[j]) {
				a[j], a[k] = a[k], a[j]
				r++
				if c(a[j], a[i]) {
					a[i], a[j] = a[j], a[i]
					r++
				}
			}
		}
	}
	return r
}

func insertInto(a []Pair, f, i int, c less) {
	t := a[i]
	jj, k := i, i-1
	for {
		a[jj] = a[k]
		jj = k
		if jj == f {
			break
		}
		k--
		if !c(t, a[k]) {
			break
		}
	}
	a[jj] = t
}

func insertionSort3(a []Pair, f, l int, c less) {
	sort3(a, f, f+1, f+2, c)
	for i := f + 3; i < l; i++ {
		if c(a[i], a[i-1]) {
			insertInto(a, f, i, c)
		}
	}
}

func insertionSortIncomplete(a []Pair, f, l int, c less) bool {
	switch l - f {
	case 0, 1:
		return true
	case 2:
		if c(a[l-1], a[f]) {
			a[f], a[l-1] = a[l-1], a[f]
		}
		return true
	case 3:
		sort3(a, f, f+1, l-1, c)
		return true
	case 4:
		sort4(a, f, f+1, f+2, l-1, c)
		return true
	case 5:
		sort5(a, f, f+1, f+2, f+3, l-1, c)
		return true
	}
	sort3(a, f, f+1, f+2, c)
	count := 0
	for i := f + 3; i < l; i++ {
		if c(a[i], a[i-1]) {
			insertInto(a, f, i, c)
			count++
			if count == 8 {
				return i+1 == l
			}
		}
	}
	return true
}

func introsort(a []Pair, f, l int, c less, depth int) {
	for {
		n := l - f
		switch {
		case n < 2:
			return
		case n == 2:
			if c(a[l-1], a[f]) {
				a[f], a[l-1] = a[l-1], a[f]
			}
			return
		case n == 3:
			sort3(a, f, f+1, l-1, c)
			return
		case n == 4:
			sort4(a, f, f+1, f+2, l-1, c)
			return
		case n == 5:
			sort5(a, f, f+1, f+2, f+3, l-1, c)
			return
		case n <= 30:
			insertionSort3(a, f, l, c)
			return
		}
		if depth == 0 {
			// ! libc++ falls back to __partial_sort (heap sort) here; unreachable for phrase counts
			// ! (depth 2*log2(n)), so a stable sort stands in.
			s := a[f:l]
			sort.SliceStable(s, func(x, y int) bool { return c(s[x], s[y]) })
			return
		}
		depth--
		lm1 := l - 1
		var m, ns int
		if n >= 1000 {
			d := n / 2
			m = f + d
			d /= 2
			ns = sort5(a, f, f+d, m, m+d, lm1, c)
		} else {
			m = f + n/2
			ns = sort3(a, f, m, lm1, c)
		}
		i, j := f, lm1
		restart := false
		if !c(a[i], a[m]) {
			for {
				j--
				if i == j {
					i++
					j = l - 1
					if !c(a[f], a[j]) {
						for {
							if i == j {
								return
							}
							if c(a[f], a[i]) {
								a[i], a[j] = a[j], a[i]
								ns++
								i++
								break
							}
							i++
						}
					}
					if i == j {
						return
					}
					for {
						for !c(a[f], a[i]) {
							i++
						}
						j--
						for c(a[f], a[j]) {
							j--
						}
						if i >= j {
							break
						}
						a[i], a[j] = a[j], a[i]
						ns++
						i++
					}
					f = i
					restart = true
					break
				}
				if c(a[j], a[m]) {
					a[i], a[j] = a[j], a[i]
					ns++
					break
				}
			}
		}
		if restart {
			continue
		}
		i++
		if i < j {
			for {
				for c(a[i], a[m]) {
					i++
				}
				j--
				for !c(a[j], a[m]) {
					j--
				}
				if i > j {
					break
				}
				a[i], a[j] = a[j], a[i]
				ns++
				if m == i {
					m = j
				}
				i++
			}
		}
		if i != m && c(a[m], a[i]) {
			a[i], a[m] = a[m], a[i]
			ns++
		}
		if ns == 0 {
			fs := insertionSortIncomplete(a, f, i, c)
			if insertionSortIncomplete(a, i+1, l, c) {
				if fs {
					return
				}
				l = i
				continue
			} else if fs {
				f = i + 1
				continue
			}
		}
		if i-f < l-i {
			introsort(a, f, i, c, depth)
			f = i + 1
		} else {
			introsort(a, i+1, l, c, depth)
			l = i
		}
	}
}

// ! std::sort, libc++ 15 _ClassicAlgPolicy (introsort, insertion sort up to 30): not stable,
// ! and the app's tie order depends on it.
func libcxxSort(a []Pair, c func(a, b Pair) bool) {
	n := len(a)
	depth := 0
	for v := n; v > 1; v >>= 1 {
		depth++
	}
	introsort(a, 0, n, c, 2*depth)
}

func byScoreDesc(a, b Pair) bool { return a.Score > b.Score }
