package ml

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/cockroachdb/errors"
	"github.com/csquared/deadalyze/client"

	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/engines/go/loudness"
)

var stages = []backend.Stage{backend.Beats, backend.Key}

type Backend struct {
	engine  *client.Engine
	in      *installer
	run     sync.Mutex
	startMu sync.Mutex
}

func New() *Backend { return &Backend{} }

func (b *Backend) Info(context.Context) (*backend.Info, error) {
	version, err := b.version()
	if err != nil {
		return nil, err
	}
	return &backend.Info{Calls: stages, Name: "ml", Stages: stages, Version: version}, nil
}

func (b *Backend) version() (string, error) {
	b.startMu.Lock()
	eng := b.engine
	b.startMu.Unlock()
	if eng != nil && eng.Version != "" && os.Getenv(EnvBundle) == "" {
		return eng.Version, nil
	}
	if root := os.Getenv(EnvBundle); root != "" {
		var m manifest
		data, err := os.ReadFile(filepath.Join(root, "manifest.json"))
		if err != nil {
			return "", errors.Wrapf(err, "ml: %s", EnvBundle)
		}
		if err := json.Unmarshal(data, &m); err != nil {
			return "", errors.Wrapf(err, "ml: %s", EnvBundle)
		}
		return m.Version + "+dirty", nil
	}
	in, err := b.installer()
	if err != nil {
		return "", err
	}
	if in.release == "latest" {
		return "", nil
	}
	return in.release, nil
}

func (b *Backend) installer() (*installer, error) {
	if b.in != nil {
		return b.in, nil
	}
	return defaultInstaller()
}

func (b *Backend) start(ctx context.Context) (*client.Engine, error) {
	b.startMu.Lock()
	defer b.startMu.Unlock()
	if b.engine != nil {
		return b.engine, nil
	}
	root := os.Getenv(EnvBundle)
	if root == "" {
		in, err := b.installer()
		if err != nil {
			return nil, err
		}
		if root, err = in.install(ctx); err != nil {
			return nil, err
		}
	}
	eng, err := client.At(root)
	if err != nil {
		return nil, errors.Wrap(err, "ml")
	}
	eng.Stderr = os.Stderr
	b.engine = eng
	return eng, nil
}

func (b *Backend) Analyze(ctx context.Context, r *backend.Request) (*backend.Result, error) {
	tasks := []string{client.TaskGrid}
	if r.Wants(backend.Key) {
		tasks = append(tasks, client.TaskKey)
	}
	out, err := b.analyze(ctx, r.Path, r.BPMRange, tasks)
	if err != nil {
		return nil, err
	}
	return &backend.Result{BPM: out.grid.BPM, Beats: out.grid.Beats, Key: out.key}, nil
}

type answer struct {
	grid *backend.Grid
	key  *int
}

func (b *Backend) analyze(ctx context.Context, path string, bpmRange int, tasks []string) (*answer, error) {
	s, err := settings(bpmRange)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); err != nil {
		return nil, errors.Wrap(err, "ml")
	}
	eng, err := b.start(ctx)
	if err != nil {
		return nil, err
	}
	b.run.Lock()
	defer b.run.Unlock()
	var (
		out    answer
		failed error
	)
	req := client.Request{Items: []client.Item{{Audio: path, ID: "1", Tasks: tasks}}, Settings: s}
	runErr := eng.Analyze(ctx, req, func(ev client.Event) {
		switch ev.Event {
		case client.GridEvent:
			if g, err := toGrid(ev); err != nil {
				failed = errors.CombineErrors(failed, err)
			} else {
				out.grid = g
			}
		case client.KeyEvent:
			k, err := keyCode(ev.Camelot)
			failed = errors.CombineErrors(failed, err)
			out.key = k
		case client.ItemError:
			failed = errors.CombineErrors(failed, errors.Newf("ml: %s: %s: %s", ev.Task, ev.Code, ev.Message))
		}
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := errors.CombineErrors(failed, runErr); err != nil {
		return nil, err
	}
	if out.grid == nil && tasks[0] == client.TaskGrid {
		return nil, errors.New("ml: the engine answered no grid")
	}
	return &out, nil
}

func (b *Backend) Beats(ctx context.Context, a *backend.Audio, bpmRange int) (*backend.Grid, error) {
	out, err := b.analyze(ctx, a.Source, bpmRange, []string{client.TaskGrid})
	if err != nil {
		return nil, err
	}
	return out.grid, nil
}

func (b *Backend) Key(ctx context.Context, a *backend.Audio, _ *backend.Grid) (*int, error) {
	out, err := b.analyze(ctx, a.Source, 0, []string{client.TaskKey})
	if err != nil {
		return nil, err
	}
	return out.key, nil
}

func (b *Backend) Release(context.Context, *backend.Audio) error { return nil }

func (b *Backend) Close() error { return nil }

func (b *Backend) Cues(context.Context, *backend.Audio, *backend.Grid, []byte) ([]backend.Cue, error) {
	return nil, backend.ErrUnimplemented
}

func (b *Backend) Decode(context.Context, string, string) (*backend.Audio, error) {
	return nil, backend.ErrUnimplemented
}

func (b *Backend) Loudness(context.Context, *backend.Audio) (*loudness.Result, error) {
	return nil, backend.ErrUnimplemented
}

func (b *Backend) Phrase(context.Context, *backend.Audio, *backend.Grid, int) ([]byte, error) {
	return nil, backend.ErrUnimplemented
}

func (b *Backend) Waveform(context.Context, *backend.Audio) (map[string][]byte, error) {
	return nil, backend.ErrUnimplemented
}
