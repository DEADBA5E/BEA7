//go:build !(darwin && arm64 && cgo)

// ! SPDX-License-Identifier: LGPL-2.1-only

package main

import "github.com/cockroachdb/errors"

func dumpTables(string, string) ([]byte, error) {
	return nil, errors.New("gen: dumping the tables needs macOS with cgo and rekordbox installed")
}
