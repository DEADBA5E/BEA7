package waveform

import (
	"encoding/binary"

	"github.com/cockroachdb/errors"
)

var ErrNotImplemented = errors.New("waveform: not implemented")

type Input struct {
	Channels int
	L, R     []float32
	ReaderSR int
	SR       int
}

type Result struct {
	BandDetail   []byte
	BandPreview  []byte
	ColorDetail  []byte
	ColorPreview []byte
	Detail       []byte
	Normalize    [3]uint16
	Preview      []byte
	Tiny         []byte
}

func Analyze(in Input) (*Result, error) {
	r := &Result{}
	var err error
	if r.Preview, r.Tiny, r.Detail, err = mono(in); err != nil {
		return nil, err
	}
	if err := color(in, r); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Result) Tags() map[string][]byte {
	return map[string][]byte{
		"PWAV": tag("PWAV", 0x14, r.Preview, uint32(len(r.Preview)), 0x10000),
		"PWV2": tag("PWV2", 0x14, r.Tiny, uint32(len(r.Tiny)), 0x10000),
		"PWV3": tag("PWV3", 0x18, r.Detail, 1, uint32(len(r.Detail)), 0x960000),
		"PWV4": tag("PWV4", 0x18, r.ColorPreview, 6, uint32(len(r.ColorPreview)/6), 0),
		"PWV5": tag("PWV5", 0x18, r.ColorDetail, 2, uint32(len(r.ColorDetail)/2), 0x960305),
		"PWV6": tag("PWV6", 0x14, r.BandPreview, 3, uint32(len(r.BandPreview)/3)),
		"PWV7": tag("PWV7", 0x18, r.BandDetail, 3, uint32(len(r.BandDetail)/3), 0x960000),
		"PWVC": normalizeTag(r.Normalize),
	}
}

func tag(name string, header int, body []byte, fields ...uint32) []byte {
	b := make([]byte, header, header+len(body))
	copy(b, name)
	binary.BigEndian.PutUint32(b[4:], uint32(header))
	binary.BigEndian.PutUint32(b[8:], uint32(header+len(body)))
	for i, f := range fields {
		binary.BigEndian.PutUint32(b[12+4*i:], f)
	}
	return append(b, body...)
}

func normalizeTag(n [3]uint16) []byte {
	b := make([]byte, 0x14)
	copy(b, "PWVC")
	binary.BigEndian.PutUint32(b[4:], 0x0e)
	binary.BigEndian.PutUint32(b[8:], 0x14)
	for i, v := range n {
		binary.BigEndian.PutUint16(b[0x0e+2*i:], v)
	}
	return b
}
