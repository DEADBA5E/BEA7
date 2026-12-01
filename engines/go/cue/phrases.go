package cue

import "github.com/DEADBA5E/DEADBEA7/engines/go/phrase"

func (in *Input) UsePhrases(r *phrase.Result) {
	in.Mood = r.Mood
	in.Phrases = in.Phrases[:0]
	for _, p := range r.Phrases {
		in.Phrases = append(in.Phrases, Phrase{Beat: p.Beat, Kind: p.Kind})
	}
}

func (in *Input) ComputePhrases(beats []phrase.Beat, bpm100, key int) (bool, error) {
	r, err := phrase.Analyze(in.L, in.R, in.SR, beats, bpm100, key)
	if err != nil || r == nil {
		return false, err
	}
	in.UsePhrases(r)
	return true, nil
}
