package assets

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
	"os"

	"github.com/cockroachdb/errors"
)

const (
	NumPointers  = 0xc8d4 / 4
	NumStates    = 0x13910 / 4
	TablesDigest = "d8f0d21269dc57c784d94782f43bc046effa777fcc4a1156c2f68f4e66edc249"
)

type Tables struct {
	Pointers      []uint32
	Probabilities []float64
	States        []uint32
}

func (t *Tables) bytes() []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, t.States)
	_ = binary.Write(&b, binary.LittleEndian, t.Pointers)
	_ = binary.Write(&b, binary.LittleEndian, t.Probabilities)
	return b.Bytes()
}

func (t *Tables) Digest() string {
	h := sha256.Sum256(t.bytes())
	return hex.EncodeToString(h[:])
}

// ! The tracker's double log of the probabilities is only proven equal to Apple libm on the
// ! 7.2.14 tables, so any other tables are rejected.
func (t *Tables) Check() error {
	if len(t.Pointers) == 0 || int(t.Pointers[len(t.Pointers)-1]) != len(t.States) ||
		len(t.Probabilities) != len(t.States) {
		return errors.New("assets: inconsistent CSR tables")
	}
	if d := t.Digest(); d != TablesDigest {
		return errors.Newf("assets: DBN tables digest %s, want %s (not rekordbox 7.2.14?)", d, TablesDigest)
	}
	return nil
}

var tableSymbols = [3]string{
	"__ZN6madmomL12param_statesE",
	"__ZN6madmomL14param_pointersE",
	"__ZN6madmomL19param_probabilitiesE",
}

const (
	cpuTypeARM64 = 0x0100000c
	lcSegment64  = 0x19
	lcSymtab     = 0x2
)

func arm64Slice(buf []byte) (int, error) {
	be, le := binary.BigEndian, binary.LittleEndian
	if len(buf) < 32 {
		return 0, errors.New("assets: file too short")
	}
	switch magic := be.Uint32(buf); magic {
	case 0xcafebabe, 0xcafebabf:
		n := int(be.Uint32(buf[4:]))
		for i := range n {
			var cpu uint32
			var off uint64
			if magic == 0xcafebabe {
				r := buf[8+20*i:]
				cpu, off = be.Uint32(r), uint64(be.Uint32(r[8:]))
			} else {
				r := buf[8+32*i:]
				cpu, off = be.Uint32(r), be.Uint64(r[8:])
			}
			if cpu == cpuTypeARM64 {
				return int(off), nil
			}
		}
		return 0, errors.New("assets: no arm64 slice")
	}
	if le.Uint32(buf) != 0xfeedfacf {
		return 0, errors.New("assets: not a 64-bit Mach-O")
	}
	return 0, nil
}

func ReadMachO(path string) (*Tables, error) {
	buf, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.Wrap(err, "assets")
	}
	t, err := parseMachO(buf)
	if err != nil {
		return nil, errors.Wrap(err, path)
	}
	return t, t.Check()
}

func parseMachO(buf []byte) (_ *Tables, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.Newf("assets: malformed Mach-O: %v", r)
		}
	}()
	le := binary.LittleEndian
	base, err := arm64Slice(buf)
	if err != nil {
		return nil, err
	}
	type seg struct{ fileoff, filesize, vmaddr uint64 }
	var segs []seg
	var symoff, nsyms, stroff uint32
	haveSymtab := false
	ncmds := int(le.Uint32(buf[base+16:]))
	p := base + 32
	for range ncmds {
		cmd, size := le.Uint32(buf[p:]), int(le.Uint32(buf[p+4:]))
		switch cmd {
		case lcSegment64:
			r := buf[p+24:]
			segs = append(segs, seg{fileoff: le.Uint64(r[16:]), filesize: le.Uint64(r[24:]), vmaddr: le.Uint64(r)})
		case lcSymtab:
			symoff, nsyms, stroff = le.Uint32(buf[p+8:]), le.Uint32(buf[p+12:]), le.Uint32(buf[p+16:])
			haveSymtab = true
		}
		p += size
	}
	if !haveSymtab {
		return nil, errors.New("assets: no LC_SYMTAB (stripped binary?)")
	}
	var addrs [3]uint64
	found := 0
	for i := 0; i < int(nsyms) && found < 3; i++ {
		r := buf[base+int(symoff)+16*i:]
		s := base + int(stroff) + int(le.Uint32(r))
		e := bytes.IndexByte(buf[s:], 0)
		name := string(buf[s : s+e])
		for k, sym := range tableSymbols {
			if name == sym && addrs[k] == 0 {
				addrs[k] = le.Uint64(r[8:])
				found++
			}
		}
	}
	nbytes := [3]int{NumStates * 4, NumPointers * 4, NumStates * 8}
	var raw [3][]byte
	for k := range tableSymbols {
		va := addrs[k]
		if va == 0 {
			return nil, errors.Newf("assets: symbol %s not found", tableSymbols[k])
		}
		off := -1
		for _, s := range segs {
			if s.vmaddr <= va && va < s.vmaddr+s.filesize {
				off = base + int(s.fileoff+(va-s.vmaddr))
				break
			}
		}
		if off < 0 {
			return nil, errors.Newf("assets: %s @ %#x not file-backed", tableSymbols[k], va)
		}
		raw[k] = buf[off : off+nbytes[k]]
	}
	t := &Tables{
		Pointers:      make([]uint32, NumPointers),
		Probabilities: make([]float64, NumStates),
		States:        make([]uint32, NumStates),
	}
	for i := range t.States {
		t.States[i] = le.Uint32(raw[0][4*i:])
		t.Probabilities[i] = math.Float64frombits(le.Uint64(raw[2][8*i:]))
	}
	for i := range t.Pointers {
		t.Pointers[i] = le.Uint32(raw[1][4*i:])
	}
	return t, nil
}

var tablesMagic = [8]byte{'R', 'B', 'D', 'B', 'N', 'T', 'B', '1'}

func EncodeTables(t *Tables) ([]byte, error) {
	if err := t.Check(); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.Write(tablesMagic[:])
	_ = binary.Write(&b, binary.LittleEndian, [3]uint32{uint32(len(t.States)), uint32(len(t.Pointers)), uint32(len(t.Probabilities))})
	b.Write(t.bytes())
	return b.Bytes(), nil
}

func DecodeTables(buf []byte) (*Tables, error) {
	if len(buf) < 20 || !bytes.Equal(buf[:8], tablesMagic[:]) {
		return nil, errors.New("assets: not a DBN table file")
	}
	le := binary.LittleEndian
	ns, np, nq := int(le.Uint32(buf[8:])), int(le.Uint32(buf[12:])), int(le.Uint32(buf[16:]))
	if len(buf) != 20+4*ns+4*np+8*nq {
		return nil, errors.New("assets: DBN table file has the wrong size")
	}
	t := &Tables{Pointers: make([]uint32, np), Probabilities: make([]float64, nq), States: make([]uint32, ns)}
	r := buf[20:]
	for i := range t.States {
		t.States[i] = le.Uint32(r[4*i:])
	}
	r = r[4*ns:]
	for i := range t.Pointers {
		t.Pointers[i] = le.Uint32(r[4*i:])
	}
	r = r[4*np:]
	for i := range t.Probabilities {
		t.Probabilities[i] = math.Float64frombits(le.Uint64(r[8*i:]))
	}
	return t, t.Check()
}
