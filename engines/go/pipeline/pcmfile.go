package pipeline

import (
	"bufio"
	"encoding/binary"
	"io"
	"os"

	"github.com/cockroachdb/errors"
)

const pcmMagic = "DB7PCM\x00\x01"

const (
	rightNone = iota
	rightSame
	rightOwn
)

const mlIsLegacy = 1

var le = binary.LittleEndian

// ! WritePCM stores a decoded track in the shared PCM format (doc/spec/18-backends.md): the exact
// ! float32 samples of both readers, so a backend that reads it analyzes the same bits as the one
// ! that decoded.
func WritePCM(path string, d *Decoded) error {
	f, err := os.Create(path)
	if err != nil {
		return errors.Wrap(err, "pipeline: write PCM")
	}
	w := bufio.NewWriterSize(f, 1<<20)
	err = writePCM(w, d)
	if ferr := w.Flush(); err == nil {
		err = ferr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return errors.Wrap(err, "pipeline: write PCM")
}

func writePCM(w io.Writer, d *Decoded) error {
	var flags uint32
	if sameStream(d.Legacy, d.ML) {
		flags |= mlIsLegacy
	}
	if _, err := w.Write(le.AppendUint32(le.AppendUint32([]byte(pcmMagic), uint32(d.ReaderSR)), flags)); err != nil {
		return err
	}
	if err := writeStream(w, d.Legacy); err != nil {
		return err
	}
	if flags&mlIsLegacy != 0 {
		return nil
	}
	return writeStream(w, d.ML)
}

func sameSlice(a, b []float32) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func sameStream(a, b PCM) bool {
	return a.Channels == b.Channels && a.SR == b.SR && sameSlice(a.L, b.L) && sameSlice(a.R, b.R) && (a.R == nil) == (b.R == nil)
}

func writeStream(w io.Writer, p PCM) error {
	right := uint32(rightOwn)
	switch {
	case p.R == nil:
		right = rightNone
	case sameSlice(p.L, p.R):
		right = rightSame
	case len(p.R) != len(p.L):
		return errors.Newf("left channel has %d samples, right %d", len(p.L), len(p.R))
	}
	if err := binary.Write(w, le, [4]uint32{uint32(p.Channels), uint32(p.SR), uint32(len(p.L)), right}); err != nil {
		return err
	}
	if err := binary.Write(w, le, p.L); err != nil {
		return err
	}
	if right == rightOwn {
		return binary.Write(w, le, p.R)
	}
	return nil
}

func ReadPCM(path string) (*Decoded, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.Wrap(err, "pipeline: read PCM")
	}
	defer f.Close()
	d, err := readPCM(bufio.NewReaderSize(f, 1<<20))
	if err != nil {
		return nil, errors.Wrapf(err, "pipeline: read PCM %s", path)
	}
	return d, nil
}

func readPCM(r io.Reader) (*Decoded, error) {
	var head [len(pcmMagic) + 8]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return nil, err
	}
	if string(head[:len(pcmMagic)]) != pcmMagic {
		return nil, errors.New("not a DEADBEA7 PCM file")
	}
	d := &Decoded{ReaderSR: int(le.Uint32(head[len(pcmMagic):]))}
	flags := le.Uint32(head[len(pcmMagic)+4:])
	var err error
	if d.Legacy, err = readStream(r); err != nil {
		return nil, err
	}
	if flags&mlIsLegacy != 0 {
		d.ML = d.Legacy
		return d, nil
	}
	if d.ML, err = readStream(r); err != nil {
		return nil, err
	}
	return d, nil
}

func readStream(r io.Reader) (PCM, error) {
	var h [4]uint32
	if err := binary.Read(r, le, &h); err != nil {
		return PCM{}, err
	}
	if h[0] < 1 || h[0] > 2 || h[3] > rightOwn || h[2] > 1<<30 {
		return PCM{}, errors.Newf("bad stream header %v", h)
	}
	p := PCM{Channels: int(h[0]), L: make([]float32, h[2]), SR: int(h[1])}
	if err := binary.Read(r, le, p.L); err != nil {
		return PCM{}, err
	}
	switch h[3] {
	case rightSame:
		p.R = p.L
	case rightOwn:
		p.R = make([]float32, h[2])
		if err := binary.Read(r, le, p.R); err != nil {
			return PCM{}, err
		}
	}
	return p, nil
}
