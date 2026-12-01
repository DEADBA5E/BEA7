package waveform_test

import (
	"testing"

	"github.com/DEADBA5E/DEADBEA7/engines/go/waveform"
)

func BenchmarkMono(b *testing.B) {
	in := synth(44100, 44100*300, true)
	for b.Loop() {
		waveform.Mono(in)
	}
}
