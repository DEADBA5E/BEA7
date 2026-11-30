package phrase

type matrix struct {
	Cols int
	Data []float64
	Rows int
}

func newMatrix(rows, cols int) matrix {
	rows, cols = max(rows, 0), max(cols, 0)
	return matrix{Cols: cols, Data: make([]float64, rows*cols), Rows: rows}
}

func (m *matrix) Row(i int) []float64 { return m.Data[i*m.Cols : (i+1)*m.Cols] }

type features struct {
	AllLevel   []float64
	AllPow16   []float64
	BPM        float64
	Band1      []float64
	Band2      []float64
	BarPos     int
	BeatPos    int
	Beats8     []int
	Dotted     int
	FFT1       matrix
	FFT2       matrix
	FS         float64
	FS8        float64
	FirstMs    int
	HiHat      []uint8
	HighPeak32 []float64
	IntroCols  int
	IntroEnd   matrix
	IntroFirst int
	IntroFlag  int
	Key        int
	LP16       []float64
	LP16At40   []float64
	LowLevel   []float64
	LowPeak    []float64
	LowPeak2   []float64
	LowPeak4   []float64
	MidLevel   []float64
	MidPeak    []float64
	NumBeats   int
	Pow16b     []float64
	RP2HP      []uint8
	RPHP       []uint8
	SnareCount int
	SnareFirst int
	SnarePos   []int
	Total      int
}
