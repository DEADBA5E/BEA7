package main

import (
	"github.com/DEADBA5E/DEADBEA7/backend/ml"
	"github.com/DEADBA5E/DEADBEA7/backend/plugin"
)

func main() { plugin.Serve(ml.New()) }
