package research

import (
	"context"
	"embed"
	"maps"
	"slices"

	"github.com/DEADBA5E/DEADBEA7/engines/rekordbox"
	"github.com/cockroachdb/errors"
)

//go:embed csrc/*.c
var csrc embed.FS

var Tools = map[string][]string{
	"ba2h": {"csrc/ba2h.c", "csrc/probe.c"},
	"cueh": {"csrc/cueh.c"},
	"keyh": {"csrc/keyh.c", "csrc/probe.c"},
	"rdh":  {"csrc/rdh.c"},
	"ssah": {"csrc/ssah.c", "csrc/probe.c", "csrc/trace.c"},
	"wch":  {"csrc/wch.c"},
}

func Build(ctx context.Context, rt *rekordbox.Runtime) ([]string, error) {
	if rt.Version != rekordbox.ResearchVersion {
		return nil, errors.Mark(errors.Newf("research: the stage drivers call fixed addresses of rekordbox %s, not %s", rekordbox.ResearchVersion, rt.Version), rekordbox.ErrVersion)
	}
	var out []string
	for _, name := range slices.Sorted(maps.Keys(Tools)) {
		if err := rt.Compile(ctx, name, csrc, Tools[name]...); err != nil {
			return out, errors.Wrapf(err, "research: build %s", name)
		}
		out = append(out, rt.Bin(name))
	}
	return out, nil
}
