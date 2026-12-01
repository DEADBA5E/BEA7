package main

import (
	"github.com/DEADBA5E/DEADBEA7/backend/plugin"
	"github.com/DEADBA5E/DEADBEA7/engines/rekordbox"
)

func main() { plugin.Serve(rekordbox.Backend()) }
