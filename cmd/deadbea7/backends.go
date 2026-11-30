package main

import (
	"context"
	"encoding/json"
	"flag"
	"maps"
	"os"
	"slices"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/backend/plugin"
)

type backendInfo struct {
	Error   string   `json:"error,omitempty"`
	Name    string   `json:"name"`
	Path    string   `json:"path,omitempty"`
	Stages  []string `json:"stages,omitempty"`
	Version string   `json:"version,omitempty"`
}

func backendsCmd(ctx context.Context, args []string) error {
	fl := flag.NewFlagSet("backends", flag.ContinueOnError)
	if err := fl.Parse(args); err != nil {
		return err
	}
	found := plugin.List()
	found[string(analyze.Go)] = ""
	enc := json.NewEncoder(os.Stdout)
	for _, name := range slices.Sorted(maps.Keys(found)) {
		out := backendInfo{Name: name, Path: found[name]}
		if err := describe(ctx, name, &out); err != nil {
			out.Error = err.Error()
		}
		if err := enc.Encode(out); err != nil {
			return err
		}
	}
	return nil
}

func describe(ctx context.Context, name string, out *backendInfo) error {
	b, err := analyze.Open(analyze.Backend(name))
	if err != nil {
		return err
	}
	i, err := b.Info(ctx)
	if err != nil {
		return err
	}
	out.Version = i.Version
	for _, s := range i.Stages {
		out.Stages = append(out.Stages, s.String())
	}
	return nil
}
