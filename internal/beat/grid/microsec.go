package grid

import (
	"encoding/binary"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

type DetailedBeatInfo struct {
	BPM   uint16
	Extra uint16
	Frac  uint16
	Ms    uint32
	Num   uint16
}

func (e DetailedBeatInfo) Us() int64 { return int64(e.Ms)*1000 + int64(e.Frac) }

var BPMRangeList = [11][2]int64{{70, 180}, {70, 180}, {48, 95}, {58, 115}, {68, 135}, {78, 155},
	{88, 175}, {98, 195}, {108, 215}, {118, 235}, {128, 255}}

var (
	convFirstBar = [4]int{1, 4, 3, 2}
	doubleFirst  = [3]int64{1, 3, 1}
	halfFirst    = [4]int64{1, 4, 4, 1}
)

func mk(num, bpm, us, extra int64) DetailedBeatInfo {
	ms := us / 1000
	return DetailedBeatInfo{BPM: uint16(bpm), Extra: uint16(extra), Frac: uint16(us - ms*1000), Ms: uint32(ms), Num: uint16(num)}
}

// ! renumberBeat @0x10234ba10.
func renumberBeat(arr []DetailedBeatInfo, firstNum int64, endUs int64) []DetailedBeatInfo {
	v := firstNum - 1
	for i := range arr {
		v = v%4 + 1
		arr[i].Num = uint16(v)
	}
	n := len(arr)
	if n == 0 {
		arr = append(arr, DetailedBeatInfo{Num: 3})
	} else {
		t0 := arr[0].Us()
		var d int64
		if n == 1 {
			// ! The new beat lands at 2*t0 (sic).
			d = 0 - t0
		} else {
			d = arr[1].Us() - t0
		}
		if newT := t0 - d; newT >= 0 {
			e := mk((int64(arr[0].Num)+2)&3+1, int64(arr[0].BPM), newT, 0)
			arr = append([]DetailedBeatInfo{e}, arr...)
		}
	}
	tl := arr[len(arr)-1].Us()
	if tl > endUs {
		return arr
	}
	var t2 int64
	if len(arr) >= 2 {
		t2 = arr[len(arr)-2].Us()
	}
	room := endUs - tl
	d := tl - t2
	last := arr[len(arr)-1]
	if room < 1 || room < d {
		return arr
	}
	// ! Frac gets no carry into Ms (sic).
	return append(arr, DetailedBeatInfo{BPM: last.BPM, Frac: uint16(int64(last.Frac) + d%1000), Ms: uint32(int64(last.Ms) + d/1000), Num: uint16(last.Num&3 + 1)})
}

func endUs(length int64, sampleRate int) int64 {
	return fp.Fcvtzs64(float64(float64(length)*1000000.0) / float64(sampleRate))
}

// ! bpmToDouble @0x10234b274.
func bpmToDouble(in []DetailedBeatInfo, n int, sampleRate int, length int64, out []DetailedBeatInfo) []DetailedBeatInfo {
	first := int64(in[0].Num)
	mapped := first
	if 0 <= first-1 && first-1 < 3 {
		mapped = doubleFirst[first-1]
	} else if first == 4 {
		mapped = 3
	}
	end := endUs(length, sampleRate)
	for i := 0; i < n; i++ {
		e := in[i]
		e2 := e
		e2.BPM = e.BPM << 1
		out = append(out, e2)
		t := e.Us()
		var d int64
		switch {
		case i == 0 && n > 1:
			d = in[1].Us() - t
		case i == 0:
			d = end - t
		case i+1 < n:
			d = in[i+1].Us() - t
		default:
			d = t - in[i-1].Us()
		}
		out = append(out, mk(int64(e.Num), int64(e.BPM)<<1, t+d/2, int64(e.Extra)))
	}
	for len(out) > 0 && out[len(out)-1].Us() > end {
		out = out[:len(out)-1]
	}
	return renumberBeat(out, mapped, end)
}

// ! bpmToHalf @0x10234b890.
func bpmToHalf(in []DetailedBeatInfo, n int, sampleRate int, length int64, out []DetailedBeatInfo) []DetailedBeatInfo {
	first := int64(in[0].Num)
	mapped := first
	if 0 <= first-1 && first-1 < 4 {
		mapped = halfFirst[first-1]
	}
	for i := 0; i < n; i += 2 {
		e := in[i]
		e.BPM >>= 1
		out = append(out, e)
	}
	return renumberBeat(out, mapped, endUs(length, sampleRate))
}

func clearExtra(a []DetailedBeatInfo) []DetailedBeatInfo {
	out := make([]DetailedBeatInfo, len(a))
	for i, e := range a {
		e.Extra = 0
		out[i] = e
	}
	return out
}

// ! AnalyzeJobBeatDetector::convertToMicrosec @0x10234ad34.
func ConvertToMicrosec(beats []BABeatInfo, sampleRate int, length int64, bpm int32, bpmHendou bool, rangeIndex int) ([]DetailedBeatInfo, int32) {
	n := len(beats)
	if n == 0 {
		return nil, bpm
	}
	conv := func() []DetailedBeatInfo {
		out := make([]DetailedBeatInfo, n)
		for i, b := range beats {
			var us int64
			if sampleRate != 0 {
				us = int64(b.Pos) * 1000000 / int64(sampleRate)
			}
			out[i] = mk(int64(b.Num), int64(b.BPM), us, 0)
		}
		return out
	}
	var out []DetailedBeatInfo
	if !bpmHendou {
		cur := bpm
		if bpm <= 0 {
			cur = beats[0].BPM
		}
		if rangeIndex < 1 || rangeIndex > 10 {
			rangeIndex = 1
		}
		lo, hi := BPMRangeList[rangeIndex][0]*100, BPMRangeList[rangeIndex][1]*100
		if int64(cur) < lo || int64(cur) > hi {
			tmp := conv()
			if int64(cur) < lo {
				for {
					out = bpmToDouble(tmp, n, sampleRate, length, out)
					cur *= 2
					if int64(cur) >= lo {
						break
					}
					// ! The next pass still uses the original n (sic).
					tmp = clearExtra(out)
					out = nil
				}
			}
			// ! After doubling, tmp is the last pass's input and out is not cleared (sic).
			if int64(cur) > hi {
				for {
					out = bpmToHalf(tmp, n, sampleRate, length, out)
					cur /= 2
					if int64(cur) <= hi {
						break
					}
					tmp = clearExtra(out)
					out = nil
				}
			}
			bpm = cur
		}
	}
	if len(out) == 0 {
		out = conv()
	}
	return out, bpm
}

// ! AnalyzeJobBeatDetector::getFirstBeatPos @0x10234ac14.
func FirstBeatPos(arr []DetailedBeatInfo, bpm int32, prevMs, prevBar int64) (int64, int64) {
	if len(arr) < 8 {
		return prevMs, prevBar
	}
	e := arr[0]
	t := int64(e.Ms)
	k := int(e.Num) - 1
	bar := 1
	if 0 <= k && k < 4 {
		bar = convFirstBar[k]
	}
	if int32(e.BPM) == bpm {
		return t, int64(bar)
	}
	ibi := 6000000.0 / float64(bpm)
	if ibi < float64(t) && ibi+ibi > float64(t) {
		t -= fp.Fcvtzs64(ibi)
		if bar-1 == 0 {
			bar = 4
		} else {
			bar--
		}
	}
	return t, int64(bar)
}

type PQTZ struct {
	Ms         uint32
	Num, Tempo uint16
}

func ToPQTZ(arr []DetailedBeatInfo) []PQTZ {
	out := make([]PQTZ, len(arr))
	for i, e := range arr {
		out[i] = PQTZ{Ms: e.Ms, Num: e.Num, Tempo: e.BPM}
	}
	return out
}

var be = binary.BigEndian

func putPQTZ(b []byte, e PQTZ) {
	be.PutUint16(b, e.Num)
	be.PutUint16(b[2:], e.Tempo)
	be.PutUint32(b[4:], e.Ms)
}

// ! CBeatAnalyzeThread::notifyBeat @0x100157774.
func PQTZTag(arr []DetailedBeatInfo) []byte {
	ents := ToPQTZ(arr)
	b := make([]byte, 24+8*len(ents))
	copy(b, "PQTZ")
	be.PutUint32(b[4:], 0x18)
	be.PutUint32(b[8:], uint32(len(b)))
	be.PutUint32(b[16:], 0x00080000)
	be.PutUint32(b[20:], uint32(len(ents)))
	for i, e := range ents {
		putPQTZ(b[24+8*i:], e)
	}
	return b
}

func PQT2Tag(arr []DetailedBeatInfo, analysisType uint8, adjustOffset int16, beatNumOffset uint32) []byte {
	ents := ToPQTZ(arr)
	var first, last PQTZ
	if len(ents) > 0 {
		first, last = ents[0], ents[len(ents)-1]
	}
	var cs uint32
	for _, e := range ents {
		cs += uint32(e.Num) + uint32(e.Tempo) + e.Ms
	}
	b := make([]byte, 0x38+2*len(arr))
	copy(b, "PQT2")
	be.PutUint32(b[4:], 0x38)
	be.PutUint32(b[8:], uint32(len(b)))
	b[0x10] = analysisType
	be.PutUint16(b[0x12:], 2)
	be.PutUint16(b[0x14:], uint16(adjustOffset))
	putPQTZ(b[0x18:], first)
	putPQTZ(b[0x20:], last)
	be.PutUint32(b[0x28:], uint32(len(arr)))
	be.PutUint32(b[0x2c:], cs)
	be.PutUint32(b[0x30:], beatNumOffset)
	for i, e := range arr {
		be.PutUint16(b[0x38+2*i:], e.Frac)
	}
	return b
}
