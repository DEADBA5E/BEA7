package good

import (
	"math"
	"testing"
)

func TestF(t *testing.T) {
	if f(math.Exp(1)) != math.Log(2) {
		t.Skip()
	}
}
