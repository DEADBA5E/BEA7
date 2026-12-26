package m4a

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/alac"
)

const sweep = "0.9*sin(2*PI*(40+4000*t)*t)"

func TestALAC(t *testing.T) {
	t.Run("ffmpeg", func(t *testing.T) {
		if testing.Short() {
			t.Skip("encodes ALAC files with FFmpeg")
		}
		if _, err := exec.LookPath("ffmpeg"); err != nil {
			t.Skip("ffmpeg not available")
		}
		for _, tc := range []struct {
			bits    int
			expr    string
			extra   []string
			mono    bool
			name    string
			samples int
		}{
			{bits: 16, expr: "0|0", name: "silence-16", samples: 10000},
			{bits: 24, expr: "0", mono: true, name: "silence-24-mono", samples: 10000},
			{bits: 16, expr: "2*random(0)-1|2*random(1)-1", name: "noise-16", samples: 20000},
			{bits: 24, expr: "2*random(0)-1|2*random(1)-1", name: "noise-24", samples: 20000},
			{bits: 16, expr: "2*random(0)-1", mono: true, name: "noise-16-mono", samples: 20000},
			{bits: 16, expr: sweep + "|0.8*" + sweep, name: "sweep-16", samples: 44100},
			{bits: 24, expr: sweep + "|-0.7*" + sweep, name: "sweep-24", samples: 44100},
			{bits: 16, expr: sweep, mono: true, name: "sweep-16-mono", samples: 44100},
			{bits: 24, expr: sweep, mono: true, name: "sweep-24-mono", samples: 44100},
			{bits: 16, expr: sweep + "|" + sweep, name: "identical-16", samples: 30000},
			{bits: 24, expr: sweep + "|0.5*sin(2*PI*220*t)", extra: []string{"-compression_level", "0"}, name: "verbatim-24", samples: 9000},
			{bits: 16, expr: sweep + "|0.5*sin(2*PI*220*t)", extra: []string{"-compression_level", "0"}, name: "verbatim-16", samples: 9000},
			{bits: 16, expr: sweep + "|0.5*sin(2*PI*220*t)", name: "short-16", samples: 1000},
			{bits: 24, expr: sweep, mono: true, name: "short-24-mono", samples: 1000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "x.m4a")
				src := "aevalsrc=" + tc.expr + ":s=44100,atrim=end_sample=" + strconv.Itoa(tc.samples)
				args := []string{"-v", "error", "-f", "lavfi", "-i", src, "-c:a", "alac", "-sample_fmt", "s16p"}
				if tc.bits == 24 {
					args[len(args)-1] = "s32p"
				}
				args = append(append(args, tc.extra...), path)
				if b, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
					t.Fatalf("ffmpeg: %v %s", err, b)
				}
				info := compareFFmpeg(t, path)
				if info.Bits != tc.bits || info.Length != tc.samples || (info.Channels == 1) != tc.mono {
					t.Errorf("got %v", info)
				}
			})
		}
	})
	t.Run("afconvert", func(t *testing.T) {
		if testing.Short() {
			t.Skip("encodes ALAC files with afconvert")
		}
		for _, tool := range []string{"afconvert", "ffmpeg"} {
			if _, err := exec.LookPath(tool); err != nil {
				t.Skip(tool + " not available")
			}
		}
		for _, tc := range []struct {
			bits int
			expr string
			name string
		}{
			{bits: 16, expr: sweep + "|0.6*" + sweep, name: "sweep-16"},
			{bits: 20, expr: sweep + "|0.6*" + sweep, name: "sweep-20"},
			{bits: 24, expr: sweep + "|0.6*" + sweep, name: "sweep-24"},
			{bits: 32, expr: sweep + "|0.6*" + sweep, name: "sweep-32"},
			{bits: 20, expr: sweep, name: "sweep-20-mono"},
			{bits: 32, expr: sweep, name: "sweep-32-mono"},
			{bits: 24, expr: "2*random(0)-1|2*random(1)-1", name: "noise-24"},
			{bits: 32, expr: "2*random(0)-1|2*random(1)-1", name: "noise-32"},
			{bits: 32, expr: "2*random(0)-1", name: "noise-32-mono"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				wav, path := filepath.Join(dir, "x.wav"), filepath.Join(dir, "x.m4a")
				src := "aevalsrc=" + tc.expr + ":s=48000,atrim=end_sample=30000"
				if b, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", src, "-c:a", "pcm_s32le", wav).CombinedOutput(); err != nil {
					t.Fatalf("ffmpeg: %v %s", err, b)
				}
				flag := map[int]string{16: "1", 20: "2", 24: "3", 32: "4"}[tc.bits]
				if b, err := exec.Command("afconvert", "-f", "m4af", "-d", "alac/"+flag, wav, path).CombinedOutput(); err != nil {
					t.Fatalf("afconvert: %v %s", err, b)
				}
				if info := compareFFmpeg(t, path); info.Bits != tc.bits || info.SampleRate != 48000 {
					t.Errorf("got %v", info)
				}
			})
		}
	})
	t.Run("library", func(t *testing.T) {
		for _, tc := range []struct{ env, name string }{{"RB_ALAC", "files"}} {
			t.Run(tc.name, func(t *testing.T) {
				list := os.Getenv(tc.env)
				if list == "" {
					t.Skip("set RB_ALAC to a list of ALAC .m4a paths to compare with FFmpeg")
				}
				for _, path := range filepath.SplitList(list) {
					t.Logf("%s: %v", filepath.Base(path), compareFFmpeg(t, path))
				}
			})
		}
	})
}

func compareFFmpeg(t *testing.T, path string) *Info {
	t.Helper()
	d, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := Parse(d)
	if err != nil {
		t.Fatal(err)
	}
	c, err := alac.ParseConfig(info.ALAC)
	if err != nil {
		t.Fatal(err)
	}
	dec := alac.NewDecoder(c)
	ch := int(c.NumChannels)
	pcm := make([]int32, int(c.FrameLength)*ch)
	var got []int32
	for _, f := range info.Frames {
		n, err := dec.Decode(d[f.Offset:f.Offset+int64(f.Size)], pcm)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, pcm[:n*ch]...)
	}
	format, width := "s32le", 4
	if c.BitDepth == 16 {
		format, width = "s16le", 2
	}
	raw, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-map", "0:a:0", "-f", format, "-").Output()
	if err != nil {
		t.Fatalf("ffmpeg: %v", err)
	}
	if len(raw) != len(got)*width {
		t.Fatalf("%d samples, ffmpeg %d", len(got), len(raw)/width)
	}
	sh := 32 - uint(c.BitDepth)
	for i, v := range got {
		var want int32
		if width == 2 {
			want = int32(int16(binary.LittleEndian.Uint16(raw[2*i:])))
		} else {
			want, v = int32(binary.LittleEndian.Uint32(raw[4*i:])), v<<sh
		}
		if v != want {
			t.Fatalf("sample %d (frame %d, channel %d): %d, ffmpeg %d", i, i/ch, i%ch, v, want)
		}
	}
	dd, err := decodeALAC(d, info)
	if err != nil {
		t.Fatal(err)
	}
	if len(dd.L) != len(got)/ch {
		t.Fatalf("%d frames, want %d", len(dd.L), len(got)/ch)
	}
	for i := range dd.L {
		l, r := float32(got[i*ch]<<sh)/(1<<31), float32(got[i*ch+ch-1]<<sh)/(1<<31)
		if dd.L[i] != l || dd.R[i] != r {
			t.Fatalf("frame %d: %g %g, want %g %g", i, dd.L[i], dd.R[i], l, r)
		}
	}
	return info
}
