package key

// ! BeatAnalyzer_2_0 Resample -> resample2 @10116a048: 8th-order IIR low-pass in double, state reset per call
func resample2(out []float32, in []float32, dec int, scr []float32) {
	var (
		c9  = f64bits(0x40198fbbc0000000)
		c10 = f64bits(0xc032001620000000)
		c11 = f64bits(0x403d2bcd20000000)
		c12 = f64bits(0xc03dbb3b60000000)
		c13 = f64bits(0x4033817120000000)
		c14 = f64bits(0xc02014fd60000000)
		c15 = f64bits(0x3ffe756d80000000)
		c16 = f64bits(0xbfc95b5760000000)
		n3  = f64bits(0x3ee9dfd8c0000000)
		n5  = f64bits(0x3e87a816a0000000)
		n7  = f64bits(0x3ee4b313e0000000)
		n19 = f64bits(0x3ed4b313e0000000)
		n20 = f64bits(0x3eb7a816a0000000)
		g   = f32bits(0x343d40b5)
	)
	var d0, d1, d2, d3, d4, d5, d6, d7 float64
	for i, v := range in {
		x := float64(v)
		a := mul64(d7, c9)
		a = fma64(d6, c10, a)
		a = fma64(d5, c11, a)
		a = fma64(d4, c12, a)
		a = fma64(d3, c13, a)
		a = fma64(d2, c14, a)
		a = fma64(d1, c15, a)
		a = fma64(d0, c16, a)
		w := c32(add64(a, x))
		gw := float64(mul(w, g))
		b := mul64(d4, n3)
		b = fma64(add64(d3, d5), n7, b)
		b = fma64(add64(d2, d6), n19, b)
		b = fma64(d0, n5, b)
		b = fma64(add64(d1, d7), n20, b)
		scr[i] = c32(add64(b, gw))
		d0, d1, d2, d3, d4, d5, d6, d7 = d1, d2, d3, d4, d5, d6, d7, float64(w)
	}
	for j := range out {
		out[j] = scr[7+j*dec]
	}
}

// ! CBeatAnalyzeThread::analyze @0x100151c58
func Decimation(sr int) int {
	if sr <= 176399 {
		if sr == 88200 || sr == 96000 {
			return 16
		}
		return 8
	}
	if sr == 176400 || sr == 192000 {
		return 32
	}
	return 8
}

// ! CBeatAnalyzeThread::analyze 0x100151cbc, 0x100153768..0x100153800; the app feeds total = length-1
func Feed(pcm []int16, stereo bool, length, sr int) (kp []float32, total int) {
	if length > 0 {
		total = length - 1
	}
	dec := Decimation(sr)
	nkey := total / dec
	if nkey > 10800000 {
		nkey = 3600000
	}
	kp = make([]float32, nkey)
	var wR, wL float32
	if uint32(total) < uint32(30*sr) {
		wR, wL = f32bits(0x3a831200), f32bits(0x3f7fbe77)
	} else {
		wR, wL = f32bits(0x3c23d700), f32bits(0x3f7d70a4)
	}
	chunk := 2 * sr
	fl := make([]float32, chunk)
	scr := make([]float32, chunk)
	off := 0
	for pos := 0; pos < total; {
		n := chunk
		if total-pos < chunk {
			n = total - pos
		}
		if stereo {
			for i := 0; i < n; i++ {
				fl[i] = fma32(float32(pcm[2*(pos+i)+1]), wR, mul(float32(pcm[2*(pos+i)]), wL))
			}
		} else {
			for i := 0; i < n; i++ {
				fl[i] = float32(pcm[pos+i])
			}
		}
		if nkey > off {
			q := n / dec
			o2 := off + q
			outn := q
			if o2 >= nkey {
				outn = nkey - off
			}
			resample2(kp[off:off+outn], fl[:n], dec, scr)
			off = o2
		}
		pos += n
	}
	return kp, total
}
