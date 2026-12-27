package cli

import (
	"math"
	"os"
	"runtime/debug"
	"strconv"

	"github.com/DEADBA5E/CDB/cli"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/internal/sysmem"
	"github.com/DEADBA5E/DEADBEA7/library"
)

const EnvJobs = "DEADBEA7_JOBS"

// ! coresPerTrack is what one track's analysis keeps busy: measured for the go engine, assumed for the others.
func coresPerTrack(engines []analyze.Backend) int {
	for _, e := range engines {
		if e != analyze.Go {
			return 3
		}
	}
	return 1
}

// ! limits share out the cores and memory: a go engine track keeps little more than one core busy, so the
// ! default is one track per core, fewer when half the free memory doesn't hold that many. The rekordbox and
// ! ml engines keep the old allowance of three cores per track until they are measured.
type limits struct {
	jobs   int
	memory int64
}

// ! memoryBudget is GOMEMLIMIT when set, or else half the memory that is free now.
func memoryBudget() int64 {
	if os.Getenv("GOMEMLIMIT") != "" {
		if l := debug.SetMemoryLimit(-1); l != math.MaxInt64 {
			return l
		}
		return 0
	}
	return int64(min(sysmem.Available()/2, math.MaxInt64))
}

func limitsFor(flag int, env string, cores, coresPerTrack int, memory int64) (limits, error) {
	l := limits{memory: max(memory, 0)}
	switch {
	case flag < 0:
		return l, cli.UsageError("analyze: -jobs takes a positive number")
	case flag > 0:
		l.jobs = flag
	case env != "":
		n, err := strconv.Atoi(env)
		if err != nil || n < 1 {
			return l, cli.UsageError("analyze: %s=%q is not a positive number", EnvJobs, env)
		}
		l.jobs = n
	default:
		l.jobs = cores / max(coresPerTrack, 1)
		if l.memory > 0 {
			l.jobs = min(l.jobs, int(l.memory/library.TrackMemory(0)))
		}
		l.jobs = max(1, l.jobs)
	}
	return l, nil
}

func (l limits) apply() {
	if l.memory > 0 && os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(l.goMemoryLimit())
	}
}

// ! goMemoryLimit is at least what one five-minute track takes, so that little free memory doesn't keep
// ! the garbage collector running without end.
func (l limits) goMemoryLimit() int64 {
	return max(l.memory, library.TrackMemory(0))
}
