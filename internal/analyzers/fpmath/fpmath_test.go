package fpmath_test

import (
	"testing"

	"github.com/DEADBA5E/DEADBEA7/internal/analyzers/fpmath"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	t.Run("fixtures", func(t *testing.T) {
		if testing.Short() {
			t.Skip("loads packages")
		}
		for _, pkg := range []string{"bad", "good"} {
			t.Run(pkg, func(t *testing.T) {
				analysistest.Run(t, analysistest.TestData(), fpmath.Analyzer, pkg)
			})
		}
	})
}
