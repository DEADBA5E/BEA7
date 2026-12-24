package rekordbox

import (
	"debug/macho"
	"strings"
	"testing"

	"github.com/cockroachdb/errors"
)

func symbolLib(names ...string) []byte {
	cmd := lcSpec{body: make([]byte, 16), cmd: uint32(macho.LoadCmdSymtab)}
	b := machO(mhDylib, 0x400, cmd)
	at := uint32(len(b))
	strtab := []byte{0}
	for i, n := range names {
		b = le.AppendUint32(b, uint32(len(strtab)))
		b = append(b, 0xe, 1, 0, 0)
		b = le.AppendUint64(b, 0x100000000+uint64(i)*4)
		strtab = append(append(strtab, n...), 0)
	}
	for i, v := range []uint32{at, uint32(len(names)), uint32(len(b)), uint32(len(strtab))} {
		le.PutUint32(b[headerSize64+8+4*i:], v)
	}
	return append(b, strtab...)
}

func TestSymbolHeader(t *testing.T) {
	names := []byte("first __Zfirst\nsecond __Zsecond\n")
	t.Run("resolved", func(t *testing.T) {
		got, err := symbolHeader(symbolLib("__Zother", "__Zfirst", "__Zsecond"), names)
		if err != nil {
			t.Fatal(err)
		}
		if want := "#define RB_first 0x100000004ULL\n#define RB_second 0x100000008ULL\n"; string(got) != want {
			t.Errorf("got %s, want %s", got, want)
		}
	})
	t.Run("reject", func(t *testing.T) {
		for name, lib := range map[string][]byte{
			"ambiguous": symbolLib("__Zfirst", "__Zsecond", "__Zsecond"),
			"missing":   symbolLib("__Zfirst"),
		} {
			t.Run(name, func(t *testing.T) {
				if _, err := symbolHeader(lib, names); !errors.Is(err, ErrVersion) || !strings.Contains(err.Error(), "second") {
					t.Errorf("error %v, want ErrVersion naming second", err)
				}
			})
		}
	})
}
