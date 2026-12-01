// ! SPDX-License-Identifier: LGPL-2.1-only
// ! Port of mpg123 1.15.3 parse.c (read_frame, header decoding, junk skipping, resync, the
// ! Xing/Info check) and id3.c's parse_new_id3 return behaviour, copyright the mpg123 project
// ! (Michael Hipp, Thomas Orgis); see LICENSE.

package mpg123

const (
	hdrBitrate    = 0x0000f000
	hdrChanex     = 0x00000030
	hdrChannel    = 0x000000c0
	hdrCmpmask    = hdrSync | hdrVersion | hdrLayer | hdrSamplerate
	hdrLayer      = 0x00060000
	hdrSamemask   = hdrSync | hdrVersion | hdrLayer | hdrBitrate | hdrSamplerate | hdrChannel | hdrChanex
	hdrSamplerate = 0x00000c00

	hdrSampmask = hdrVersion | hdrSamplerate
	hdrSync     = 0xffe00000
	hdrVersion  = 0x00180000
	parseAgain  = 3
	parseBad    = 0
	parseEnd    = 10
	parseErr    = Err
	parseGood   = 1
	parseMore   = NeedMore
	parseResync = 2

	trackMaxFrames = (1<<64 - 1) / 4 / 1152
)

var tabsel123 = [2][3][16]int{
	{
		{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448},
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384},
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320},
	},
	{
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
	},
}

var freqs = [9]int{44100, 48000, 32000, 22050, 24000, 16000, 11025, 12000, 8000}

func hdrVersionVal(h uint32) uint32 { return (h & hdrVersion) >> 19 }
func hdrLayerVal(h uint32) uint32   { return (h & hdrLayer) >> 17 }
func hdrBitrateVal(h uint32) uint32 { return (h & hdrBitrate) >> 12 }
func hdrSrVal(h uint32) uint32      { return (h & hdrSamplerate) >> 10 }
func headerMono(h uint32) bool      { return (h&hdrChannel)>>6 == mdMono }

func headCheck(head uint32) bool {
	return head&hdrSync == hdrSync && hdrLayerVal(head) != 0 && hdrBitrateVal(head) != 0xf && hdrSrVal(head) != 3
}

func (h *Handle) readFrame() int {
	freeformatCount := 0
	var newhead uint32
	var ret int
	oldsize := h.framesize
	var headcount int64

	h.fsizeold = h.framesize

readAgain:
	h.forget()
	if ret = h.headRead(&newhead); ret <= 0 {
		goto readFrameBad
	}

initResync:
	h.headerChange = 2
	if h.oldhead != 0 {
		if h.oldhead == newhead {
			h.headerChange = 0
		} else if h.oldhead&hdrSampmask == newhead&hdrSampmask {
			if headerMono(h.oldhead) == headerMono(newhead) {
				h.headerChange = 1
			}
		}
	}

	if h.firsthead == 0 && !headCheck(newhead) {
		ret = h.skipJunk(&newhead, &headcount)
		switch {
		case ret < 0 || ret == parseEnd:
			goto readFrameBad
		case ret == parseAgain:
			goto readAgain
		case ret == parseResync:
			goto initResync
		}
	}

	ret = 0
	if headCheck(newhead) {
		ret = h.decodeHeader(newhead, &freeformatCount)
	}
	switch {
	case ret < 0 || ret == parseEnd:
		goto readFrameBad
	case ret == parseAgain:
		goto readAgain
	case ret == parseResync:
		goto initResync
	}
	if ret == parseBad {
		ret = h.wetwork(&newhead)
		switch {
		case ret < 0 || ret == parseEnd:
			goto readFrameBad
		case ret == parseAgain:
			goto readAgain
		case ret == parseResync:
			goto initResync
		}
		if ret != parseGood {
			goto readFrameBad
		}
	}

	if h.firsthead == 0 {
		ret = h.doReadahead(newhead)
		if ret < 0 {
			h.backBytes(4)
		}
		switch {
		case ret < 0 || ret == parseEnd:
			goto readFrameBad
		case ret == parseAgain:
			goto readAgain
		case ret == parseResync:
			goto initResync
		}
	}

	{
		newbuf := h.bsnum*bsSpace + 512
		if ret = h.readFrameBody(h.bsspace[newbuf : newbuf+h.framesize]); ret < 0 {
			goto readFrameBad
		}
		h.bsbufold = h.bsbuf
		h.bsbuf = newbuf
	}
	h.bsnum = (h.bsnum + 1) & 1

	if h.firsthead == 0 {
		h.firsthead = newhead
		if h.num < 0 {
			if h.lay == 3 && h.checkLameTag() {
				h.forget()
				h.oldhead = 0
				goto readAgain
			}
		}
	}

	h.bitindex = 0
	h.wordpointer = h.bsbuf
	h.num++
	if h.stateFlags&frameFrankenstein == 0 && h.trackFrames > 0 && h.num >= h.trackFrames {
		h.stateFlags |= frameFrankenstein
	}
	if h.silentResync > 0 {
		h.silentResync--
	}
	h.forget()
	h.toDecode, h.toIgnore = true, true
	if h.errorProtection != 0 {
		h.getbits(16)
	}
	h.oldhead = newhead
	return 1

readFrameBad:
	h.forget()
	h.silentResync = 0
	if h.err == OK {
		h.err = errReader
	}
	h.framesize = oldsize
	return ret
}

func (h *Handle) decodeHeader(newhead uint32, freeformatCount *int) int {
	if hdrVersionVal(newhead)&2 != 0 {
		h.lsf = 1
		if hdrVersionVal(newhead)&1 != 0 {
			h.lsf = 0
		}
		h.mpeg25 = 0
	} else {
		h.lsf, h.mpeg25 = 1, 1
	}
	if h.oldhead == 0 || hdrVersionVal(h.oldhead) != hdrVersionVal(newhead) {
		h.lay = 4 - int(hdrLayerVal(newhead))
		if h.mpeg25 != 0 {
			h.sfreq = 6 + int(hdrSrVal(newhead))
		} else {
			h.sfreq = int(hdrSrVal(newhead)) + h.lsf*3
		}
	}
	h.errorProtection = int((newhead>>16)&1) ^ 1
	h.bitrateIndex = int(hdrBitrateVal(newhead))
	h.padding = int((newhead >> 9) & 1)
	h.mode = int((newhead & hdrChannel) >> 6)
	h.modeExt = int((newhead & hdrChanex) >> 4)
	h.freeformat = 0
	if newhead&hdrBitrate == 0 {
		h.freeformat = 1
	}
	h.stereo = 2
	if h.mode == mdMono {
		h.stereo = 1
	}
	if h.freeformat != 0 {
		if h.freeformatFramesize < 0 {
			*freeformatCount++
			if *freeformatCount > 5 {
				return parseBad
			}
			ret := h.guessFreeformatFramesize()
			if ret == parseGood {
				h.freeformatFramesize = h.framesize - h.padding
			} else {
				return ret
			}
		} else {
			h.framesize = h.freeformatFramesize + h.padding
		}
	}
	switch h.lay {
	case 1:
		if h.freeformat == 0 {
			fs := tabsel123[h.lsf][0][h.bitrateIndex] * 12000
			fs /= freqs[h.sfreq]
			h.framesize = ((fs + h.padding) << 2) - 4
		}
	case 2:
		if h.freeformat == 0 {
			fs := tabsel123[h.lsf][1][h.bitrateIndex] * 144000
			fs /= freqs[h.sfreq]
			h.framesize = fs + h.padding - 4
		}
	case 3:
		if h.lsf != 0 {
			h.ssize = 17
			if h.stereo == 1 {
				h.ssize = 9
			}
		} else {
			h.ssize = 32
			if h.stereo == 1 {
				h.ssize = 17
			}
		}
		if h.errorProtection != 0 {
			h.ssize += 2
		}
		if h.freeformat == 0 {
			fs := tabsel123[h.lsf][2][h.bitrateIndex] * 144000
			fs /= freqs[h.sfreq] << h.lsf
			h.framesize = fs + h.padding - 4
		}
	default:
		return parseBad
	}
	if h.framesize > maxFrameSize {
		return parseBad
	}
	return parseGood
}

func (h *Handle) guessFreeformatFramesize() int {
	var head uint32
	if ret := h.headRead(&head); ret <= 0 {
		return ret
	}
	i := 4
	for ; i < maxFrameSize+4; i++ {
		if ret := h.headShift(&head); ret <= 0 {
			return ret
		}
		if head&hdrSamemask == h.oldhead&hdrSamemask {
			h.backBytes(i + 1)
			h.framesize = i - 3
			return parseGood
		}
	}
	h.backBytes(i)
	return parseBad
}

func (h *Handle) setPointer(backstep int) {
	h.wordpointer = h.bsbuf + h.ssize - backstep
	if backstep != 0 {
		src := h.bsbufold + h.fsizeold - backstep
		copy(h.bsspace[h.wordpointer:h.wordpointer+backstep], h.bsspace[src:src+backstep])
	}
	h.bitindex = 0
}

func (h *Handle) doReadahead(newhead uint32) int {
	if h.firsthead != 0 {
		return parseGood
	}
	start := h.tell()
	if oret := h.skipBytes(h.framesize); oret < 0 {
		if oret == NeedMore {
			return parseMore
		}
		return parseErr
	}
	var nexthead uint32
	hd := h.headRead(&nexthead)
	if h.backBytes(int(h.tell()-start)) < 0 {
		return parseErr
	}
	if hd == NeedMore {
		return parseMore
	}
	if hd == 0 {
		return parseEnd
	}
	if !headCheck(nexthead) || nexthead&hdrCmpmask != newhead&hdrCmpmask {
		h.oldhead = 0
		if h.backBytes(3) < 0 {
			return parseErr
		}
		return parseAgain
	}
	return parseGood
}

func (h *Handle) handleID3v2(newhead uint32) int {
	h.oldhead = 0
	if ret := h.parseNewID3(newhead); ret < 0 {
		return ret
	}
	return parseAgain
}

func (h *Handle) parseNewID3(first4 uint32) int {
	major := int(first4 & 0xff)
	if major == 0xff {
		return 0
	}
	var buf [6]byte
	if r := h.readFrameBody(buf[:]); r < 0 {
		return r
	}
	if buf[0] == 0xff {
		return 0
	}
	flags := buf[1]
	if (buf[2]|buf[3]|buf[4]|buf[5])&0x80 != 0 {
		return 0
	}
	length := int(buf[2])<<21 | int(buf[3])<<14 | int(buf[4])<<7 | int(buf[5])
	ret := 1
	if flags&15 != 0 || major > 4 || major < 2 {
		if r := h.skipBytes(length); r < 0 {
			ret = int(r)
		}
	} else {
		tag := make([]byte, length+1)
		r := h.readFrameBody(tag[:length])
		if r > 0 {
			if flags&64 != 0 {
				if major != 3 && (tag[0]|tag[1]|tag[2]|tag[3])&0x80 != 0 {
					ret = 0
				}
			}
		} else {
			ret = r
		}
	}
	if ret > 0 && flags&16 != 0 {
		if r := h.skipBytes(length); r < 0 {
			ret = int(r)
		}
	}
	return ret
}

func (h *Handle) skipJunk(newheadp *uint32, headcount *int64) int {
	freeformatCount := 0
	limit := int64(65536)
	newhead := *newheadp
	if newhead&0xffffff00 == 0x49443300 {
		return h.handleID3v2(newhead)
	}
	if newhead == 'R'<<24|'I'<<16|'F'<<8|'F' {
		if ret := h.headRead(&newhead); ret <= 0 {
			return ret
		}
		for newhead != 'd'<<24|'a'<<16|'t'<<8|'a' {
			if ret := h.headShift(&newhead); ret <= 0 {
				return ret
			}
		}
		if ret := h.headRead(&newhead); ret <= 0 {
			return ret
		}
		h.oldhead = 0
		*newheadp = newhead
		return parseAgain
	}
	*newheadp = 0
	ret := 0

	for {
		*headcount++
		if *headcount >= limit {
			break
		}
		if ret = h.headShift(&newhead); ret <= 0 {
			return ret
		}
		if headCheck(newhead) {
			if ret = h.decodeHeader(newhead, &freeformatCount); ret != 0 {
				break
			}
		}
	}
	if ret < 0 {
		return ret
	}
	if *headcount >= limit {
		return parseEnd
	}
	*newheadp = newhead
	return parseGood
}

func (h *Handle) wetwork(newheadp *uint32) int {
	newhead := *newheadp
	*newheadp = 0
	if newhead&0xffffff00 == 'T'<<24|'A'<<16|'G'<<8 {
		var id3buf [124]byte
		if ret := h.fullread(id3buf[:]); ret < 0 {
			return ret
		}
		return parseAgain
	}
	if newhead&0xffffff00 == 0x49443300 {
		return h.handleID3v2(newhead)
	}

	try := 0
	const limit = 1024
	h.bitreservoir = 0
	for {
		try++
		if try >= limit {
			break
		}
		if ret := h.headShift(&newhead); ret <= 0 {
			*newheadp = newhead
			if ret != 0 {
				return ret
			}
			return parseEnd
		}
		if headCheck(newhead) {
			break
		}
	}
	*newheadp = newhead
	if try >= limit {
		h.err = errResyncFail
		return parseErr
	}
	h.firsthead = 0
	return parseResync
}

func makeLong(a []byte, o int) uint64 {
	return uint64(a[o])<<24 | uint64(a[o+1])<<16 | uint64(a[o+2])<<8 | uint64(a[o+3])
}

func (h *Handle) checkLameTag() bool {
	off := 17
	if h.stereo == 2 {
		if h.lsf == 0 {
			off = 32
		}
	} else if h.lsf != 0 {
		off = 9
	}
	if h.framesize < 120+off {
		return false
	}
	b := h.bsspace[h.bsbuf:]
	for i := 2; i < off; i++ {
		if b[i] != 0 {
			return false
		}
	}
	lameType := 0
	switch string(b[off : off+4]) {
	case "Info":
		lameType = 1
	case "Xing":
		lameType = 2
		h.vbr = vbrVBR
	}
	if lameType == 0 {
		return false
	}
	off += 4
	flags := makeLong(b, off)
	off += 4
	if flags&1 != 0 {
		h.trackFrames = int64(makeLong(b, off))
		if uint64(h.trackFrames) > trackMaxFrames {
			h.trackFrames = 0
		}
		off += 4
	}
	if flags&2 != 0 {
		if h.filelen < 1 {
			h.filelen = int64(makeLong(b, off))
		}
		off += 4
	}
	if flags&4 != 0 {
		off += 100
	}
	if flags&8 != 0 {
		off += 4
	}
	if b[off] != 0 {
		off += 9
		switch b[off] & 15 {
		case 1, 8:
			h.vbr = vbrCBR
		case 2, 9:
			h.vbr = vbrABR
		default:
			h.vbr = vbrVBR
		}
	}
	h.bsbuf = h.bsnum*bsSpace + 512
	h.bsnum = (h.bsnum + 1) & 1
	return true
}
