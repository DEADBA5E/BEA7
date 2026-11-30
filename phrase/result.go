package phrase

import (
	"encoding/binary"

	"github.com/cockroachdb/errors"
)

type Phrase struct {
	Aori    int
	Beat    int
	Beat4   int
	FillIn  int
	FillPos int
	Judge   int
	Kind    int
	Moriage int
	Pos16   int
	Pos4    int
	Pos8    int
}

type Result struct {
	BeatPos  int
	EndBeat  int
	FirstMs  int
	Header1C int
	Header1D int
	Mood     int
	Phrases  []Phrase
}

func (r *Result) PSSI() []byte {
	n := len(r.Phrases)
	out := make([]byte, 0x20+24*n)
	be := binary.BigEndian
	copy(out, "PSSI")
	be.PutUint32(out[4:], 0x20)
	be.PutUint32(out[8:], uint32(0x20+24*n))
	be.PutUint32(out[12:], 24)
	be.PutUint16(out[16:], uint16(n))
	be.PutUint16(out[18:], uint16(r.Mood))
	be.PutUint16(out[0x1a:], uint16(r.EndBeat))
	out[0x1c] = byte(r.Header1C)
	out[0x1d] = byte(r.Header1D)
	for i, p := range r.Phrases {
		e := out[0x20+24*i:]
		for k, v := range []int{i + 1, p.Beat, p.Kind, flag(p.Beat4), flag(p.Moriage), p.Judge, p.Pos4, p.Pos8, p.Pos16, flag(p.Aori), flag(p.FillIn), p.FillPos} {
			be.PutUint16(e[2*k:], uint16(v))
		}
	}
	return out
}

func flag(v int) int {
	if v != 0 {
		return 1
	}
	return 0
}

func ParsePSSI(b []byte) (*Result, error) {
	be := binary.BigEndian
	if len(b) < 0x20 || string(b[:4]) != "PSSI" {
		return nil, errors.New("phrase: not a PSSI tag")
	}
	n := int(be.Uint16(b[0x10:]))
	if int(be.Uint32(b[8:])) != len(b) || len(b) != 0x20+24*n || be.Uint32(b[12:]) != 24 {
		return nil, errors.Newf("phrase: PSSI tag of %d bytes does not hold %d entries", len(b), n)
	}
	r := &Result{
		EndBeat:  int(be.Uint16(b[0x1a:])),
		Header1C: int(b[0x1c]),
		Header1D: int(b[0x1d]),
		Mood:     int(be.Uint16(b[0x12:])),
		Phrases:  make([]Phrase, n),
	}
	for i := range r.Phrases {
		e := b[0x20+24*i:]
		f := func(k int) int { return int(be.Uint16(e[2*k:])) }
		r.Phrases[i] = Phrase{
			Aori:    f(9),
			Beat:    f(1),
			Beat4:   f(3),
			FillIn:  f(10),
			FillPos: f(11),
			Judge:   f(5),
			Kind:    f(2),
			Moriage: f(4),
			Pos16:   f(8),
			Pos4:    f(6),
			Pos8:    f(7),
		}
	}
	return r, nil
}
