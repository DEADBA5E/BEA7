package cli

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/DEADBA5E/CDB/folder"
	"github.com/DEADBA5E/CDB/source"
	cdb "github.com/DEADBA5E/CDB/v2"
	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/library"
)

func filesIn(ctx context.Context, src string, isDir bool) ([]string, error) {
	var files []string
	if isDir {
		src, err := filepath.EvalSymlinks(src)
		if err != nil {
			return nil, errors.Wrap(err, "source")
		}
		err = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if strings.HasPrefix(d.Name(), ".") && p != src {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type().IsRegular() && folder.IsAudio(p) {
				files = append(files, p)
			}
			return ctx.Err()
		})
		return files, errors.Wrap(err, "source")
	}
	t, err := source.Resolve(ctx, []string{src})
	if err != nil {
		return nil, err
	}
	db, err := cdb.OpenReadOnly(ctx, t[0].Library)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tracks, err := library.Tracks(ctx, db, nil)
	for _, tr := range tracks {
		rel := filepath.FromSlash(tr.Path)
		if !filepath.IsLocal(rel) {
			return nil, errors.Newf("source: path %q leaves the content root", tr.Path)
		}
		files = append(files, filepath.Join(t[0].Root, rel))
	}
	return files, err
}
