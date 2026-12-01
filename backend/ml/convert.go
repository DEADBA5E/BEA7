package ml

import (
	"math"
	"strconv"
	"strings"

	"github.com/cockroachdb/errors"
	"github.com/csquared/deadalyze/client"

	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/fp"
)

func settings(bpmRange int) (map[string]any, error) {
	if bpmRange == 0 {
		bpmRange = 1
	}
	if bpmRange < 1 || bpmRange > 10 {
		return nil, errors.Newf("ml: BPM range index %d, want 1..10", bpmRange)
	}
	r := grid.BPMRangeList[bpmRange]
	return map[string]any{"max_bpm": r[1], "min_bpm": r[0]}, nil
}

func toGrid(ev client.Event) (*backend.Grid, error) {
	bpm100 := fp.Fcvtzs32(math.Round(ev.BPM * 100))
	if bpm100 <= 0 || bpm100 > math.MaxUint16 {
		return nil, errors.Newf("ml: grid BPM %v out of range", ev.BPM)
	}
	g := &backend.Grid{BPM: bpm100}
	for _, b := range ev.Beats {
		num, ms := b[0], b[1]
		if ms < 0 {
			continue
		}
		if num < 1 || num > math.MaxUint16 || ms > math.MaxUint32 {
			return nil, errors.Newf("ml: beat %v out of range", b)
		}
		g.Beats = append(g.Beats, grid.DetailedBeatInfo{BPM: uint16(bpm100), Ms: uint32(ms), Num: uint16(num)})
	}
	if len(g.Beats) == 0 {
		return nil, errors.New("ml: the engine found no beats")
	}
	return g, nil
}

// ! Camelot nB is a major key a fifth (7 semitones) per step from 8B = C; nA is its relative minor.
// ! Key codes count roots from A (key.Name), majors 0–11 and minors 12–23.
func keyCode(camelot string) (*int, error) {
	if camelot == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(camelot[:len(camelot)-1])
	mode := strings.ToUpper(camelot[len(camelot)-1:])
	if err != nil || n < 1 || n > 12 || mode != "A" && mode != "B" {
		return nil, errors.Newf("ml: Camelot key %q", camelot)
	}
	fromC := (7*(n-8)%12 + 12) % 12
	code := (fromC + 3) % 12
	if mode == "A" {
		code = fromC + 12
	}
	return &code, nil
}
