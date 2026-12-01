package backend

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/engines/go/loudness"
)

// ! Compose runs the decode and each stage on the backend chosen for it in use, and the rest on def,
// ! through their per-stage calls: the track is decoded once and every backend analyzes the same
// ! PCM. With a cache, stage results are kept by audio content, decoder and stage backend versions,
// ! stage and inputs, and a track whose stages are all cached is not decoded at all.
func Compose(def Backend, use map[Stage]Backend, cache *Cache) Backend {
	return &composed{cache: cache, def: def, infos: map[Backend]*Info{}, use: use}
}

type composed struct {
	cache   *Cache
	def     Backend
	infos   map[Backend]*Info
	infosMu sync.Mutex
	use     map[Stage]Backend
}

func (c *composed) backend(s Stage) Backend {
	if b := c.use[s]; b != nil {
		return b
	}
	return c.def
}

func (c *composed) info(ctx context.Context, b Backend) (*Info, error) {
	c.infosMu.Lock()
	defer c.infosMu.Unlock()
	if i := c.infos[b]; i != nil {
		return i, nil
	}
	i, err := b.Info(ctx)
	if err != nil {
		return nil, err
	}
	c.infos[b] = i
	return i, nil
}

func (c *composed) Info(ctx context.Context) (*Info, error) {
	d, err := c.info(ctx, c.def)
	if err != nil {
		return nil, err
	}
	out := &Info{Name: d.Name, Stages: AllStages, Version: d.Version}
	for _, s := range AllStages {
		if b := c.use[s]; b != nil {
			i, err := c.info(ctx, b)
			if err != nil {
				return nil, err
			}
			out.Name += "," + s.String() + "=" + i.Name
		}
	}
	return out, nil
}

func (*composed) Close() error { return nil }

func (c *composed) Analyze(ctx context.Context, r *Request) (*Result, error) {
	needed := []Stage{Decode, Beats}
	for _, s := range []Stage{Key, Phrase, Cues, Waveform, Loudness} {
		if r.Wants(s) || s == Phrase && r.Wants(Cues) {
			needed = append(needed, s)
		}
	}
	for _, s := range needed {
		b := c.backend(s)
		i, err := c.info(ctx, b)
		if err != nil {
			return nil, err
		}
		if _, ok := b.(Stager); !ok || !slices.Contains(i.Calls, s) {
			return nil, errors.Mark(errors.Newf("backend: %s has no per-stage call for %s", i.Name, s), ErrUnimplemented)
		}
	}
	if r.BPMRange == 0 {
		rr := *r
		rr.BPMRange = 1
		r = &rr
	}
	if r.BPMRange < 1 || r.BPMRange > 10 {
		return nil, errors.Newf("backend: BPM range index %d, want 1..10", r.BPMRange)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	run := &composedRun{c: c, cancel: cancel, ctx: ctx, path: r.Path}
	res, err := run.analyze(r)
	if rerr := run.release(); err == nil {
		err = rerr
	}
	if err != nil {
		return nil, err
	}
	return res, nil
}

type composedRun struct {
	audio    *Audio
	c        *composed
	cancel   context.CancelFunc
	ctx      context.Context
	dir      string
	err      error
	failMu   sync.Mutex
	failed   error
	hash     string
	hashErr  error
	hashOnce sync.Once
	once     sync.Once
	path     string
	used     []Stager
	usedMu   sync.Mutex
}

func (run *composedRun) decode() (*Audio, error) {
	run.once.Do(func() {
		if run.dir, run.err = os.MkdirTemp("", "deadbea7-pcm-"); run.err != nil {
			return
		}
		st := run.c.backend(Decode).(Stager)
		run.audio, run.err = st.Decode(run.ctx, run.path, run.dir)
		if run.err == nil {
			run.uses(st)
		}
	})
	return run.audio, run.err
}

func (run *composedRun) uses(st Stager) {
	run.usedMu.Lock()
	defer run.usedMu.Unlock()
	if !slices.Contains(run.used, st) {
		run.used = append(run.used, st)
	}
}

func (run *composedRun) release() error {
	if run.audio == nil {
		if run.dir != "" {
			return os.RemoveAll(run.dir)
		}
		return nil
	}
	ctx := context.WithoutCancel(run.ctx)
	var errs []error
	for _, st := range run.used {
		errs = append(errs, st.Release(ctx, run.audio))
	}
	return errors.Join(append(errs, os.RemoveAll(run.dir))...)
}

func (run *composedRun) fileHash() (string, error) {
	run.hashOnce.Do(func() {
		f, err := os.Open(run.path)
		if err != nil {
			run.hashErr = err
			return
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			run.hashErr = err
			return
		}
		run.hash = hex.EncodeToString(h.Sum(nil))
	})
	return run.hash, run.hashErr
}

func stage[T any](run *composedRun, s Stage, call func(Stager, *Audio) (T, error), inputs ...any) (T, error) {
	v, err := runStage(run, s, call, inputs)
	if err != nil {
		run.fail(err)
	}
	return v, err
}

func runStage[T any](run *composedRun, s Stage, call func(Stager, *Audio) (T, error), inputs []any) (T, error) {
	var zero T
	b := run.c.backend(s)
	key, err := run.cacheKey(b, s, inputs)
	if err != nil {
		return zero, errors.Wrap(err, s.String())
	}
	var hit struct{ V T }
	if key != "" && run.c.cache.get(key, &hit) {
		return hit.V, nil
	}
	a, err := run.decode()
	if err != nil {
		return zero, errors.Wrap(err, Decode.String())
	}
	st := b.(Stager)
	run.uses(st)
	v, err := call(st, a)
	if err != nil {
		return zero, errors.Wrap(err, s.String())
	}
	if key != "" {
		run.c.cache.put(key, struct{ V T }{v})
	}
	return v, nil
}

// ! fail keeps the first stage failure and cancels the other stages: their errors, which follow
// ! from the cancellation, are not reported.
func (run *composedRun) fail(err error) {
	run.failMu.Lock()
	defer run.failMu.Unlock()
	if run.failed == nil {
		run.failed = err
		run.cancel()
	}
}

func (run *composedRun) cacheKey(b Backend, s Stage, inputs []any) (string, error) {
	if run.c.cache == nil {
		return "", nil
	}
	i, err := run.c.info(run.ctx, b)
	if err != nil || !Cacheable(i.Version) {
		return "", err
	}
	d, err := run.c.info(run.ctx, run.c.backend(Decode))
	if err != nil || !Cacheable(d.Version) {
		return "", err
	}
	file, err := run.fileHash()
	if err != nil {
		return "", errors.Wrap(err, "hash the audio for the stage cache")
	}
	h := sha256.New()
	for _, v := range append([]any{cacheFormat, file, d.Name, d.Version, i.Name, i.Version, s.String()}, inputs...) {
		if err := writeKey(h, v); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (run *composedRun) analyze(r *Request) (*Result, error) {
	var wg sync.WaitGroup
	out := &Result{}
	if r.Wants(Waveform) {
		wg.Go(func() {
			out.Waveform, _ = stage(run, Waveform, func(st Stager, a *Audio) (map[string][]byte, error) { return st.Waveform(run.ctx, a) })
		})
	}
	if r.Wants(Loudness) {
		wg.Go(func() {
			l, _ := stage(run, Loudness, func(st Stager, a *Audio) (opt[loudness.Result], error) {
				r, err := st.Loudness(run.ctx, a)
				return some(r), err
			})
			out.Loudness = l.ptr()
		})
	}
	if gv, err := stage(run, Beats, func(st Stager, a *Audio) (Grid, error) {
		g, err := st.Beats(run.ctx, a, r.BPMRange)
		if err != nil || g == nil {
			return Grid{}, err
		}
		return *g, nil
	}, r.BPMRange); err == nil {
		g := &gv
		out.BPM, out.Beats = g.BPM, g.Beats
		if r.Wants(Key) {
			wg.Go(func() {
				k, _ := stage(run, Key, func(st Stager, a *Audio) (opt[int], error) {
					k, err := st.Key(run.ctx, a, g)
					return some(k), err
				}, g)
				out.Key = k.ptr()
			})
		}
		run.structure(r, g, out)
	}
	wg.Wait()
	if run.failed != nil {
		return nil, run.failed
	}
	return out, nil
}

func (run *composedRun) structure(r *Request, g *Grid, out *Result) {
	if !r.Wants(Phrase) && !r.Wants(Cues) {
		return
	}
	pssi, err := stage(run, Phrase, func(st Stager, a *Audio) ([]byte, error) { return st.Phrase(run.ctx, a, g, r.PriorKey) }, g,
		r.PriorKey)
	if err != nil {
		return
	}
	if r.Wants(Phrase) {
		out.PSSI = pssi
	}
	if r.Wants(Cues) && pssi != nil {
		out.Cues, _ = stage(run, Cues, func(st Stager, a *Audio) ([]Cue, error) { return st.Cues(run.ctx, a, g, pssi) }, g, pssi)
	}
}

const cacheFormat = "deadbea7-stage-cache-3"

// ! writeKey encodes a cache key part explicitly: gob would write process-dependent type IDs, and
// ! the same inputs must give the same key in every run.
func writeKey(w io.Writer, v any) error {
	var b []byte
	switch v := v.(type) {
	case string:
		b = binary.BigEndian.AppendUint64([]byte{'s'}, uint64(len(v)))
		b = append(b, v...)
	case []byte:
		b = binary.BigEndian.AppendUint64([]byte{'b'}, uint64(len(v)))
		b = append(b, v...)
	case int:
		b = binary.BigEndian.AppendUint64([]byte{'i'}, uint64(v))
	case *Grid:
		b = binary.BigEndian.AppendUint64(binary.BigEndian.AppendUint32([]byte{'g'}, uint32(v.BPM)), uint64(len(v.Beats)))
		for _, e := range v.Beats {
			b = binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint16(
				binary.BigEndian.AppendUint16(b, e.Num), e.BPM), e.Ms), e.Frac)
		}
	default:
		return errors.Newf("backend: cache key part of type %T", v)
	}
	_, err := w.Write(b)
	return err
}

// ! Cached values hold no pointers: gob drops zero values, so a *int pointing at key code 0 would
// ! come back nil. opt keeps presence explicit.
type opt[T any] struct {
	OK bool
	V  T
}

func some[T any](p *T) opt[T] {
	if p == nil {
		return opt[T]{}
	}
	return opt[T]{OK: true, V: *p}
}

func (o opt[T]) ptr() *T {
	if !o.OK {
		return nil
	}
	return &o.V
}

// ! Cacheable reports whether results of a backend at this version may be cached: development
// ! builds (no version, "(devel)", "+dirty") change without their version changing.
func Cacheable(version string) bool {
	return version != "" && !strings.Contains(version, "(devel)") && !strings.Contains(version, "+dirty")
}

type Cache struct{ Dir string }

func DefaultCache() (*Cache, error) {
	d, err := os.UserCacheDir()
	if err != nil {
		return nil, errors.Wrap(err, "backend: no cache directory")
	}
	return &Cache{Dir: filepath.Join(d, "deadbea7", "stages")}, nil
}

func (c *Cache) path(key string) string { return filepath.Join(c.Dir, key[:2], key) }

func (c *Cache) get(key string, v any) bool {
	f, err := os.Open(c.path(key))
	if err != nil {
		return false
	}
	defer f.Close()
	return gob.NewDecoder(f).Decode(v) == nil
}

// ! put is best effort: a cache that can't be written (read-only, full) must not fail an analysis
// ! that succeeds without it.
func (c *Cache) put(key string, v any) {
	p := c.path(key)
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(p), key+".*")
	if err != nil {
		return
	}
	err = gob.NewEncoder(f).Encode(v)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), p)
	}
	if err != nil {
		os.Remove(f.Name())
	}
}
