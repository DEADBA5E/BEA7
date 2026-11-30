package fixture

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"testing/fstest"
)

type Record struct {
	Band int32
	C    int32
	Flag uint8
	Iv   float32
	Pos  int32
	X4   uint32
}

type Track struct {
	Dir  string
	ID   string
	Meta map[string]any
}

func (r Record) Bits() [6]uint32 {
	return [6]uint32{uint32(r.Band), uint32(r.C), uint32(r.Flag), math.Float32bits(r.Iv), uint32(r.Pos), r.X4}
}

const EnvStages = "RB_STAGES"

func Cache(name string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", ".cache", name)
}

func Dir(t testing.TB, env, name string) string {
	t.Helper()
	dir := dataDir(env, name)
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("no recorded data at %s: set %s (doc/spec/00-overview.md, test data)", dir, env)
	}
	return dir
}

func dataDir(env, name string) string {
	if dir := os.Getenv(env); dir != "" {
		return dir
	}
	return Cache(name)
}

func Stage(t testing.TB, set, id string) Track {
	t.Helper()
	Dir(t, EnvStages, "stages")
	tr, ok, err := LookupStage(set, id)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Skipf("no stage dump for %s/%s", set, id)
	}
	return tr
}

func LookupStage(set, id string) (Track, bool, error) {
	dir := filepath.Join(dataDir(EnvStages, "stages"), set, id)
	b, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return Track{}, false, nil
	}
	var meta map[string]any
	if err := json.Unmarshal(b, &meta); err != nil {
		return Track{}, false, err
	}
	return Track{Dir: dir, ID: id, Meta: meta}, true, nil
}

func (tr Track) Bytes(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(tr.Dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (tr Track) I16(t testing.TB, name string) []int16 { return I16(tr.Bytes(t, name)) }

func (tr Track) I32(t testing.TB, name string) []int32 {
	b := tr.Bytes(t, name)
	out := make([]int32, len(b)/4)
	for i := range out {
		out[i] = int32(binary.LittleEndian.Uint32(b[4*i:]))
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

func (tr Track) Records(t testing.TB, name string) []Record { return Records(tr.Bytes(t, name)) }

func (tr Track) Int(key string) int { return int(tr.Meta[key].(float64)) }

func (tr Track) Bool(key string) bool { return tr.Meta[key].(bool) }

func (tr Track) F32Bits(key string) float32 { return math.Float32frombits(uint32(tr.Int(key))) }

func (tr Track) Map(key string) map[string]int64 {
	out := map[string]int64{}
	for k, v := range tr.Meta[key].(map[string]any) {
		out[k] = int64(v.(float64))
	}
	return out
}

func I16(b []byte) []int16 {
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return out
}

func Records(b []byte) []Record {
	out := make([]Record, len(b)/24)
	for i := range out {
		r := b[24*i:]
		out[i] = Record{
			Band: int32(binary.LittleEndian.Uint32(r[16:])),
			C:    int32(binary.LittleEndian.Uint32(r[12:])),
			Flag: r[20],
			Iv:   math.Float32frombits(binary.LittleEndian.Uint32(r[8:])),
			Pos:  int32(binary.LittleEndian.Uint32(r)),
			X4:   binary.LittleEndian.Uint32(r[4:]),
		}
	}
	return out
}

func Bundle(t testing.TB, path string) fs.FS {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{}
	r := tar.NewReader(z)
	for {
		h, err := r.Next()
		if err == io.EOF {
			return files
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.ToSlash(filepath.Clean(h.Name))] = &fstest.MapFile{Data: b}
	}
}

func Click(sr, bpmX100, seconds int) []int16 {
	n := sr * seconds
	pcm := make([]int16, 2*n)
	seed := uint32(12345)
	burst := sr / 16
	for k := 0; ; k++ {
		start := k * sr * 6000 / bpmX100
		if start >= n {
			return pcm
		}
		amp := 9000
		if k%4 == 0 {
			amp = 20000
		}
		for i := 0; i < burst && start+i < n; i++ {
			seed = seed*1664525 + 1013904223
			noise := int(int16(seed >> 16))
			tri := (i*55*4*1024/sr)%1024 - 512
			if (i*55*4/sr)%2 == 1 {
				tri = -tri
			}
			v := (amp*(burst-i)/burst)*tri/512 + noise*(burst-i)/burst/8
			l, r := &pcm[2*(start+i)], &pcm[2*(start+i)+1]
			*l = int16(max(-32768, min(32767, int(*l)+v)))
			*r = int16(max(-32768, min(32767, int(*r)+v*7/8)))
		}
	}
}

func SHA256(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func Digest(values ...any) string {
	h := sha256.New()
	for _, v := range values {
		if err := binary.Write(h, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}
