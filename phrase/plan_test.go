package phrase

type songSection struct{ bars, bass, hats, kick, level, vocal int }

type songPlan struct {
	beatPos, bpm100, firstMs int
	sections                 []songSection
	seed                     uint64
}

func (p songPlan) features() *features {
	rng := p.seed | 1
	jit := func(n int) int {
		rng ^= rng << 13
		rng ^= rng >> 7
		rng ^= rng << 17
		return int(rng>>33) % n
	}
	bars := 0
	for _, s := range p.sections {
		bars += s.bars
	}
	lead := p.beatPos - 1
	nb := lead + 4*bars
	section := func(beat int) songSection {
		b := (beat - lead) / 4
		if beat < lead {
			return p.sections[0]
		}
		for _, s := range p.sections {
			if b < s.bars {
				return s
			}
			b -= s.bars
		}
		return p.sections[len(p.sections)-1]
	}
	first8 := p.firstMs * 55125 / 10000
	beat8 := func(k int) int { return 1 + first8 + k*33075000/p.bpm100 }
	total := (beat8(nb+1) + 64) * 8
	f := &features{
		BPM: float64(p.bpm100) / 100, BarPos: 1, BeatPos: p.beatPos, FS: 44100, FS8: 5512.5, FirstMs: p.firstMs,
		IntroFirst: first8/256 + 1, IntroFlag: 1, NumBeats: nb, Total: total,
	}
	f.Beats8 = make([]int, nb+1)
	for k := range f.Beats8 {
		f.Beats8[k] = beat8(k)
	}
	for k := range nb {
		s := section(k)
		kick := 0
		if s.kick > 0 {
			kick = s.kick
		}
		f.LowPeak = append(f.LowPeak, float64(kick*s.level*1000+jit(1000))/50000)
		f.LowPeak2 = append(f.LowPeak2, float64(min(2, kick*(1-k%4%2)+jit(2)))/2)
		f.LowLevel = append(f.LowLevel, float64(s.bass*s.level*5000+kick*2000+10*jit(1000))/100)
		f.MidLevel = append(f.MidLevel, float64(s.level*4000+s.vocal*3000+20*jit(1000))/100)
		f.Band1 = append(f.Band1, float64(s.level*1500+s.bass*500+5*jit(1000))/100)
		f.Band2 = append(f.Band2, f.MidLevel[k])
		f.MidPeak = append(f.MidPeak, float64(s.level*200+s.vocal*150+jit(1000))/10000)
		f.AllLevel = append(f.AllLevel, float64(s.level*900+50+jit(100))/10000)
		f.HiHat = append(f.HiHat, uint8(s.hats*jit(3)))
		for q := range 4 {
			hit := 0
			if q == 0 {
				hit = 1
			}
			f.LP16 = append(f.LP16, float64(hit*kick*s.level*300+(1-hit)*s.bass*s.level*40+jit(100))/100)
			f.AllPow16 = append(f.AllPow16, float64(s.level*s.level*80+hit*kick*400+jit(100))/100)
			f.Pow16b = append(f.Pow16b, float64(s.level*900+jit(100))/10000)
			f.LowPeak4 = append(f.LowPeak4, float64(kick*s.level*250*(4-q)+jit(1000))/50000)
			f.LP16At40 = append(f.LP16At40, float64(kick*(30+970*hit)+jit(100))/10000)
		}
		for e := range 8 {
			f.HighPeak32 = append(f.HighPeak32, float64(s.hats*1000*(1+2*(1-e%2))+jit(1000))/10000000)
		}
	}
	nb4 := (nb - p.beatPos + 1) / 4
	f.RPHP, f.RP2HP = make([]uint8, 16*nb4), make([]uint8, 16*nb4)
	for b := range nb4 {
		s := section(lead + 4*b)
		for slot := range 16 {
			if s.kick > 0 && slot%4 == 0 || jit(37) == 0 {
				f.RPHP[16*b+slot] = 1
			}
			if s.kick > 0 && slot%4 == 0 || s.level > 5 && slot%8 == 4 {
				f.RP2HP[16*b+slot] = 1
			}
		}
	}
	spectrum := func(rows, cols, perBar int) matrix {
		m := newMatrix(rows, cols)
		for r := range rows {
			s := section(lead + 4*r/perBar)
			for c := range cols {
				v := -600 + s.level*30 - c/8 + jit(50)
				if s.vocal > 0 && c > 8 && c%(9+r%3) == 0 {
					v += 250 * s.vocal
				}
				m.Data[r*cols+c] = float64(v) / 10
			}
		}
		return m
	}
	f.FFT1, f.FFT2 = spectrum(4*nb4, 1024, 4), spectrum(2*nb4, 2048, 2)
	f.IntroCols = (beat8(nb) - 1) / 256
	f.IntroEnd = newMatrix(72, f.IntroCols)
	for r := 23; r < 72; r++ {
		for c := range f.IntroCols {
			k := min(nb-1, c*256*p.bpm100/33075000)
			s := section(k)
			d := r - 40
			if d < 0 {
				d = -d
			}
			f.IntroEnd.Data[r*f.IntroCols+c] = float64(max(0, s.level*200+s.vocal*300*(1-r%2)-d*20+jit(100))) / 10
		}
	}
	nb8 := nb &^ 7
	var snares []int
	for k := 1; k < nb && len(snares) < nb8; k += 2 {
		if section(k).level > 5 {
			snares = append(snares, beat8(k)-1-first8)
		}
	}
	f.SnarePos = make([]int, nb8-len(snares), nb8)
	f.SnarePos = append(f.SnarePos, snares...)
	f.SnareCount, f.SnareFirst = len(snares), nb8-len(snares)+1
	return f
}
