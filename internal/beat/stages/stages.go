package stages

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

const EnvDir = "RB_STAGES"

type Track struct {
	Dir  string
	ID   string
	Meta map[string]any
}

func Load(t testing.TB, set, id string) Track {
	t.Helper()
	root := os.Getenv(EnvDir)
	if root == "" {
		t.Skipf("set %s to a DEADBEA7-v0 stage dump directory (re/dump_stages.py output) to run the %s tests", EnvDir, set)
	}
	d := filepath.Join(root, set, id)
	b, err := os.ReadFile(filepath.Join(d, "meta.json"))
	if err != nil {
		t.Skipf("no %s stage dump for %s: %v", set, id, err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return Track{Dir: d, ID: id, Meta: m}
}

func (tr Track) Bytes(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(tr.Dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (tr Track) Int(key string) int { return int(tr.Meta[key].(float64)) }

func (tr Track) I16(t testing.TB, name string) []int16 {
	b := tr.Bytes(t, name)
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return out
}

func (tr Track) F32(t testing.TB, name string) []float32 {
	b := tr.Bytes(t, name)
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out
}

func SHA256(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
