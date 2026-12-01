package phrase

const twoPi = 6.283185307179586

var butter8 = [4]float64{1.9615705608064609, 1.6629392246050905, 1.1111404660392046, 0.39018064403225666}

type rpLP200 struct {
	f    []cfilter
	kind int
}

type consts struct {
	bLP10 cfilter

	bLP100 cfilter

	bLP200         rpLP200
	db500a, db500b cfilter
	db5a, db5b     cfilter
	fft            [2]fftTables

	fs, fs2, fs32, fs8       float64
	hp10, hpA, hpB, hpC, hpD cfilter
	hpf, rs32, rs8           [4]cfilter
	ie                       ieKernel
	ll150, ll5               cfilter
	lp100_32                 cfilter
	lp40                     cfilter
	lpk100, lpk5             cfilter
	ml5, ml500               cfilter
	mp10, mpA, mpB, mpC, mpD cfilter
	rp2HPa, rp2HPb           cfilter
	rpLP                     rpLP200

	rpLP10 cfilter

	snA, snB, snLP cfilter
}

func designRPLP200(lm *libm, fs float64) rpLP200 {
	w := prewarp(lm, dbits(0x4093A28C59D5433B), fs)
	switch {
	case 5512.49 < fs && fs < 5512.51, 5999.99 < fs && fs < 6000.01, 3999.99 < fs && fs < 4000.01:
		w2 := w * w
		a := make2(0, 0, w2, 1, w*b4a, w2, fs)
		b := make2(0, 0, w2, 1, w*b4b, w2, fs)
		return rpLP200{f: []cfilter{a, b, a, b}, kind: 4}
	case 1378.115 < fs && fs < 1378.135, 1499.99 < fs && fs < 1500.01, 999.99 < fs && fs < 1000.01:
		return rpLP200{f: []cfilter{make2(0, 0, w*w, 1, w*sqrt2, w*w, fs)}, kind: 2}
	}
	// ! Other rates leave rekordbox reading an uninitialised filter; no output is reproducible there.
	return rpLP200{}
}

func designLP10_2(lm *libm, fs float64) cfilter {
	w := prewarp(lm, dbits(0x404F6A7A2955385E), fs)
	f2 := fs
	if fs == 0 {
		f2 = 5512.5
	}
	return make2(0, 0, w*w, 1, w*sqrt2, w*w, f2)
}

func designButter8(lm *libm, fc, fs float64, hp bool) [4]cfilter {
	w := prewarp(lm, float64(fc*twoPi), fs)
	w2 := w * w
	var f [4]cfilter
	for i, c := range butter8 {
		if hp {
			f[i] = make2(1, 0, 0, 1, w*c, w2, fs)
		} else {
			f[i] = make2(0, 0, w2, 1, w*c, w2, fs)
		}
	}
	return f
}

func buildConsts(fs float64, lm *libm) *consts {
	c := &consts{fs: fs, fs2: fs * 0.5, fs32: fs * 0.03125, fs8: fs * 0.125}
	fs2, fs8, fs32 := c.fs2, c.fs8, c.fs32
	c.rs8 = designButter8(lm, fs8*0.4, fs, false)
	c.rs32 = designButter8(lm, fs32*0.4, fs, false)
	c.hpf = designButter8(lm, fs2*0.55, fs, true)

	c.bLP200 = designRPLP200(lm, fs8)
	c.bLP10 = designLP10_2(lm, fs8)
	c.bLP100 = designLP2(lm, dbits(0x4083A28C59D5433B), fs8)
	{
		w := prewarp(lm, dbits(0x409D73D286BFE4D8), fs8)
		w2 := w * w
		c.snA = make2(1, 0, 0, 1, w*b4a, w2, fs8)
		c.snB = make2(1, 0, 0, 1, w*b4b, w2, fs8)
		c.snLP = designLP1(lm, dbits(0x403F6A7A2955385E), fs8)
	}

	c.lpk100 = designLP2(lm, dbits(0x4083A28C59D5433B), fs32)
	c.lpk5 = designLP1(lm, dbits(0x403F6A7A2955385E), fs32)
	c.ll150 = designLP2(lm, dbits(0x408D73D286BFE4D8), fs32)
	c.ll5 = c.lpk5
	c.lp100_32 = c.lpk100
	c.lp40 = designLP2(lm, dbits(0x406F6A7A2955385E), fs32)
	c.ml500 = designHP2(lm, dbits(0x40A88B2F704A9409), fs8, sqrt2)
	c.ml5 = designLP1(lm, dbits(0x403F6A7A2955385E), fs8)
	{
		w := prewarp(lm, dbits(0x40A3A28C59D5433B), fs8)
		w2 := prewarp(lm, dbits(0x40B88B2F704A9409), fs8)
		w22 := w2 * w2
		c.mpA = make2(1, 0, 0, 1, w*b4a, w*w, fs8)
		c.mpC = make2(0, 0, w22, 1, w2*b4a, w22, fs8)
		c.mpB = make2(1, 0, 0, 1, w*b4b, w*w, fs8)
		c.mpD = make2(0, 0, w22, 1, w2*b4b, w22, fs8)
		c.mp10 = designLP1(lm, dbits(0x404F6A7A2955385E), fs8)
	}
	c.rpLP = c.bLP200
	c.rpLP10 = c.bLP10
	{
		w := prewarp(lm, dbits(0x40859933FC6A96C1), fs8)
		c.rp2HPa = make2(1, 0, 0, 1, w*b4a, w*w, fs8)
		c.rp2HPb = make2(1, 0, 0, 1, w*b4b, w*w, fs8)
	}
	c.db500a = designLP2(lm, dbits(0x40A88B2F704A9409), fs32)
	c.db500b = designHP2(lm, dbits(0x40A88B2F704A9409), fs8, sqrt2)
	c.db5a = c.lpk5
	c.db5b = c.ml5
	{
		w := prewarp(lm, dbits(0x40DEADFB4C5D390C), fs2)
		c.hpA = make2(1, 0, 0, 1, w*b4a, w*w, fs2)
		c.hpB = make2(1, 0, 0, 1, w*b4b, w*w, fs2)
		w = prewarp(lm, dbits(0x40E579C982414188), fs2)
		w2 := w * w
		c.hpC = make2(0, 0, w2, 1, w*b4a, w2, fs2)
		c.hpD = make2(0, 0, w2, 1, w*b4b, w2, fs2)
		c.hp10 = designLP1(lm, dbits(0x404F6A7A2955385E), fs2)
	}
	c.ie = buildIEKernel(lm, fs8)
	c.fft[0] = buildFFT(lm, 2048)
	c.fft[1] = buildFFT(lm, 4096)
	return c
}
