package library

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBudget(t *testing.T) {
	short, long := TrackMemory(5*60), TrackMemory(60*60)
	t.Run("together", func(t *testing.T) {
		for _, tc := range []struct {
			limit int64
			most  int64
			name  string
			needs []int64
		}{
			{most: 3, name: "unlimited", needs: []int64{long, long, long}},
			{limit: 3 * short, most: 3, name: "fits", needs: []int64{short, short, short}},
			{limit: long + short, most: 1, name: "long-mixes", needs: []int64{long, long, long}},
			{limit: short, most: 1, name: "over-budget", needs: []int64{long, long}},
		} {
			if got := mostAtOnce(t, newBudget(tc.limit), tc.needs); got != tc.most {
				t.Errorf("%s: %d ran at once, want %d", tc.name, got, tc.most)
			}
		}
	})
	t.Run("canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		ran := false
		if err := newBudget(short).run(ctx, short, func() error { ran = true; return nil }); err == nil || ran {
			t.Errorf("ran %v, err %v; want the context's error and nothing run", ran, err)
		}
	})
}

func mostAtOnce(t *testing.T, b budget, needs []int64) int64 {
	t.Helper()
	var running, most atomic.Int64
	var wg sync.WaitGroup
	for _, need := range needs {
		wg.Go(func() {
			err := b.run(t.Context(), need, func() error {
				n := running.Add(1)
				for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
				}
				for deadline := time.Now().Add(2 * time.Millisecond); most.Load() < int64(len(needs)) && time.Now().Before(deadline); {
					time.Sleep(50 * time.Microsecond)
				}
				running.Add(-1)
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	return most.Load()
}
