package backend

import (
	"context"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/loudness"
)

// ! Compose runs each stage on the backend chosen for it in use, and every other stage and the
// ! decode on def, through their per-stage calls: the track is decoded once and every backend
// ! analyzes the same PCM. With a cache, stage results are kept by audio content, backend version,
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
		if s == Decode {
			b = c.def
		}
		i, err := c.info(ctx, b)
		if err != nil {
			return nil, err
		}
		if _, ok := b.(Stager); !ok || !slices.Contains(i.Calls, s) {
			return nil, errors.Mark(errors.Newf("backend: %s has no per-stage call for %s", i.Name, s), ErrUnimplemented)
		}
	}
	run := &composedRun{c: c, ctx: ctx, path: r.Path}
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
	ctx      context.Context
	dir      string
	err      error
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
		st := run.c.def.(Stager)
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
	var zero T
	b := run.c.backend(s)
	key, err := run.cacheKey(b, s, inputs)
	if err != nil {
		return zero, err
	}
	var hit struct{ V T }
	if key != "" && run.c.cache.get(key, &hit) {
		return hit.V, nil
	}
	a, err := run.decode()
	if err != nil {
		return zero, err
	}
	st := b.(Stager)
	run.uses(st)
	v, err := call(st, a)
	if err != nil {
		return zero, errors.Wrap(err, s.String())
	}
	if key != "" {
		if err := run.c.cache.put(key, struct{ V T }{v}); err != nil {
			return zero, err
		}
	}
	return v, nil
}

func (run *composedRun) cacheKey(b Backend, s Stage, inputs []any) (string, error) {
	if run.c.cache == nil {
		return "", nil
	}
	i, err := run.c.info(run.ctx, b)
	if err != nil || !Cacheable(i.Version) {
		return "", err
	}
	file, err := run.fileHash()
	if err != nil {
		return "", errors.Wrap(err, "backend: cache key")
	}
	h := sha256.New()
	enc := gob.NewEncoder(h)
	for _, v := range append([]any{cacheFormat, file, i.Name, i.Version, s.String()}, inputs...) {
		if err := enc.Encode(v); err != nil {
			return "", errors.Wrap(err, "backend: cache key")
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (run *composedRun) analyze(r *Request) (*Result, error) {
	var wg sync.WaitGroup
	var waveErr, loudErr, keyErr error
	out := &Result{}
	if r.Wants(Waveform) {
		wg.Go(func() {
			out.Waveform, waveErr = stage(run, Waveform, func(st Stager, a *Audio) (map[string][]byte, error) {
				return st.Waveform(run.ctx, a)
			})
		})
	}
	if r.Wants(Loudness) {
		wg.Go(func() {
			out.Loudness, loudErr = stage(run, Loudness, func(st Stager, a *Audio) (*loudness.Result, error) {
				return st.Loudness(run.ctx, a)
			})
		})
	}
	g, err := stage(run, Beats, func(st Stager, a *Audio) (*Grid, error) { return st.Beats(run.ctx, a, r.BPMRange) }, r.BPMRange)
	if err != nil {
		wg.Wait()
		return nil, err
	}
	out.BPM, out.Beats = g.BPM, g.Beats
	if r.Wants(Key) {
		wg.Go(func() {
			out.Key, keyErr = stage(run, Key, func(st Stager, a *Audio) (*int, error) { return st.Key(run.ctx, a, g) }, g)
		})
	}
	err = run.structure(r, g, out)
	wg.Wait()
	return out, errors.Join(err, keyErr, waveErr, loudErr)
}

func (run *composedRun) structure(r *Request, g *Grid, out *Result) error {
	if !r.Wants(Phrase) && !r.Wants(Cues) {
		return nil
	}
	pssi, err := stage(run, Phrase, func(st Stager, a *Audio) ([]byte, error) { return st.Phrase(run.ctx, a, g, r.PriorKey) }, g,
		r.PriorKey)
	if err != nil {
		return err
	}
	if r.Wants(Phrase) {
		out.PSSI = pssi
	}
	if !r.Wants(Cues) || pssi == nil {
		return nil
	}
	out.Cues, err = stage(run, Cues, func(st Stager, a *Audio) ([]Cue, error) { return st.Cues(run.ctx, a, g, pssi) }, g, pssi)
	return err
}

const cacheFormat = "deadbea7-stage-cache-1"

// ! Cacheable reports whether results of a backend at this version may be cached: development
// ! builds (no version, "(devel)", "+dirty") change without their version changing.
func Cacheable(version string) bool {
	return version != "" && version != "(devel)" && !strings.HasSuffix(version, "+dirty")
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

func (c *Cache) put(key string, v any) error {
	p := c.path(key)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return errors.Wrap(err, "backend: cache")
	}
	f, err := os.CreateTemp(filepath.Dir(p), key+".*")
	if err != nil {
		return errors.Wrap(err, "backend: cache")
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
		return errors.Wrap(err, "backend: cache")
	}
	return nil
}
