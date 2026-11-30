package rekordbox

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"io"

	"github.com/cockroachdb/errors"
)

const (
	headerSize64  = 32
	lcIDDylib     = 0xd
	lcLoadDylink  = 0xe
	lcMain        = 0x80000028
	lcSegment64   = 0x19
	magic64       = 0xfeedfacf
	mhDylib       = 6
	mhExecute     = 2
	section64Size = 80
	segment64Size = 72
)

var le = binary.LittleEndian

func Arm64Slice(r io.ReaderAt) ([]byte, error) {
	if ff, err := macho.NewFatFile(r); err == nil {
		defer ff.Close()
		for _, a := range ff.Arches {
			if a.Cpu == macho.CpuArm64 {
				buf := make([]byte, a.Size)
				if _, err := r.ReadAt(buf, int64(a.Offset)); err != nil {
					return nil, errors.Wrap(err, "rekordbox: read arm64 slice")
				}
				return buf, nil
			}
		}
		return nil, errors.New("rekordbox: universal binary has no arm64 slice")
	}
	f, err := macho.NewFile(r)
	if err != nil {
		return nil, errors.Wrap(err, "rekordbox: not a Mach-O file")
	}
	defer f.Close()
	if f.Cpu != macho.CpuArm64 {
		return nil, errors.Newf("rekordbox: Mach-O is %v, want arm64", f.Cpu)
	}
	sr := io.NewSectionReader(r, 0, 1<<62)
	return io.ReadAll(sr)
}

func PatchDylib(bin []byte, installName string) ([]byte, error) {
	if len(bin) < headerSize64 || le.Uint32(bin) != magic64 {
		return nil, errors.New("rekordbox: not a 64-bit little-endian Mach-O")
	}
	if ft := le.Uint32(bin[12:]); ft != mhExecute {
		return nil, errors.Newf("rekordbox: Mach-O file type %d, want an executable (%d)", ft, mhExecute)
	}
	ncmds, sizeofcmds := le.Uint32(bin[16:]), le.Uint32(bin[20:])
	end := headerSize64 + int(sizeofcmds)
	if end > len(bin) {
		return nil, errors.New("rekordbox: load commands run past the end of the file")
	}
	limit := len(bin)
	var kept [][]byte
	insertAt, removed := -1, 0
	for off, i := headerSize64, uint32(0); i < ncmds; i++ {
		if off+8 > end {
			return nil, errors.Newf("rekordbox: load command %d is truncated", i)
		}
		cmd, size := le.Uint32(bin[off:]), int(le.Uint32(bin[off+4:]))
		if size < 8 || off+size > end {
			return nil, errors.Newf("rekordbox: load command %d has a bad size %d", i, size)
		}
		lc := bin[off : off+size]
		switch cmd {
		case lcMain, lcLoadDylink:
			if insertAt < 0 {
				insertAt = len(kept)
			}
			removed++
		case lcSegment64:
			limit = min(limit, firstSectionOffset(lc, limit))
			kept = append(kept, lc)
		case lcIDDylib:
			return nil, errors.New("rekordbox: Mach-O already has LC_ID_DYLIB")
		default:
			kept = append(kept, lc)
		}
		off += size
	}
	if removed == 0 {
		return nil, errors.New("rekordbox: Mach-O has neither LC_MAIN nor LC_LOAD_DYLINKER")
	}
	id := idDylib(installName)
	kept = append(kept[:insertAt], append([][]byte{id}, kept[insertAt:]...)...)
	cmds := bytes.Join(kept, nil)
	if headerSize64+len(cmds) > limit {
		return nil, errors.Newf("rekordbox: no room for LC_ID_DYLIB: load commands need %d bytes, the first section starts at %d",
			headerSize64+len(cmds), limit)
	}
	out := bytes.Clone(bin)
	le.PutUint32(out[12:], mhDylib)
	le.PutUint32(out[16:], uint32(len(kept)))
	le.PutUint32(out[20:], uint32(len(cmds)))
	clear(out[headerSize64:max(end, headerSize64+len(cmds))])
	copy(out[headerSize64:], cmds)
	return out, nil
}

func firstSectionOffset(seg []byte, limit int) int {
	if len(seg) < segment64Size {
		return limit
	}
	nsects := int(le.Uint32(seg[64:]))
	for k := range nsects {
		s := segment64Size + k*section64Size
		if s+section64Size > len(seg) {
			break
		}
		if off := int(le.Uint32(seg[s+48:])); off > 0 && le.Uint64(seg[s+40:]) > 0 {
			limit = min(limit, off)
		}
	}
	return limit
}

func idDylib(name string) []byte {
	size := (24 + len(name) + 1 + 7) &^ 7
	b := make([]byte, size)
	le.PutUint32(b, lcIDDylib)
	le.PutUint32(b[4:], uint32(size))
	le.PutUint32(b[8:], 24)
	le.PutUint32(b[16:], 0x10000)
	le.PutUint32(b[20:], 0x10000)
	copy(b[24:], name)
	return b
}
