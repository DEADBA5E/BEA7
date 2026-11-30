// ! SPDX-License-Identifier: LGPL-2.1-only
// ! Port of the feed reader of mpg123 1.15.3 (readers.c: bufferchain, feed_*, generic_*),
// ! copyright the mpg123 project (Michael Hipp, Thomas Orgis); see LICENSE.

package mpg123

// ! The buffer chain is emulated block by block (sizes, the 5-buffer pool and its LIFO order)
// ! because block boundaries are observable: bc_seekback can only go back within the first
// ! remaining block, and read_frame relies on that after a NEED_MORE during the read-ahead.

const (
	bufBlock    = 4096
	poolSize    = 5
	readerError = -1
	readerMore  = -10
)

type buffy struct {
	data []byte
}

type bufferchain struct {
	blocks   []*buffy
	fileoff  int64
	firstpos int
	pool     []*buffy
	pos      int
	size     int
}

func (bc *bufferchain) init() {
	bc.blocks = bc.blocks[:0]
	bc.size, bc.pos, bc.firstpos, bc.fileoff = 0, 0, 0, 0
}

func (bc *bufferchain) fillPool() {
	for len(bc.pool) > poolSize {
		bc.pool = bc.pool[:len(bc.pool)-1]
	}
	for len(bc.pool) < poolSize {
		bc.pool = append(bc.pool, &buffy{data: make([]byte, 0, bufBlock)})
	}
}

func (bc *bufferchain) free(b *buffy) {
	if len(bc.pool) < poolSize {
		b.data = b.data[:0]
		bc.pool = append(bc.pool, b)
	}
}

func (bc *bufferchain) alloc(size int) *buffy {
	if n := len(bc.pool); n > 0 {
		b := bc.pool[n-1]
		bc.pool = bc.pool[:n-1]
		return b
	}
	return &buffy{data: make([]byte, 0, max(size, bufBlock))}
}

func (bc *bufferchain) reset() {
	for _, b := range bc.blocks {
		bc.free(b)
	}
	bc.blocks = bc.blocks[:0]
	bc.fillPool()
	bc.init()
}

func (bc *bufferchain) add(data []byte) {
	for len(data) > 0 {
		if n := len(bc.blocks); n > 0 {
			last := bc.blocks[n-1]
			if part := min(cap(last.data)-len(last.data), len(data)); part > 0 {
				last.data = append(last.data, data[:part]...)
				bc.size += part
				data = data[part:]
			}
		}
		if len(data) > 0 {
			bc.blocks = append(bc.blocks, bc.alloc(len(data)))
		}
	}
}

func (bc *bufferchain) needMore() int {
	bc.pos = bc.firstpos
	return readerMore
}

func (bc *bufferchain) give(out []byte) int {
	size := len(out)
	if bc.size-bc.pos < size {
		return bc.needMore()
	}
	off, i, got := 0, 0, 0
	for i < len(bc.blocks) && off+len(bc.blocks[i].data) <= bc.pos {
		off += len(bc.blocks[i].data)
		i++
	}
	for got < size && i < len(bc.blocks) {
		b := bc.blocks[i].data
		loff := bc.pos - off
		chunk := min(size-got, len(b)-loff)
		copy(out[got:], b[loff:loff+chunk])
		got += chunk
		bc.pos += chunk
		off += len(b)
		i++
	}
	return got
}

func (bc *bufferchain) skip(count int) int {
	if count >= 0 {
		if bc.size-bc.pos < count {
			return bc.needMore()
		}
		bc.pos += count
		return bc.pos
	}
	return readerError
}

func (bc *bufferchain) seekback(count int) int {
	if count >= 0 && count <= bc.pos {
		bc.pos -= count
		return bc.pos
	}
	return readerError
}

func (bc *bufferchain) forget() {
	i := 0
	for i < len(bc.blocks) && bc.pos >= len(bc.blocks[i].data) {
		b := bc.blocks[i]
		bc.fileoff += int64(len(b.data))
		bc.pos -= len(b.data)
		bc.size -= len(b.data)
		bc.free(b)
		i++
	}
	n := copy(bc.blocks, bc.blocks[i:])
	for k := n; k < len(bc.blocks); k++ {
		bc.blocks[k] = nil
	}
	bc.blocks = bc.blocks[:n]
	bc.firstpos = bc.pos
}

func (h *Handle) fullread(out []byte) int {
	got := h.bc.give(out)
	if got >= 0 && got != len(out) {
		return readerError
	}
	return got
}

func (h *Handle) headRead(newhead *uint32) int {
	var b [4]byte
	ret := h.fullread(b[:])
	if ret == readerMore {
		return ret
	}
	if ret != 4 {
		return 0
	}
	*newhead = uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
	return 1
}

func (h *Handle) headShift(head *uint32) int {
	var b [1]byte
	ret := h.fullread(b[:])
	if ret == readerMore {
		return ret
	}
	if ret != 1 {
		return 0
	}
	*head = *head<<8 | uint32(b[0])
	return 1
}

func (h *Handle) skipBytes(n int) int64 {
	res := h.bc.skip(n)
	if res < 0 {
		return int64(res)
	}
	return h.bc.fileoff + int64(res)
}

func (h *Handle) backBytes(n int) int {
	if n >= 0 {
		if h.bc.seekback(n) >= 0 {
			return 0
		}
		return readerError
	}
	if h.skipBytes(-n) >= 0 {
		return 0
	}
	return readerError
}

func (h *Handle) readFrameBody(buf []byte) int {
	if l := h.fullread(buf); l != len(buf) {
		return readerMore
	}
	return len(buf)
}

func (h *Handle) tell() int64 {
	h.filepos = h.bc.fileoff + int64(h.bc.pos)
	return h.filepos
}

func (h *Handle) forget() {
	h.bc.forget()
	h.filepos = h.bc.fileoff + int64(h.bc.pos)
}
