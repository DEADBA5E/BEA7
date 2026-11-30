package anlz

import (
	"encoding/binary"
	"os"

	"github.com/cockroachdb/errors"
)

var ErrNoTag = errors.New("anlz: tag not found")

type File struct {
	Tags map[string][]byte
}

func Read(path string) (*File, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.Wrap(err, "anlz")
	}
	f, err := Parse(b)
	if err != nil {
		return nil, errors.Wrapf(err, "anlz: %s", path)
	}
	return f, nil
}

func Parse(b []byte) (*File, error) {
	be := binary.BigEndian
	if len(b) < 12 || string(b[:4]) != "PMAI" {
		return nil, errors.New("anlz: not an ANLZ file")
	}
	f := &File{Tags: map[string][]byte{}}
	for off := int(be.Uint32(b[4:])); off+12 <= len(b); {
		n := int(be.Uint32(b[off+8:]))
		if n < 12 || off+n > len(b) {
			return nil, errors.Newf("anlz: tag at %d of %d bytes overruns the file", off, n)
		}
		name := string(b[off : off+4])
		if _, ok := f.Tags[name]; !ok {
			f.Tags[name] = b[off : off+n]
		}
		off += n
	}
	return f, nil
}

func (f *File) Tag(name string) ([]byte, error) {
	if t, ok := f.Tags[name]; ok {
		return t, nil
	}
	return nil, errors.Wrap(ErrNoTag, name)
}
