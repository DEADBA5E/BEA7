package pipeline

import (
	"runtime/debug"
	"testing"
)

func TestVersion(t *testing.T) {
	t.Run("module", func(t *testing.T) {
		for _, tc := range []struct {
			bi   debug.BuildInfo
			name string
			want string
		}{
			{debug.BuildInfo{Main: debug.Module{Path: modulePath, Version: "v1.2.0"}}, "command", "v1.2.0"},
			{debug.BuildInfo{Main: debug.Module{Path: modulePath, Version: "(devel)"}}, "devel", "(devel)"},
			{debug.BuildInfo{Deps: []*debug.Module{{Path: "example.com/x", Version: "v9"}, {Path: modulePath, Version: "v1.3.0"}},
				Main: debug.Module{Path: "example.com/app", Version: "v5.0.0"}}, "library", "v1.3.0"},
			{debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Replace: &debug.Module{Path: "../DEADBEA7"}, Version: "v1.3.0"}},
				Main: debug.Module{Path: "example.com/app", Version: "v5.0.0"}}, "replaced-local", "(devel)"},
			{debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Replace: &debug.Module{Path: "example.com/fork", Version: "v1.3.1"},
				Version: "v1.3.0"}}, Main: debug.Module{Path: "example.com/app", Version: "v5.0.0"}}, "replaced-fork", "example.com/fork@v1.3.1"},
			{debug.BuildInfo{Main: debug.Module{Path: "example.com/app", Version: "v5.0.0"}}, "absent", "(devel)"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := versionIn(&tc.bi); got != tc.want {
					t.Errorf("version %q, want %q", got, tc.want)
				}
			})
		}
	})
}
