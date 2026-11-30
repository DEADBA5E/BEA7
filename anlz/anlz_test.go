package anlz

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/cockroachdb/errors"
)

func tag(name string, header int, body []byte) []byte {
	b := make([]byte, header, header+len(body))
	copy(b, name)
	binary.BigEndian.PutUint32(b[4:], uint32(header))
	binary.BigEndian.PutUint32(b[8:], uint32(header+len(body)))
	return append(b, body...)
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
		for name, b := range map[string][]byte{
			"duplicate": file(pqtz, tag("PQTZ", 24, nil)),
			"later":     file(tag("PVBR", 16, make([]byte, 4)), pqtz),
		} {
			t.Run(name, func(t *testing.T) {
				f, err := Parse(b)
				if err != nil {
					t.Fatal(err)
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
