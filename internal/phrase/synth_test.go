package phrase

type synthSpec struct {
	bpm100, firstMs, firstNum, seconds, sr int
	seed                                   uint64
}

func synth(s synthSpec) (L, R []float32, beats []Beat) {
	n := s.sr * s.seconds
	L, R = make([]float32, n), make([]float32, n)
	rng := s.seed | 1
	noise := func() int32 {
		rng ^= rng << 13
		rng ^= rng >> 7
		rng ^= rng << 17
		return int32(rng>>48) - 32768
	}
	period := int64(s.sr) * 6000
	off := int64(s.sr) * int64(s.firstMs) / 1000
	kick, snare, hat := int64(s.sr/8), int64(s.sr/12), int64(s.sr/40)
	for i := range n {
		var v int32
		if p := int64(i) - off; p >= 0 {
			pos := p * int64(s.bpm100)
			beat := pos/period + int64(s.firstNum-1)
			t := (pos % period) / int64(s.bpm100)
			half := period / 2 / int64(s.bpm100)
			bar := beat / 4
			section := (bar / 4) % 4
			if section != 0 && t < kick {
				v += int32((kick-t)*24000/kick) * square(t, int64(s.sr/55))
			}
			if section >= 2 && beat%2 == 1 && t < snare {
				v += noise() * int32(snare-t) / int32(snare) / 2
			}
			if section != 1 && (t < hat || (t >= half && t < half+hat)) {
				v += noise() / 8
			}
			if section == 3 {
				v += 3000 * square(p, int64(s.sr/(110+int(bar%4)*15)))
			}
		}
		v = max(min(v, 32767), -32768)
		L[i] = float32(v)
		R[i] = float32(max(min(v+noise()/64, 32767), -32768))
	}
	for k := 0; ; k++ {
		ms := s.firstMs + int(int64(k)*6000000/int64(s.bpm100))
		if ms >= s.seconds*1000 {
			break
		}
		beats = append(beats, Beat{Ms: ms, Num: (s.firstNum-1+k)%4 + 1, Tempo100: s.bpm100})
	}
	return L, R, beats
}

func square(t, half int64) int32 {
	if half <= 0 || (t/half)%2 == 0 {
		return 1
	}
	return -1
}
