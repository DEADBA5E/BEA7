package golden

import (
	"bytes"
	"testing"
)

func TestWired(t *testing.T) {
	t.Run("tracks", func(t *testing.T) {
		for name, want := range map[string]int{"collection": 5, "stages": 16, "wired": 16} {
			t.Run(name, func(t *testing.T) {
				n := map[string]int{"collection": len(Collection()), "stages": len(stages), "wired": len(Wired())}[name]
				if n != want {
					t.Errorf("%d entries, want %d", n, want)
				}
			})
		}
	})
	t.Run("tags", func(t *testing.T) {
		for _, name := range []string{"PQT2", "PQTZ", "PSSI", "PVBR"} {
			t.Run(name, func(t *testing.T) {
				for _, tr := range Wired() {
					if b := tr.Tag(name); len(b) < 12 || string(b[:4]) != name {
						t.Errorf("%s: %s is not a %s tag", tr.ID, tr.File, name)
					}
					if _, ok := WiredStages(tr.ID); !ok {
						t.Errorf("%s: no stage digests", tr.ID)
					}
				}
			})
		}
	})
	t.Run("mask", func(t *testing.T) {
		for name, tc := range map[string]struct{ in, want []byte }{
			"header": {bytes.Repeat([]byte{7}, 0x20), append(append(bytes.Repeat([]byte{7}, 0x1d), 0), 7, 7)},
			"short":  {[]byte("PSSI"), []byte("PSSI")},
		} {
			t.Run(name, func(t *testing.T) {
				in := bytes.Clone(tc.in)
				if got := MaskPSSI(in); !bytes.Equal(got, tc.want) || !bytes.Equal(in, tc.in) {
					t.Errorf("MaskPSSI %x, want %x (input left as is)", got, tc.want)
				}
			})
		}
	})
}
