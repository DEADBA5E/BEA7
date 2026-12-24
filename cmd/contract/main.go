package main

import (
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/txtar"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/backend/plugin/pb"
	"github.com/DEADBA5E/DEADBEA7/internal/cli"
	"github.com/DEADBA5E/DEADBEA7/internal/golden"
)

func main() {
	schema, err := analyze.Schema()
	if err != nil {
		fmt.Fprintln(os.Stderr, "contract:", err)
		os.Exit(1)
	}
	os.Stdout.Write(txtar.Format(&txtar.Archive{Files: []txtar.File{
		{Data: append(schema, '\n'), Name: "analyze.schema.json"},
		{Data: pb.Proto, Name: "backend.proto"},
		{Data: []byte(cli.New(io.Discard, io.Discard).Help()), Name: "cli.txt"},
		{Data: []byte(expectations()), Name: "golden.txt"},
	}}))
}

func expectations() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# What the end-to-end tests accept as correct: rekordbox %s's analysis of the Wired CD\n", golden.RekordboxVersion)
	fmt.Fprintf(&b, "# (%s) and of the collection regression tracks, from internal/golden.\n", golden.WiredURL)
	b.WriteString("# pssi is the sha256 with header byte 0x1d (the prior key) zeroed; cues are kind/ms/frame/mpeg-frame/mpeg-offset.\n")
	b.WriteString("# waveform lines are the sha256 of each whole ANLZ tag; loudness values are exact (hex floats), gain and peak as master.db stores them.\n")
	for _, t := range golden.Wired() {
		fmt.Fprintf(&b, "\nwired %s %s\n  audio sha256 %s, %d bytes\n  bpm %d, key %s", t.ID, t.File, t.SHA256, t.Size, t.BPM, t.Key)
		if t.DBKey != "" {
			fmt.Fprintf(&b, " (rekordbox's DB holds the cloud-analysis key %s)", t.DBKey)
		}
		fmt.Fprintf(&b, "\n  pqtz %s\n  pqt2 %s\n  pssi %s\n  cues", t.PQTZDigest(), golden.Digest(t.Tag("PQT2")), t.PSSIDigest())
		for _, c := range t.Cues {
			fmt.Fprintf(&b, " %d/%d/%d/%d/%d", c.Kind, c.InMsec, c.InFrame, c.InMpegFrame, c.InMpegAbs)
		}
		if w, ok := golden.WiredWave(t.ID); ok {
			b.WriteString("\n  waveform")
			for _, k := range slices.Sorted(maps.Keys(w.Tags)) {
				fmt.Fprintf(&b, "\n    %s %s", strings.ToLower(k), w.Tags[k])
			}
			l := w.Loudness
			x := func(v float64) string { return strconv.FormatFloat(v, 'x', -1, 64) }
			fmt.Fprintf(&b, "\n  loudness: lufs %s, sample peak %s, auto gain %s dB, gain %s, peak %s", x(l.LUFS), x(l.SamplePeak),
				x(l.AutoGainDB), x(l.Gain), x(l.Peak))
		}
		if s, ok := golden.WiredStages(t.ID); ok {
			fmt.Fprintf(&b, "\n  stages: pcm %s (%d samples), legacy bpm %d, offset %d, window %d+%d,\n", s.PCM, s.Samples, s.LegacyBPM,
				s.Offset, s.Window[0], s.Window[1])
			fmt.Fprintf(&b, "    acts %s, ml bpm %d, focus bpm %d, focus %s,\n    cue scores %s", s.Acts, s.MLBPM, s.FocusBPM, s.Focus, s.CueScores)
		}
		b.WriteString("\n")
	}
	for _, t := range golden.Collection() {
		fmt.Fprintf(&b, "\ncollection %s (%s)\n  audio sha256 %s, %d bytes\n  range %d, bpm %d\n  pqtz %s\n", t.ID, t.Cause, t.SHA256, t.Size,
			t.Range, t.BPM, golden.Digest(t.PQTZ()))
		fmt.Fprintf(&b, "  stages: legacy bpm %d, offset %d, ml bpm %d, focus bpm %d, %d focus beats\n", t.LegacyBPM, t.Offset, t.MLBPM,
			t.FocusBPM, len(t.Focus))
	}
	return b.String()
}
