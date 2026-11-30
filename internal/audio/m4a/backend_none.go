//go:build !cgo || !(linux || darwin)

package m4a

import "github.com/cockroachdb/errors"

func DefaultBackend() Backend { return nil }

func (FFmpeg) Open(string, []byte, *Info) (Decoder, error) {
	return nil, errors.New("m4a: the FFmpeg backend needs cgo on linux or darwin")
}
