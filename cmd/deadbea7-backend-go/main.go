package main

import (
	"github.com/DEADBA5E/DEADBEA7/backend/plugin"
	"github.com/DEADBA5E/DEADBEA7/pipeline"
)

func main() { plugin.Serve(pipeline.DefaultBackend()) }
