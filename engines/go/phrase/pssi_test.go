package phrase_test

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/engines/go/phrase"
)

func TestPSSI(t *testing.T) {
	t.Run("roundtrip", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			r    phrase.Result
		}{
			{"empty", phrase.Result{EndBeat: 1, Header1C: 1, Mood: 3}},
			{"two", phrase.Result{EndBeat: 401, Header1C: 2, Header1D: 19, Mood: 1, Phrases: []phrase.Phrase{
				{Beat: 1, Kind: 1, Pos16: 3, Pos4: 1, Pos8: 2},
				{Aori: 1, Beat: 65, Beat4: 1, FillIn: 1, FillPos: 377, Judge: 2, Kind: 5, Moriage: 1, Pos16: 6, Pos4: 4, Pos8: 5},
			}}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				b := tc.r.PSSI()
				got, err := phrase.ParsePSSI(b)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got.PSSI(), b) {
					t.Errorf("re-packed PSSI %x, want %x", got.PSSI(), b)
				}
				if !reflect.DeepEqual(got.Phrases, tc.r.Phrases) && len(tc.r.Phrases) > 0 {
					t.Errorf("phrases %+v, want %+v", got.Phrases, tc.r.Phrases)
				}
			})
		}
	})
	t.Run("reject", func(t *testing.T) {
		good := (&phrase.Result{Phrases: make([]phrase.Phrase, 2)}).PSSI()
		for _, tc := range []struct {
			b    []byte
			name string
		}{
			{good[:0x10], "short"},
			{good[:len(good)-1], "truncated"},
			{append([]byte("PQTZ"), good[4:]...), "fourcc"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := phrase.ParsePSSI(tc.b); err == nil {
					t.Error("accepted")
				}
			})
		}
	})
}
