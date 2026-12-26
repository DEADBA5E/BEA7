package m4a

import (
	"encoding/binary"
	"fmt"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/alac"
)

type Frame struct {
	Dur    int
	Offset int64
	Pos    int
	Size   int
}

type Info struct {
	ALAC           []byte
	ASC            []byte
	Bits           int
	Channels       int
	FileSampleRate int
	Frames         []Frame
	Length         int
	MaxDur         int
	ObjectType     int
	SBR            bool
	SampleRate     int
}

type atom struct {
	data int64
	size int64
	typ  uint32
}

const (
	tAlac = 0x616c6163
	tCo64 = 0x636f3634
	tEsds = 0x65736473
	tFtyp = 0x66747970
	tMdat = 0x6d646174
	tMdhd = 0x6d646864
	tMoov = 0x6d6f6f76
	tMp4a = 0x6d703461
	tStco = 0x7374636f
	tStsc = 0x73747363
	tStsz = 0x7374737a
	tStts = 0x73747473
	tTrak = 0x7472616b
)

// ! unsorted: FileReadMp4::s_atomTable @0x1038e5648 entries {type, parent, child offset}
var atomTable = []struct {
	typ, parent uint32
	child       int64
}{
	{tFtyp, 0, -1}, {tMoov, 0, 0}, {0x6d766864, tMoov, -1}, {tTrak, tMoov, 0}, {0x746b6864, tTrak, -1},
	{0x6d646961, tTrak, 0}, {tMdhd, 0x6d646961, -1}, {0x68646c72, 0x6d646961, -1}, {0x6d696e66, 0x6d646961, 0},
	{0x736d6864, 0x6d696e66, -1}, {0x7374626c, 0x6d696e66, 0}, {0x73747364, 0x7374626c, 8},
	{tMp4a, 0x73747364, 28}, {tEsds, tMp4a, -1}, {tAlac, 0x73747364, -1}, {0x64726d73, 0x73747364, -1},
	{tStts, 0x7374626c, -1}, {tStsc, 0x7374626c, -1}, {tStsz, 0x7374626c, -1}, {tStco, 0x7374626c, -1},
	{tCo64, 0x7374626c, -1}, {tMdat, 0, -1},
}

// ! FileReadMp4::getAtomMap(start, len, parent) @0x10283fc08
func atomMap(d []byte, out []atom, start, length int64, parent, codec uint32) []atom {
	be32 := func(o int64) (uint32, bool) {
		if o < 0 || o+4 > int64(len(d)) {
			return 0, false
		}
		return binary.BigEndian.Uint32(d[o:]), true
	}
	for pos := int64(0); pos < length; {
		at := start + pos
		sz, ok := be32(at)
		if !ok || sz == 0 {
			return out
		}
		typ, _ := be32(at + 4)
		size := int64(sz)
		hdr := int64(8)
		if sz == 1 {
			if at+16 > int64(len(d)) {
				return out
			}
			size = int64(binary.BigEndian.Uint64(d[at+8:]))
			hdr = 16
			if size < 1 || size > 0x7fffffff {
				return out
			}
		}
		idx := -1
		for i, e := range atomTable {
			if e.typ == typ {
				if e.parent == 0 || e.parent == parent {
					idx = i
				}
				break
			}
		}
		if idx >= 0 && !hasAtom(out, typ) {
			out = append(out, atom{data: at + hdr, size: size - hdr, typ: typ})
			if c := atomTable[idx].child; c != -1 {
				n := min(size-hdr, length-hdr-c)
				out = atomMap(d, out, at+hdr+c, n, typ, codec)
			}
			if typ == tTrak && !hasAtom(out, codec) {
				for len(out) > 0 {
					last := out[len(out)-1].typ
					out = out[:len(out)-1]
					if last == tTrak {
						break
					}
				}
			}
		}
		pos += size
	}
	return out
}

func hasAtom(a []atom, t uint32) bool {
	for _, x := range a {
		if x.typ == t {
			return true
		}
	}
	return false
}

func find(a []atom, t uint32) (atom, bool) {
	for _, x := range a {
		if x.typ == t {
			return x, true
		}
	}
	return atom{}, false
}

var (
	ErrFormat  = errors.New("m4a: unsupported channel count or sample size")
	ErrNoTrack = errors.New("m4a: no AAC (esds) or ALAC track, or no mdat")
)

// ! FileReadMp4::analyze(bool) @0x1028446e8 up to decoderOpen
func Parse(d []byte) (*Info, error) {
	atoms := atomMap(d, nil, 0, int64(len(d)), 0, tEsds)

	if !hasAtom(atoms, tEsds) || !hasAtom(atoms, tMdat) {
		if a := atomMap(d, nil, 0, int64(len(d)), 0, tAlac); hasAtom(a, tAlac) && hasAtom(a, tMdat) {
			return parseALAC(d, a)
		}
		return nil, ErrNoTrack
	}
	r := &rd{d: d}
	es, _ := find(atoms, tEsds)
	asc := esdsConfig(d, es)
	if len(asc) == 0 {
		return nil, ErrNoTrack
	}
	info := &Info{ASC: asc}

	var ts int
	if m, ok := find(atoms, tMdhd); ok {
		if r.u8(m.data) == 1 {
			ts = int(r.u16(m.data + 0x16))
		} else {
			ts = int(r.u16(m.data + 0xe))
		}
	}
	if a, ok := find(atoms, tMp4a); ok {
		info.Channels = int(r.u16(a.data + 0x10))
		info.Bits = int(r.u16(a.data + 0x12))
		if ts == 0 {
			ts = int(r.u16(a.data + 0x18))
		}
	}
	info.FileSampleRate, info.SampleRate = ts, ts
	c := parseASC(asc)
	info.ObjectType = c.aot
	if ts <= 24000 && c.sr > 0 && c.extSR/c.sr == 2 {
		info.SampleRate, info.SBR = ts<<1, true
	}
	if info.Channels < 1 || info.Channels > 2 || info.Bits != 16 {
		return nil, ErrFormat
	}
	if err := frames(r, atoms, info); err != nil {
		return nil, err
	}
	return info, nil
}

func frames(r *rd, atoms []atom, info *Info) error {
	read := frameMap
	if fragmented(r, atoms) {
		read = fragmentMap
	}
	if err := read(r, atoms, info); err != nil {
		return err
	}
	if len(info.Frames) == 0 {
		return errors.New("m4a: empty frame map")
	}
	return nil
}

// ! rekordbox reads ALAC with FileReadAlac (doc/spec/13-aac.md §1), whose atom parsing is not
// ! traced. The rate is the cookie's 32-bit one, since hi-res timescales overflow getFormat's
// ! 16 bits.
func parseALAC(d []byte, atoms []atom) (*Info, error) {
	r := &rd{d: d}
	e, _ := find(atoms, tAlac)
	at, end := e.data+28, min(e.data+e.size, int64(len(d)))
	size := int64(r.u32(at))
	if size < 12 || at+size > end || r.u32(at+4) != tAlac {
		return nil, errors.Wrap(alac.ErrConfig, "m4a")
	}
	cookie := d[at : at+size]
	c, err := alac.ParseConfig(cookie)
	if err != nil {
		return nil, errors.Wrap(err, "m4a")
	}
	if c.NumChannels > 2 {
		return nil, ErrFormat
	}
	info := &Info{ALAC: cookie, Bits: int(c.BitDepth), Channels: int(c.NumChannels), SampleRate: int(c.SampleRate)}
	if info.SampleRate == 0 {
		if m, ok := find(atoms, tMdhd); ok {
			info.SampleRate = int(r.u32(m.data + 0xc))
			if r.u8(m.data) == 1 {
				info.SampleRate = int(r.u32(m.data + 0x14))
			}
		}
	}
	info.FileSampleRate = info.SampleRate
	if err := frames(r, atoms, info); err != nil {
		return nil, err
	}
	return info, nil
}

type rd struct{ d []byte }

func (r *rd) u8(o int64) uint32 {
	if o < 0 || o >= int64(len(r.d)) {
		return 0
	}
	return uint32(r.d[o])
}
func (r *rd) u16(o int64) uint32 {
	if o < 0 || o+2 > int64(len(r.d)) {
		return 0
	}
	return uint32(binary.BigEndian.Uint16(r.d[o:]))
}
func (r *rd) u32(o int64) uint32 {
	if o < 0 || o+4 > int64(len(r.d)) {
		return 0
	}
	return binary.BigEndian.Uint32(r.d[o:])
}

// ! FileReadMp4::getFrameMap(int* len, bool sbr) @0x102840c90
func frameMap(r *rd, atoms []atom, info *Info) error {
	stts, ok1 := find(atoms, tStts)
	stsz, ok2 := find(atoms, tStsz)
	stsc, ok3 := find(atoms, tStsc)
	co, ok4 := find(atoms, tStco)
	wide := false
	if !ok4 {
		co, ok4 = find(atoms, tCo64)
		wide = true
	}
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return errors.New("m4a: missing sample table atom")
	}
	type tsEnt struct{ count, delta int }
	var tse []tsEnt
	for i, n := 0, int(r.u32(stts.data+4)); i < n; i++ {
		o := stts.data + 8 + int64(8*i)
		if o+8 > stts.data+stts.size {
			break
		}
		d := int(r.u32(o + 4))
		if info.SBR {
			d <<= 1
		}
		tse = append(tse, tsEnt{count: int(r.u32(o)), delta: d})
	}
	var offs []int64
	for i, n := 0, int(r.u32(co.data+4)); i < n; i++ {
		if wide {
			o := co.data + 8 + int64(8*i)
			if o+8 > co.data+co.size {
				break
			}
			offs = append(offs, int64(r.u32(o+4))) // ! the app keeps the low 32 bits
		} else {
			o := co.data + 8 + int64(4*i)
			if o+4 > co.data+co.size {
				break
			}
			offs = append(offs, int64(r.u32(o)))
		}
	}
	type scEnt struct{ first, per int }
	var sce []scEnt
	for i, n := 0, int(r.u32(stsc.data+4)); i < n; i++ {
		o := stsc.data + 8 + int64(12*i)
		if o+12 > stsc.data+stsc.size {
			break
		}
		sce = append(sce, scEnt{int(r.u32(o)), int(r.u32(o + 4))})
	}
	sce = append(sce, scEnt{len(offs) + 1, 0})
	if len(tse) == 0 || len(offs) == 0 || len(sce) < 2 {
		return errors.New("m4a: empty sample table")
	}
	fixed := int(r.u32(stsz.data+4) & 0x7fffffff)
	count := int(r.u32(stsz.data + 8))
	ti, tleft := 0, tse[0].count
	dur := tse[0].delta
	ci, si := 0, 0
	inChunk := 0
	off := offs[0]
	pos := 0
	for i := 0; i < count; i++ {
		if tleft < 1 {
			ti++
			if ti >= len(tse) {
				return nil // ! the app returns without setting the length
			}
			tleft, dur = tse[ti].count, tse[ti].delta
		}
		if inChunk >= sce[si].per {
			ci++
			if ci >= len(offs) {
				return nil
			}
			off = offs[ci]
			if ci+1 >= sce[si+1].first && si+2 < len(sce) {
				si++
			}
			inChunk = 0
		}
		size := fixed
		if fixed == 0 {
			o := stsz.data + 12 + int64(4*i)
			if o+4 > stsz.data+stsz.size {
				break
			}
			size = int(r.u32(o) & 0x7fffffff)
		}
		info.Frames = append(info.Frames, Frame{Dur: dur, Offset: off, Pos: pos, Size: size})
		info.MaxDur = max(info.MaxDur, dur)
		pos += dur
		off += int64(size)
		inChunk++
		tleft--
	}
	info.Length = pos
	return nil
}

func esdsConfig(d []byte, es atom) []byte {
	end := min(es.data+es.size, int64(len(d)))
	p := es.data + 4
	readLen := func() int {
		n := 0
		for k := 0; k < 4 && p < end; k++ {
			b := d[p]
			p++
			n = n<<7 | int(b&0x7f)
			if b&0x80 == 0 {
				break
			}
		}
		return n
	}
	for p < end {
		tag := d[p]
		p++
		n := readLen()
		switch tag {
		case 3:
			if p+3 > end {
				return nil
			}
			fl := d[p+2]
			p += 3
			if fl&0x80 != 0 {
				p += 2
			}
			if fl&0x40 != 0 && p < end {
				p += 1 + int64(d[p])
			}
			if fl&0x20 != 0 {
				p += 2
			}
		case 4:
			p += 13
		case 5:
			if p+int64(n) > end {
				return nil
			}
			return append([]byte(nil), d[p:p+int64(n)]...)
		default:
			p += int64(n)
		}
	}
	return nil
}

var srTable = [...]int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}

type ascInfo struct{ aot, ch, extSR, sr int }

func parseASC(b []byte) ascInfo {
	br := bitReader{b: b}
	var c ascInfo
	aot := func() int {
		a := br.get(5)
		if a == 31 {
			a = 32 + br.get(6)
		}
		return a
	}
	srf := func() int {
		i := br.get(4)
		if i == 15 {
			return br.get(24)
		}
		if i < len(srTable) {
			return srTable[i]
		}
		return 0
	}
	c.aot = aot()
	c.sr = srf()
	c.ch = br.get(4)
	if c.aot == 5 || c.aot == 29 {
		c.extSR = srf()
		c.aot = aot()
	}
	return c
}

type bitReader struct {
	b   []byte
	pos int
}

func (r *bitReader) get(n int) int {
	v := 0
	for range n {
		bit := 0
		if r.pos>>3 < len(r.b) {
			bit = int(r.b[r.pos>>3]>>(7-uint(r.pos&7))) & 1
		}
		v = v<<1 | bit
		r.pos++
	}
	return v
}

func (i *Info) String() string {
	if i.ALAC != nil {
		return fmt.Sprintf("alac sr=%d ch=%d bits=%d frames=%d len=%d", i.SampleRate, i.Channels, i.Bits, len(i.Frames), i.Length)
	}
	return fmt.Sprintf("sr=%d fileSR=%d ch=%d sbr=%v aot=%d asc=%x frames=%d len=%d", i.SampleRate, i.FileSampleRate,
		i.Channels, i.SBR, i.ObjectType, i.ASC, len(i.Frames), i.Length)
}
