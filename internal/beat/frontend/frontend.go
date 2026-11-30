package frontend

// ! madmom::analyze outer @0x10232cbf8; offsetCalc is BALibWrapper::GetOffsetCalc().
func AnalysisWindow(length, sr int, hendou bool, offsetCalc int) (start, count int) {
	if length == 0 {
		return offsetCalc, 0
	}
	last := length - 1
	m := sr * 60
	switch {
	case hendou:
		return 0, last
	case last-offsetCalc > m:
		return offsetCalc, m
	case last <= m:
		return 0, last
	}
	return last - m, m
}

// ! fadd s1, sR, sL; fmul 0.5: R+L rounded to float32 before the halving.
func MonoMix(L, R []float32) []float32 {
	out := make([]float32, len(L))
	for i := range L {
		out[i] = float32(R[i]+L[i]) * 0.5
	}
	return out
}

// ! PcmReaderTemplate<Float2>::getStreamAt(int, short*, short*, int) @0x102877c80, then scvtf:
// ! NaN clamps to -32768.
func ToInt16Scale(x []float32) []int16 {
	out := make([]int16, len(x))
	for i, v := range x {
		v *= 32768
		switch {
		case v > 32767:
			v = 32767
		case v < -32768 || v != v:
			v = -32768
		}
		out[i] = int16(v)
	}
	return out
}

type Kind string

const (
	KindLast   Kind = "last"
	KindLoop   Kind = "loop"
	KindPen    Kind = "pen"
	KindSingle Kind = "single"
)

type Chunk struct {
	Kind    Kind
	Length  int
	Start   int
	TOffset float32
}

// ! madmom::analyze inner @0x10232a2bc (hendou) and the single call @0x10232aa44.
func ChunkPlan(n, sr int, hendou bool) []Chunk {
	if !hendou {
		return []Chunk{{Kind: KindSingle, Length: n}}
	}
	m := sr * 60
	k := 0
	if m != 0 {
		k = n / m
	}
	if k < 1 {
		return []Chunk{{Kind: KindPen, Length: n}}
	}
	rem := n - k*m
	var penStart, penLen, lastStart, lastLen int
	if rem < 1 || rem >= sr*30 {
		penStart, penLen, lastStart, lastLen = (k-1)*m, m, k*m, rem
	} else {
		half := (n - (k-1)*m) / 2
		penStart, penLen = (k-1)*m, half
		lastStart, lastLen = (k-1)*m+half, n-((k-1)*m+half)
	}
	var c []Chunk
	// ! 0x3ab2544a
	s8 := float32(sr) * float32(60.0/44100.0)
	for i := 0; i < k-1; i++ {
		c = append(c, Chunk{Kind: KindLoop, Length: m, Start: i * m, TOffset: s8 * float32(i)})
	}
	// ! 0x37be37c6
	const inv = float32(1.0 / 44100.0)
	if penLen >= 1 {
		c = append(c, Chunk{Kind: KindPen, Length: penLen, Start: penStart, TOffset: float32(penStart) * inv})
	}
	if lastLen >= 1 {
		c = append(c, Chunk{Kind: KindLast, Length: lastLen, Start: lastStart, TOffset: float32(lastStart) * inv})
	}
	return c
}
