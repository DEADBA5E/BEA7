//go:build embedassets

package assets

import (
	"embed"
	"io/fs"
)

//go:embed all:files
var files embed.FS

var embedded = func() fs.FS {
	s, err := fs.Sub(files, "files")
	if err != nil {
		panic(err)
	}
	return s
}()
