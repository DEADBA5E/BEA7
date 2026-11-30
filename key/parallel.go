package key

import (
	"runtime"
	"sync"
)

func parallel(n int, fn func(lo, hi int)) {
	w := min(runtime.GOMAXPROCS(0), n)
	if w <= 1 {
		fn(0, n)
		return
	}
	var wg sync.WaitGroup
	for i := range w {
		wg.Go(func() { fn(i*n/w, (i+1)*n/w) })
	}
	wg.Wait()
}
