package m4a

type FFmpeg struct {
	Codec, Util string
	Decoder     string
}

func coreASC(asc []byte) []byte {
	br := bitReader{b: asc}
	aot := br.get(5)
	if aot == 31 {
		br.get(6)
	}
	sfi := br.get(4)
	sr := 0
	if sfi == 15 {
		sr = br.get(24)
	}
	ch := br.get(4)
	if aot == 5 || aot == 29 {
		if br.get(4) == 15 {
			br.get(24)
		}
		br.get(5)
	}
	var w bitWriter
	w.put(2, 5)
	w.put(sfi, 4)
	if sfi == 15 {
		w.put(sr, 24)
	}
	w.put(ch, 4)
	w.put(0, 3)
	w.put(0x2b7, 11)
	w.put(5, 5)
	w.put(0, 1)
	return w.bytes()
}

type bitWriter struct {
	b []byte
	n int
}

func (w *bitWriter) put(v, n int) {
	for i := n - 1; i >= 0; i-- {
		if w.n%8 == 0 {
			w.b = append(w.b, 0)
		}
		if v>>uint(i)&1 != 0 {
			w.b[len(w.b)-1] |= 0x80 >> uint(w.n%8)
		}
		w.n++
	}
}

func (w *bitWriter) bytes() []byte { return w.b }
