package rekordbox

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"os"
	"slices"
	"strings"
	"testing"
)

type lcSpec struct {
	body []byte
	cmd  uint32
}

func segment(sectOff uint32) lcSpec {
	b := make([]byte, segment64Size-8+section64Size)
	copy(b, "__TEXT")
	le.PutUint32(b[64-8:], 1)
	s := b[segment64Size-8:]
	copy(s, "__text")
	copy(s[16:], "__TEXT")
	le.PutUint64(s[40:], 4)
	le.PutUint32(s[48:], sectOff)
	return lcSpec{body: b, cmd: lcSegment64}
}

func dylinker() lcSpec {
	b := make([]byte, 24)
	le.PutUint32(b, 12)
	copy(b[4:], "/usr/lib/dyld")
	return lcSpec{body: b, cmd: lcLoadDylink}
}

func mainCmd() lcSpec { return lcSpec{body: make([]byte, 16), cmd: lcMain} }

func machO(ft uint32, sectOff uint32, cmds ...lcSpec) []byte {
	var lc []byte
	for _, c := range cmds {
		lc = le.AppendUint32(lc, c.cmd)
		lc = le.AppendUint32(lc, uint32(8+len(c.body)))
		lc = append(lc, c.body...)
	}
	h := le.AppendUint32(nil, magic64)
	h = le.AppendUint32(h, uint32(macho.CpuArm64))
	h = le.AppendUint32(h, 0)
	h = le.AppendUint32(h, ft)
	h = le.AppendUint32(h, uint32(len(cmds)))
	h = le.AppendUint32(h, uint32(len(lc)))
	h = append(h, make([]byte, 8)...)
	b := append(h, lc...)
	if int(sectOff) < len(b) {
		sectOff = uint32(len(b))
	}
	for off := headerSize64; off < len(b); off += int(le.Uint32(b[off+4:])) {
		if le.Uint32(b[off:]) == lcSegment64 {
			le.PutUint32(b[off+segment64Size+48:], sectOff)
		}
	}
	b = append(b, make([]byte, int(sectOff)+4-len(b))...)
	copy(b[sectOff:], "\xc0\x03\x5f\xd6")
	return b
}

func fat(cpu macho.Cpu, slice []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, 0xcafebabe)
	b = binary.BigEndian.AppendUint32(b, 1)
	b = binary.BigEndian.AppendUint32(b, uint32(cpu))
	b = binary.BigEndian.AppendUint32(b, 0)
	b = binary.BigEndian.AppendUint32(b, 0x1000)
	b = binary.BigEndian.AppendUint32(b, uint32(len(slice)))
	b = binary.BigEndian.AppendUint32(b, 12)
	b = append(b, make([]byte, 0x1000-len(b))...)
	return append(b, slice...)
}

func loadCmds(t *testing.T, b []byte) []uint32 {
	t.Helper()
	f, err := macho.NewFile(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if f.Type != macho.TypeDylib {
		t.Errorf("file type %v, want dylib", f.Type)
	}
	var cmds []uint32
	for _, l := range f.Loads {
		raw := l.Raw()
		cmds = append(cmds, le.Uint32(raw))
		if le.Uint32(raw) == lcIDDylib {
			if name := strings.TrimRight(string(raw[24:]), "\x00"); name != InstallName {
				t.Errorf("LC_ID_DYLIB name %q, want %q", name, InstallName)
			}
		}
	}
	return cmds
}

func TestMachO(t *testing.T) {
	t.Run("patch", func(t *testing.T) {
		for _, tc := range []struct {
			bin  []byte
			name string
			want []uint32
		}{
			{machO(mhExecute, 0x400, segment(0x400), dylinker(), mainCmd()), "exec", []uint32{lcSegment64, lcIDDylib}},
			{machO(mhExecute, 0x400, mainCmd(), segment(0x400)), "main-first", []uint32{lcIDDylib, lcSegment64}},
			{machO(mhExecute, 0, segment(0), dylinker(), mainCmd()), "exact-fit", []uint32{lcSegment64, lcIDDylib}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				out, err := PatchDylib(tc.bin, InstallName)
				if err != nil {
					t.Fatal(err)
				}
				if len(out) != len(tc.bin) {
					t.Errorf("size %d, want %d", len(out), len(tc.bin))
				}
				if got := loadCmds(t, out); !slices.Equal(got, tc.want) {
					t.Errorf("load commands %#x, want %#x", got, tc.want)
				}
				if !bytes.Equal(out[len(out)-4:], tc.bin[len(tc.bin)-4:]) {
					t.Error("section data moved")
				}
			})
		}
	})
	t.Run("reject", func(t *testing.T) {
		for _, tc := range []struct {
			bin  []byte
			name string
			want string
		}{
			{machO(mhExecute, 0, segment(0), mainCmd()), "no-room", "no room"},
			{machO(mhExecute, 0x400, segment(0x400)), "no-main", "neither"},
			{machO(mhDylib, 0x400, segment(0x400), mainCmd()), "dylib", "file type"},
			{[]byte("not a mach-o file at all, just text"), "garbage", "64-bit"},
			{machO(mhExecute, 0x400, lcSpec{body: make([]byte, 16), cmd: lcIDDylib}, mainCmd()), "has-id", "already"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := PatchDylib(tc.bin, InstallName); err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("error %v, want %q", err, tc.want)
				}
			})
		}
	})
	t.Run("slice", func(t *testing.T) {
		thin := machO(mhExecute, 0x400, segment(0x400), mainCmd())
		for _, tc := range []struct {
			bin  []byte
			name string
			ok   bool
		}{
			{thin, "thin", true},
			{fat(macho.CpuArm64, thin), "fat-arm64", true},
			{fat(macho.CpuAmd64, thin), "fat-amd64", false},
			{[]byte("plain text"), "garbage", false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got, err := Arm64Slice(bytes.NewReader(tc.bin))
				if tc.ok != (err == nil) {
					t.Fatalf("error %v, want ok=%v", err, tc.ok)
				}
				if tc.ok && !bytes.Equal(got, thin) {
					t.Error("slice differs from the thin binary")
				}
			})
		}
	})
	t.Run("system", func(t *testing.T) {
		for _, tc := range []struct{ name, path string }{
			{"true", "/usr/bin/true"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				f, err := os.Open(tc.path)
				if err != nil {
					t.Skipf("no system Mach-O: %v", err)
				}
				defer f.Close()
				slice, err := Arm64Slice(f)
				if err != nil {
					t.Skipf("no arm64 slice in %s: %v", tc.path, err)
				}
				out, err := PatchDylib(slice, InstallName)
				if err != nil {
					t.Fatal(err)
				}
				cmds := loadCmds(t, out)
				for _, c := range cmds {
					if c == lcMain || c == lcLoadDylink {
						t.Errorf("load command %#x left in place", c)
					}
				}
			})
		}
	})
}
