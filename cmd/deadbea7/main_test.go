package main

import (
	"context"
	"strings"
	"testing"

	"github.com/cockroachdb/errors"
)

func TestRun(t *testing.T) {
	t.Run("usage", func(t *testing.T) {
		for name, args := range map[string][]string{"none": nil, "unknown": {"beats", "a.mp3"}} {
			t.Run(name, func(t *testing.T) {
				if err := run(context.Background(), args); err == nil || !strings.HasPrefix(err.Error(), "usage:") {
					t.Errorf("error %v, want the usage", err)
				}
			})
		}
	})
	t.Run("per-file", func(t *testing.T) {
		if err := run(context.Background(), []string{"analyze", "-backend", "tensorflow", "a.mp3"}); !errors.Is(err, errReported) {
			t.Errorf("error %v, want errReported", err)
		}
	})
}
