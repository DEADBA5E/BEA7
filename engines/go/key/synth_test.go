package key

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"

	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/pcm"
)

type synthSpec struct {
	bpm100 int
	chord  [3]int
	seed   uint32
	sr     int
	stereo bool
	tenths int
}

func triangle(phase uint32) int32 {
	v := int32(phase >> 16)
	if v < 0 {
		v = ^v
	}
	return v*2 - 32767
}

func synthPCM(s synthSpec) (data []int16, beats []Beat) {
	n := s.tenths * s.sr / 10
	ch := 1
	if s.stereo {
		ch = 2
	}
	data = make([]int16, n*ch)
	var inc, ph [4]uint32
	for k, f := range s.chord {
		inc[k] = uint32(uint64(f) << 32 / uint64(100*s.sr))
	}
	inc[3] = uint32(uint64(55) << 32 / uint64(s.sr))
	beatLen := s.sr * 6000 / s.bpm100
	x := s.seed
	for i := range n {
		var v int32
		for k := range 3 {
			ph[k] += inc[k]
			v += triangle(ph[k]) / int32(4+2*k)
		}
		ph[3] += inc[3]
		pos := int32(i % beatLen)
		env := max(0, int32(beatLen/4)-pos)
		v += int32(int64(triangle(ph[3])) * int64(env) / int64(beatLen) / 2)
		x = x*1664525 + 1013904223
		v += int32(x>>22) - 512
		for c := range ch {
			data[i*ch+c] = int16(min(32767, max(-32768, v*int32(4+c)/5)))
		}
	}
	for i := 0; i*beatLen < n; i++ {
		beats = append(beats, Beat{BeatInBar: i%4 + 1, Ms: i * beatLen * 1000 / s.sr, Tempo100: s.bpm100})
	}
	return data, beats
}

func synthPCMOf(s synthSpec) (*pcm.PCM, []Beat) {
	data, beats := synthPCM(s)
	ch := 1
	if s.stereo {
		ch = 2
	}
	return &pcm.PCM{Channels: ch, Data: data, Length: len(data) / ch, SR: s.sr}, beats
}

func synthKeyPCM(s synthSpec) []float32 {
	p, _ := synthPCMOf(s)
	kp, _ := Feed(p.Data, s.stereo, p.Length, s.sr)
	return kp
}

func synthDirectKeyPCM(s synthSpec) []float32 {
	s.sr, s.stereo = s.sr/8, false
	data, _ := synthPCM(s)
	kp := make([]float32, len(data))
	for i, v := range data {
		kp[i] = float32(v)
	}
	return kp
}

func digestF32(v []float32) string {
	h := sha256.New()
	var b [4]byte
	for _, x := range v {
		binary.LittleEndian.PutUint32(b[:], math.Float32bits(x))
		h.Write(b[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}
