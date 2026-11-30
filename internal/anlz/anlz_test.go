package anlz

import (
	"bytes"
	"encoding/binary"
	"testing"
	"unicode/utf16"

	"github.com/cockroachdb/errors"
)

func tag(name string, header int, body []byte) []byte {
	b := make([]byte, header, header+len(body))
	copy(b, name)
	binary.BigEndian.PutUint32(b[4:], uint32(header))
	binary.BigEndian.PutUint32(b[8:], uint32(header+len(body)))
	return append(b, body...)
}

func ppth(path string) []byte {
	var body []byte
	for _, c := range append(utf16.Encode([]rune(path)), 0) {
		body = binary.BigEndian.AppendUint16(body, c)
	}
	t := tag("PPTH", 16, body)
	binary.BigEndian.PutUint32(t[12:], uint32(len(body)))
	return t
}

func file(tags ...[]byte) []byte {
	b := tag("PMAI", 28, nil)
	for _, t := range tags {
		b = append(b, t...)
	}
	binary.BigEndian.PutUint32(b[8:], uint32(len(b)))
	return b
}

func TestParse(t *testing.T) {
	t.Run("tags", func(t *testing.T) {
		pqtz := tag("PQTZ", 24, []byte{0, 1, 0x23, 0x28, 0, 0, 1, 0xa7})
		for name, tc := range map[string]struct {
			b    []byte
			path string
		}{
			"ascii":   {file(ppth("/Music/a.mp3"), pqtz, tag("PQTZ", 24, nil)), "/Music/a.mp3"},
			"unicode": {file(pqtz, ppth("/Music/Sigur Rós/ný.flac")), "/Music/Sigur Rós/ný.flac"},
		} {
			t.Run(name, func(t *testing.T) {
				f, err := Parse(tc.b)
				if err != nil {
					t.Fatal(err)
				}
				if p, err := f.Path(); err != nil || p != tc.path {
					t.Errorf("path %q, %v; want %q", p, err, tc.path)
				}
				if got, err := f.Tag("PQTZ"); err != nil || !bytes.Equal(got, pqtz) {
					t.Errorf("PQTZ %x, %v; want the first one", got, err)
				}
				if _, err := f.Tag("PSSI"); !errors.Is(err, ErrNoTag) {
					t.Errorf("PSSI: %v, want ErrNoTag", err)
				}
			})
		}
	})
	t.Run("reject", func(t *testing.T) {
		good := file(tag("PQTZ", 24, make([]byte, 8)))
		for name, b := range map[string][]byte{
			"magic":   append([]byte("PMAX"), good[4:]...),
			"overrun": good[:len(good)-1],
			"short":   good[:8],
		} {
			t.Run(name, func(t *testing.T) {
				if _, err := Parse(b); err == nil {
					t.Error("accepted")
				}
			})
		}
	})
}
