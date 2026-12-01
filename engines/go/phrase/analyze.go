package phrase

import "github.com/cockroachdb/errors"

type Beat struct {
	Ms       int
	Num      int
	Tempo100 int
}

var (
	errShortPCM = errors.New("phrase: PCM shorter than total")
	firstBarPos = [4]int{1, 4, 3, 2}
)

func Analyze(L, R []float32, sr int, beats []Beat, bpm100, key int) (*Result, error) {
	if R == nil {
		R = L
	}
	firstMs, beatPos, err := gridInputs(beats, bpm100)
	if err != nil {
		return nil, err
	}
	f, err := extract(L, R, sr, len(L), bpm100, firstMs, beatPos, key)
	if err != nil || f == nil {
		return nil, err
	}
	return judge(f)
}

func gridInputs(beats []Beat, bpm100 int) (firstMs, beatPos int, err error) {
	if len(beats) < 8 {
		return 0, 0, errors.Newf("phrase: %d beats, need at least 8", len(beats))
	}
	b := beats[0]
	firstMs, beatPos = b.Ms, 1
	if b.Num >= 1 && b.Num <= 4 {
		beatPos = firstBarPos[b.Num-1]
	}
	if bpm100 != b.Tempo100 {
		period := 6000000.0 / float64(bpm100)
		if period < float64(firstMs) && float64(firstMs) < 2.0*period {
			firstMs -= cvt(period)
			if beatPos == 1 {
				beatPos = 4
			} else {
				beatPos--
			}
		}
	}
	return firstMs, beatPos, nil
}

func extract(L, R []float32, sr, total, bpm100, firstMs, beatPos, key int) (*features, error) {
	c, err := getConsts(sr)
	if err != nil {
		return nil, err
	}
	if len(L) < total || len(R) < total {
		return nil, errShortPCM
	}
	if total <= 0 {
		return nil, errors.Newf("phrase: %d samples", total)
	}
	bpm := float64(float64(bpm100) * dbits(0x3F847AE147AE147B))
	block := blockSize(c.fs)
	mono := mix(L, R, total)
	low := stageA(c, mono, total, block)
	if len(low) == 0 {
		return nil, errors.New("phrase: empty stage A buffer")
	}
	b := subMainB(c, low, bpm, firstMs)
	f := &features{BPM: bpm, BarPos: b.barPos, BeatPos: beatPos, Dotted: b.dotted, FS: c.fs, FS8: c.fs8, FirstMs: firstMs,
		Key: key, SnareCount: b.snareCount, SnareFirst: b.snareFirst, SnarePos: b.snarePos, Total: total}
	sc := newStageC(c, f)
	if !sc.enough {
		return nil, nil
	}
	if err := sc.run(mono, block); err != nil {
		return nil, err
	}
	return f, nil
}
