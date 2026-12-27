package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/DEADBA5E/CDB/cli"
	"github.com/DEADBA5E/CDB/source"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/library"
)

func (a app) compare() cli.Command {
	fl := cli.NewFlags("compare")
	all := fl.Bool("all", false, "list every track, not only those that differ")
	asJSON := fl.Bool("json", false, "print one JSON object per listed track")
	return cli.Command{
		About: `Compare each track's BPM and key from its tags with the results saved for each engine.
Nothing is analyzed. Tracks whose BPMs differ by more than 1 are listed, and those where
go and rekordbox aren't identical; * marks the current result.`,
		Args:  "[SRC...]",
		Flags: fl,
		Run: func(ctx context.Context, args []string) error {
			targets, err := source.Resolve(ctx, args)
			if err != nil {
				return err
			}
			for _, t := range targets {
				db, err := openRead(ctx, t)
				if err != nil {
					return err
				}
				tracks, err := library.Compare(ctx, db, t.Scopes)
				if err := cmp.Or(err, db.Close()); err != nil {
					return err
				}
				if err := a.report(t.Library, tracks, *all, *asJSON); err != nil {
					return err
				}
			}
			return nil
		},
		Summary: "Compare tagged BPM and key with each engine's saved results",
	}
}

type difference struct {
	library.Comparison
	Differences []string `json:"differences,omitempty"`
}

func (a app) report(name string, tracks []library.Comparison, all, asJSON bool) error {
	present := map[string]bool{}
	for _, t := range tracks {
		for e := range t.Findings {
			present[e] = true
		}
	}
	rank := []string{library.Tag, string(analyze.Go), string(analyze.Rekordbox), "ml"}
	columns := slices.SortedFunc(maps.Keys(present), func(a, b string) int {
		order := func(name string) int {
			if i := slices.Index(rank, name); i >= 0 {
				return i
			}
			return len(rank)
		}
		return cmp.Or(cmp.Compare(order(a), order(b)), cmp.Compare(a, b))
	})
	listed := slices.DeleteFunc(slices.Clone(tracks), func(t library.Comparison) bool { return !all && len(notes(t, columns)) == 0 })
	if asJSON {
		enc := json.NewEncoder(a.out)
		for _, t := range listed {
			if err := enc.Encode(difference{Comparison: t, Differences: notes(t, columns)}); err != nil {
				return err
			}
		}
		return nil
	}
	fmt.Fprintln(a.out, name)
	w := tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
	if len(listed) > 0 {
		fmt.Fprintf(w, "\nTRACK\t%s\tDIFFERENCE\n", strings.ToUpper(strings.Join(columns, "\t")))
	}
	for _, t := range listed {
		fmt.Fprintf(w, "%s\t", cmp.Or(t.Title, t.Path))
		for _, c := range columns {
			fmt.Fprintf(w, "%s\t", cell(t.Findings[c]))
		}
		fmt.Fprintln(w, strings.Join(notes(t, columns), "; "))
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintln(a.out)
	for i, x := range columns {
		for _, y := range columns[i+1:] {
			fmt.Fprintln(a.out, agreement(tracks, x, y))
		}
	}
	if len(columns) < 2 {
		fmt.Fprintln(a.out, "nothing to compare yet")
	}
	return nil
}

func cell(f library.Finding) string {
	if f.BPM == 0 && f.Key == "" {
		return "-"
	}
	s := strings.TrimSpace(fmt.Sprintf("%.2f %s", f.BPM, f.Key))
	if f.BPM == 0 {
		s = f.Key
	}
	if f.Current {
		s += " *"
	}
	return s
}

func notes(t library.Comparison, columns []string) []string {
	var out []string
	for i, x := range columns {
		for j, y := range columns[i+1:] {
			f, okF := t.Findings[x]
			g, okG := t.Findings[y]
			if !okF || !okG {
				continue
			}
			if exact(x, y) {
				if d := f.Differences(g); len(d) > 0 {
					out = append(out, "go and rekordbox: "+strings.Join(d, ", "))
				}
				continue
			}
			repeats := slices.ContainsFunc(columns[i+1:i+1+j], func(c string) bool {
				return t.Findings[c].BPM > 0 && t.Findings[c].SameBPM(g) && !t.Findings[c].SameBPM(f)
			})
			if f.BPM > 0 && g.BPM > 0 && !f.SameBPM(g) && !repeats {
				out = append(out, ratio(x, y, f, g))
			}
		}
	}
	return out
}

func ratio(x, y string, f, g library.Finding) string {
	double := f
	double.BPM *= 2
	half := f
	half.BPM /= 2
	switch {
	case double.SameBPM(g):
		return fmt.Sprintf("%s is half of %s", x, y)
	case half.SameBPM(g):
		return fmt.Sprintf("%s is double %s", x, y)
	}
	return fmt.Sprintf("%s and %s differ", x, y)
}

// ! The go engine reproduces rekordbox bit for bit, so any difference between them is a bug.
func exact(x, y string) bool { return x == string(analyze.Go) && y == string(analyze.Rekordbox) }

func agreement(tracks []library.Comparison, x, y string) string {
	var bpm, bpms, key, keys, both, identical int
	for _, t := range tracks {
		f, okF := t.Findings[x]
		g, okG := t.Findings[y]
		if !okF || !okG {
			continue
		}
		both++
		if len(f.Differences(g)) == 0 {
			identical++
		}
		if f.BPM > 0 && g.BPM > 0 {
			bpms++
			if f.SameBPM(g) {
				bpm++
			}
		}
		if f.Key != "" && g.Key != "" {
			keys++
			if f.Key == g.Key {
				key++
			}
		}
	}
	s := fmt.Sprintf("%s and %s: BPM agrees on %d of %d tracks, key on %d of %d", x, y, bpm, bpms, key, keys)
	if exact(x, y) {
		s += fmt.Sprintf("; %d of %d identical in everything", identical, both)
	}
	return s
}
