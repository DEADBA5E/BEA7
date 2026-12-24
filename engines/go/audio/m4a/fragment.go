package m4a

import (
	"encoding/binary"

	"github.com/cockroachdb/errors"
)

const (
	tMoof           = 0x6d6f6f66
	tMvex           = 0x6d766578
	tTfhd           = 0x74666864
	tTkhd           = 0x746b6864
	tTraf           = 0x74726166
	tTrex           = 0x74726578
	tTrun           = 0x7472756e
	tfhdBaseIsMoof  = 0x20000
	tfhdBaseOffset  = 0x1
	tfhdDescription = 0x2
	tfhdDuration    = 0x8
	tfhdSize        = 0x10
	trunComposition = 0x800
	trunDataOffset  = 0x1
	trunDuration    = 0x100
	trunFirstFlags  = 0x4
	trunFlags       = 0x400
	trunSize        = 0x200
)

var errFragment = errors.New("m4a: malformed movie fragment")

func children(d []byte, start, end int64) ([]atom, error) {
	var out []atom
	for at := start; at+8 <= end; {
		size, header := int64(binary.BigEndian.Uint32(d[at:])), int64(8)
		switch size {
		case 0:
			size = end - at
		case 1:
			if at+16 > end {
				return nil, errFragment
			}
			size, header = int64(binary.BigEndian.Uint64(d[at+8:])), 16
		}
		if size < header || size > end-at {
			return nil, errFragment
		}
		out = append(out, atom{data: at + header, size: size - header, typ: binary.BigEndian.Uint32(d[at+4:])})
		at += size
	}
	return out, nil
}

func fragmented(r *rd, atoms []atom) bool {
	if stsz, ok := find(atoms, tStsz); !ok || r.u32(stsz.data+8) != 0 {
		return false
	}
	top, err := children(r.d, 0, int64(len(r.d)))
	return err == nil && hasAtom(top, tMoof)
}

type sampleDefaults struct{ duration, size uint32 }

// ! rekordbox has no fragment support, so this is an extension: the frames are what the same samples
// ! would give in stts, stsz and stco (doc/spec/13-aac.md).
func fragmentMap(r *rd, atoms []atom, info *Info) error {
	top, err := children(r.d, 0, int64(len(r.d)))
	if err != nil {
		return err
	}
	track := trackID(r, atoms)
	var defaults sampleDefaults
	for _, a := range top {
		switch a.typ {
		case tMoov:
			if defaults, err = trackDefaults(r, a, track); err != nil {
				return err
			}
		case tMoof:
			if err := fragment(r, a, track, defaults, info); err != nil {
				return err
			}
		}
	}
	return nil
}

func trackID(r *rd, atoms []atom) uint32 {
	a, _ := find(atoms, tTkhd)
	if r.u8(a.data) == 1 {
		return r.u32(a.data + 20)
	}
	return r.u32(a.data + 12)
}

func trackDefaults(r *rd, moov atom, track uint32) (sampleDefaults, error) {
	boxes, err := children(r.d, moov.data, moov.data+moov.size)
	if err != nil {
		return sampleDefaults{}, err
	}
	mvex, ok := find(boxes, tMvex)
	if !ok {
		return sampleDefaults{}, nil
	}
	boxes, err = children(r.d, mvex.data, mvex.data+mvex.size)
	if err != nil {
		return sampleDefaults{}, err
	}
	for _, b := range boxes {
		if b.typ == tTrex && b.size >= 24 && r.u32(b.data+4) == track {
			return sampleDefaults{duration: r.u32(b.data + 12), size: r.u32(b.data + 16)}, nil
		}
	}
	return sampleDefaults{}, nil
}

func fragment(r *rd, moof atom, track uint32, defaults sampleDefaults, info *Info) error {
	boxes, err := children(r.d, moof.data, moof.data+moof.size)
	if err != nil {
		return err
	}
	start := moof.data - 8
	if r.u32(start) != uint32(moof.size+8) || r.u32(start+4) != tMoof {
		start = moof.data - 16
	}
	for i, b := range boxes {
		if b.typ != tTraf {
			continue
		}
		runs, err := children(r.d, b.data, b.data+b.size)
		if err != nil {
			return err
		}
		head, ok := find(runs, tTfhd)
		if !ok || head.size < 8 {
			return errFragment
		}
		if r.u32(head.data+4) != track {
			continue
		}
		base, use := start, defaults
		flags, at := r.u32(head.data)&0xffffff, head.data+8
		if flags&tfhdBaseOffset != 0 {
			base = int64(r.u32(at))<<32 | int64(r.u32(at+4))
			at += 8
		} else if flags&tfhdBaseIsMoof == 0 && hasAtom(boxes[:i], tTraf) {
			return errors.Wrap(errFragment, "track data follows another track's")
		}
		if flags&tfhdDescription != 0 {
			at += 4
		}
		if flags&tfhdDuration != 0 {
			use.duration = r.u32(at)
			at += 4
		}
		if flags&tfhdSize != 0 {
			use.size = r.u32(at)
			at += 4
		}
		if at > head.data+head.size {
			return errFragment
		}
		next := base
		for _, run := range runs {
			if run.typ != tTrun {
				continue
			}
			if next, err = sampleRun(r, run, base, next, use, info); err != nil {
				return err
			}
		}
	}
	return nil
}

func sampleRun(r *rd, run atom, base, next int64, defaults sampleDefaults, info *Info) (int64, error) {
	if run.size < 8 {
		return 0, errFragment
	}
	flags, count, at, end := r.u32(run.data)&0xffffff, r.u32(run.data+4), run.data+8, run.data+run.size
	if flags&trunDataOffset != 0 {
		next = base + int64(int32(r.u32(at)))
		at += 4
	}
	if flags&trunFirstFlags != 0 {
		at += 4
	}
	for range count {
		s := defaults
		for _, f := range []struct {
			flag  uint32
			value *uint32
		}{{trunDuration, &s.duration}, {trunSize, &s.size}, {trunFlags, nil}, {trunComposition, nil}} {
			if flags&f.flag == 0 {
				continue
			}
			if at+4 > end {
				return 0, errFragment
			}
			if f.value != nil {
				*f.value = r.u32(at)
			}
			at += 4
		}
		size, dur := int64(s.size), int(s.duration)
		if size == 0 || next < 0 || next > int64(len(r.d))-size {
			return 0, errors.Wrap(errFragment, "sample outside the file")
		}
		if info.SBR {
			dur <<= 1
		}
		info.Frames = append(info.Frames, Frame{Dur: dur, Offset: next, Pos: info.Length, Size: int(size)})
		info.MaxDur = max(info.MaxDur, dur)
		info.Length += dur
		next += size
	}
	return next, nil
}
