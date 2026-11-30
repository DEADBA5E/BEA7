package cue

import (
	"sort"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

type Pair struct {
	Key   int
	Score float32
}

func sortedKeys(m map[int]float32) []int {
	k := make([]int, 0, len(m))
	for x := range m {
		k = append(k, x)
	}
	sort.Ints(k)
	return k
}

// ! ScoreCalculator::minMaxNormalization @0x10192ad5c: mn/mx = fminnm/fmaxnm over (0, values)
// ! (Ghidra shows mx as the last value; the asm has fmaxnm), v = (v - mn) * (1/d) if d > 0.
func minMaxNormalization(m map[int]float32) map[int]float32 {
	out := make(map[int]float32, len(m))
	var mn, mx float32
	for _, k := range sortedKeys(m) {
		v := m[k]
		mn = fp.Fminnm32(v, mn)
		mx = fp.Fmaxnm32(v, mx)
		out[k] = v
	}
	d := mx - mn
	if d > 0 && len(out) > 0 {
		inv := 1 / d
		for k, v := range out {
			out[k] = float32((v - mn) * inv)
		}
	}
	return out
}

// ! ScoreCalculator::adjustScoreNearBeat @0x10192aec4
func adjustScoreNearBeat(m map[int]float32) map[int]float32 {
	work := make(map[int]float32, len(m))
	for k, v := range m {
		work[k] = v
	}
	res := map[int]float32{}
	for it := 0; it < len(m); it++ {
		if len(work) == 0 {
			break
		}
		if len(work) == 1 {
			for k, v := range work {
				res[k] = v
			}
			break
		}
		keys := sortedKeys(work)
		best := keys[0]
		for _, k := range keys[1:] {
			if !(work[k] <= work[best]) {
				best = k
			}
		}
		if _, ok := res[best]; !ok {
			res[best] = work[best]
		}
		for _, k := range keys {
			d := best - k
			if d < 0 {
				d = -d
			}
			if d < 5 {
				work[k] = 0
			} else if d < 9 {
				work[k] = float32(work[k] * 0.5)
			}
		}
		delete(work, best)
	}
	return res
}

const topN = 16

// ! ScoreCalculator::getTotalScores @0x10192a0a0 with the personal trend map given directly (empty
// ! for an all-zero cue_personal_trend.json).
func totalScores(pairs []Pair, personal map[int]float32) []Pair {
	P := adjustScoreNearBeat(minMaxNormalization(personal))
	M := map[int]float32{}
	for _, p := range pairs {
		if _, ok := M[p.Key]; !ok {
			M[p.Key] = p.Score
		}
	}
	M = minMaxNormalization(M)
	T := map[int]float32{}
	for k, v := range M {
		T[k] = v
	}
	for k, pv := range P {
		if mv, ok := M[k]; ok {
			T[k] = mv + pv
		} else {
			T[k] = pv
		}
	}
	lst := make([]Pair, 0, len(T))
	for _, k := range sortedKeys(T) {
		lst = append(lst, Pair{Key: k, Score: T[k]})
	}
	libcxxSort(lst, byScoreDesc)
	if len(lst) > topN {
		lst = lst[:topN]
	}
	return lst
}

// ! CBeatAnalyzeThread::analyze @0x10015dc5c: (beat-1, score) from the last phrase to the first,
// ! then std::sort by descending score.
func candidatePairs(phraseBeats []int, scores []float32) []Pair {
	sc := append([]float32(nil), scores...)
	var out []Pair
	for i := len(phraseBeats) - 1; i >= 0; i-- {
		if len(sc) > 0 {
			out = append(out, Pair{Key: phraseBeats[i] - 1, Score: sc[len(sc)-1]})
			sc = sc[:len(sc)-1]
		}
	}
	libcxxSort(out, byScoreDesc)
	return out
}

var kinds = [...]int{1, 2, 3, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17}

const limit = 4

type created struct{ kind, ms int }

// ! CueManager::IntelligentCueCreation @0x100055ba0 with the default settings: the first grid beat
// ! with beat number 1, minus a candidate at the same ms, then the first limit-1 candidates sorted
// ! by time; hot-cue Kinds from slot kbase on (findEmpty @0x100056b58).
func intelligentCues(grid []BeatRef, cand []Pair, kbase int) []created {
	var ms []int
	for _, p := range cand {
		if p.Key >= 0 && p.Key < len(grid) {
			ms = append(ms, grid[p.Key].Ms)
		} else {
			ms = append(ms, 0)
		}
	}
	var out []int
	n := limit
	for _, b := range grid {
		if b.Num == 1 {
			for i, t := range ms {
				if t == b.Ms {
					ms = append(ms[:i:i], ms[i+1:]...)
					break
				}
			}
			out = append(out, b.Ms)
			n--
			break
		}
	}
	n = min(n, len(ms))
	if n > 0 {
		rest := append([]int(nil), ms[:n]...)
		sort.Ints(rest)
		out = append(out, rest...)
	}
	res := make([]created, 0, len(out))
	for i, t := range out {
		k := 0
		if kbase+i < len(kinds) {
			k = kinds[kbase+i]
		}
		res = append(res, created{kind: k, ms: t})
	}
	return res
}

type Row struct {
	Color           int
	ColorTableIndex int
	Comment         string
	InFrame         int
	InMpegAbs       int
	InMpegFrame     int
	InMsec          int
	Kind            int
	OutMsec         int
}

// ! CueManager::create @0x1000558ec: InFrame = fcvtzu(ms * 0.15); the MPEG fields only for MP3s
// ! with DB BitRate 0 (VBR).
func cueRow(kind, ms int, vbrMp3 bool, mpegAbs int) Row {
	frame := int(fp.Fcvtzs64(float64(float64(ms) * 0.15)))
	r := Row{Color: 255, Comment: "CUE(Auto)", InFrame: frame, InMsec: ms, Kind: kind, OutMsec: -1}
	if vbrMp3 {
		r.InMpegFrame = frame >> 1
		r.InMpegAbs = mpegAbs
	}
	return r
}
