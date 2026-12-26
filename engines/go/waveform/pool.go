package waveform

import "sync"

// ! samples keeps the full-length int16 copies of a track's channels for the next track, which saves
// ! the kernel zeroing fresh pages for them.
var samples int16Pool

type int16Pool struct {
	p sync.Pool
}

func (p *int16Pool) get(n int) []int16 {
	if s, ok := p.p.Get().(*[]int16); ok && cap(*s) >= n {
		return (*s)[:n]
	}
	return make([]int16, n)
}

func (p *int16Pool) put(s []int16) {
	p.p.Put(&s)
}
