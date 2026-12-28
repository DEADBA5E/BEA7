package bufpool

import "sync"

// ! f32 keeps the full-length float32 buffers of one track (decoded and fed channels) for the next track,
// ! which saves the kernel releasing and zeroing their pages again.
var f32 sync.Pool

// ! GetF32 returns a buffer of n samples whose contents are undefined: the caller writes all of them.
func GetF32(n int) []float32 {
	if p, ok := f32.Get().(*[]float32); ok && cap(*p) >= n {
		return (*p)[:n]
	}
	return make([]float32, n)
}

func PutF32(s ...[]float32) {
	for _, b := range s {
		if cap(b) > 0 {
			f32.Put(&b)
		}
	}
}
