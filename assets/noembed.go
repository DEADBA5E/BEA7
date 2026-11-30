//go:build !embedassets

package assets

import "io/fs"

var embedded fs.FS
