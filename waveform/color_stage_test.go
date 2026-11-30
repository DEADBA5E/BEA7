package waveform

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

const envStages = "RB_WCH"

type wchMeta struct {
	FileSR   int `json:"file_sr"`
	Length   int `json:"length"`
	NCZ      int `json:"ncz"`
	NMS      int `json:"nms"`
	ReaderSR int `json:"reader_sr"`
	SR       int `json:"sr"`
}

func readDump(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func int16s(b []byte) []int16 {
	v := make([]int16, len(b)/2)
	for i := range v {
		v[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return v
}

func firstDiff[T comparable](a, b []T) int {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return i
		}
	}
	if len(a) != len(b) {
		return min(len(a), len(b))
	}
	return -1
}

// ! Stage-by-stage comparison with dumps of the app's own WaveCreator: $RB_WCH/<name> is written by the
// ! research tool, `wch <audio> $RB_WCH/<name>` (library/Wired content ids; synthetic-48000 is a 48 kHz mono
// ! tone WAV with 4 s of digital silence).
func TestColorStages(t *testing.T) {
	root := os.Getenv(envStages)
	if root == "" {
		t.Skipf("%s not set (a directory of per-track dumps written by the research tool wch)", envStages)
	}
	t.Run("wch", func(t *testing.T) {
		for _, name := range []string{"110633200", "206113548", "76160460", "synthetic-48000"} {
			t.Run(name, func(t *testing.T) {
				dir := filepath.Join(root, name)
				if _, err := os.Stat(dir); err != nil {
					t.Skip(err)
				}
				checkStages(t, dir)
			})
		}
	})
}

func checkStages(t *testing.T, dir string) {
	{
		{
			var m wchMeta
			if err := json.Unmarshal(readDump(t, dir, "meta.json"), &m); err != nil {
				t.Fatal(err)
			}
			pcm := int16s(readDump(t, dir, "pcm.bin"))
			L, R := make([]float32, len(pcm)/2), make([]float32, len(pcm)/2)
			for i := range L {
				L[i], R[i] = float32(pcm[2*i]), float32(pcm[2*i+1])
			}
			c := newCreator(len(L)+1, m.ReaderSR)
			if c.nms != m.NMS || c.ncz != m.NCZ {
				t.Fatalf("nms/ncz = %d/%d, want %d/%d", c.nms, c.ncz, m.NMS, m.NCZ)
			}
			filt := readDump(t, dir, "filt.bin")
			for i, f := range c.filters {
				got := []float64{f.b0, f.b1, f.b2, 1, f.a1, f.a2}
				for j, g := range got {
					if w := math.Float64frombits(binary.LittleEndian.Uint64(filt[48*i+8*j:])); math.Float64bits(g) != math.Float64bits(w) {
						t.Errorf("filter %d coef %d = %x, want %x", i, j, math.Float64bits(g), math.Float64bits(w))
					}
				}
			}
			c.feed(L, R, 2*m.SR)
			for _, s := range []struct {
				got  []int16
				name string
			}{{got: c.ms12, name: "ms12.bin"}, {got: c.ms10, name: "ms10.bin"}, {got: c.ms6, name: "ms6.bin"}} {
				want := int16s(readDump(t, dir, s.name))
				if i := firstDiff(s.got, want); i >= 0 {
					t.Errorf("%s: first difference at %d of %d (got %v, want %v)", s.name, i, len(want), s.got[i:min(i+6, len(s.got))], want[i:min(i+6, len(want))])
				}
			}
			whole := readDump(t, dir, "whole.bin")
			for o, col := range c.whole() {
				for j, v := range col {
					if w := math.Float32frombits(binary.LittleEndian.Uint32(whole[24*o+4*j:])); math.Float32bits(v) != math.Float32bits(w) {
						t.Fatalf("whole[%d][%d] = %v, want %v", o, j, v, w)
					}
				}
			}
			cz := c.colorZoom()
			wantCZ := int16s(readDump(t, dir, "czoom.bin"))
			for i := range cz {
				if i >= len(wantCZ) || cz[i] != uint16(wantCZ[i]) {
					t.Fatalf("colour zoom differs at %d of %d", i, len(wantCZ))
				}
			}
			b3, coef := c.bandsWhole()
			if want := readDump(t, dir, "b3whole.bin"); !bytes.Equal(b3, want) {
				t.Errorf("3-band whole differs at %d", firstDiff(b3, want))
			}
			wc := int16s(readDump(t, dir, "coef.bin"))
			if coef != [3]uint16{uint16(wc[0]), uint16(wc[1]), uint16(wc[2])} {
				t.Errorf("coef = %v, want %v", coef, wc)
			}
			if got, want := c.bandsZoom(coef), readDump(t, dir, "b3zoom.bin"); !bytes.Equal(got, want) {
				t.Errorf("3-band zoom differs at %d of %d", firstDiff(got, want), len(want))
			}
		}
	}
}
