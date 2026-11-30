package model

import "slices"

const (
	maxThreadCount     = 16
	sgemmStrideK       = 128
	sgemmStrideN       = 128
	strideNThreadAlign = 16
	threadComplexity   = 64 * 1024
)

type colRange struct {
	chunks []int
	n0, n1 int
}

// ! MlasSgemmOperation (TransA = NoTrans) and MlasConvOperation stride selection (ORT 1.18 MLAS).
func sgemmStrides(n, k int) (strideN, strideK int) {
	strideN, strideK = sgemmStrideN, sgemmStrideK
	if n >= k {
		for strideK/2 >= k {
			strideN *= 2
			strideK /= 2
		}
	} else {
		for strideN > 16 && strideN/2 >= n {
			strideK *= 2
			strideN /= 2
		}
	}
	return
}

func sgemmChunks(dst []int, n, k0, kc int) []int {
	_, sk := sgemmStrides(n, kc)
	for k := 0; k < kc; k += sk {
		dst = append(dst, k0+k)
	}
	return dst
}

func targetThreads(m, n, k, dop int) int {
	complexity := float64(m) * float64(n) * float64(k)
	target := maxThreadCount
	if complexity < float64(threadComplexity*maxThreadCount) {
		target = int(complexity/float64(threadComplexity)) + 1
	}
	return min(target, dop)
}

// ! MlasGemm -> MlasGemmBatch (BatchSize 1) -> MlasSgemmThreaded: N is partitioned only when
// ! N > M; each part is one MlasSgemmOperation over the whole K.
func gemmRanges(m, n, k, dop int) []colRange {
	target := targetThreads(m, n, k, dop)
	blocked := (n + strideNThreadAlign - 1) / strideNThreadAlign
	threadsN := 1
	if n > m {
		threadsN = min(target, blocked)
	}
	var out []colRange
	for t := 0; t < threadsN; t++ {
		s, c := partitionWork(t, threadsN, blocked)
		s *= strideNThreadAlign
		c = min(c*strideNThreadAlign, n-s)
		if c <= 0 {
			continue
		}
		out = append(out, colRange{chunks: sgemmChunks(nil, c, 0, k), n0: s, n1: s + c})
	}
	return out
}

func partitionWork(id, count, total int) (start, n int) {
	per, extra := total/count, total%count
	if id < extra {
		return id * (per + 1), per + 1
	}
	return per*id + extra, per
}

// ! MlasConvPrepare + MlasConv for one image and group: GemmDirect (pointwise) and ExpandThenGemm
// ! (M > N) run one MlasGemm; ExpandThenGemmSegmented cuts N into thread segments and derives the
// ! K chunking from each segment's width (doc/spec/11-autocue.md §12.2).
func convRanges(m, n, k int, pointwise bool, dop int) []colRange {
	if pointwise || m > n {
		return gemmRanges(m, n, k, dop)
	}
	target := targetThreads(m, n, k, dop)
	strideN := n / target
	if strideN*target != n {
		strideN++
	}
	if target > 1 {
		strideN = (strideN + strideNThreadAlign - 1) &^ (strideNThreadAlign - 1)
	}
	strideN = min(strideN, n)
	var out []colRange
	for s0 := 0; s0 < n; s0 += strideN {
		seg := min(strideN, n-s0)
		sn, sk := sgemmStrides(seg, k)
		for c0 := 0; c0 < seg; c0 += sn {
			cn := min(sn, seg-c0)
			var ch []int
			for k0 := 0; k0 < k; k0 += sk {
				ch = sgemmChunks(ch, cn, k0, min(sk, k-k0))
			}
			out = append(out, colRange{chunks: ch, n0: s0 + c0, n1: s0 + c0 + cn})
		}
	}
	return mergeRanges(out)
}

func mergeRanges(r []colRange) []colRange {
	var out []colRange
	for _, x := range r {
		if l := len(out) - 1; l >= 0 && out[l].n1 == x.n0 && slices.Equal(out[l].chunks, x.chunks) {
			out[l].n1 = x.n1
			continue
		}
		out = append(out, x)
	}
	return out
}
