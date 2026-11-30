package main

import (
	"github.com/DEADBA5E/DEADBEA7/backend/plugin"
	"github.com/DEADBA5E/DEADBEA7/rekordbox"
)

func main() { plugin.Serve(rekordbox.Backend()) }
