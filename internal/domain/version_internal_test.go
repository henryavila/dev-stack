package domain

import "testing"

// "<0" não passa pelo construtor; a interseção também a trata como vazia.
func TestIntersectTetoZero(t *testing.T) {
	zero, err := ParseVersion("0")
	if err != nil {
		t.Fatal(err)
	}
	none := Range{below: zero, hasBelow: true}
	for _, pair := range [][2]Range{{none, {}}, {{}, none}, {none, none}} {
		if got, ok := pair[0].Intersect(pair[1]); ok {
			t.Errorf("%q ∩ %q = %q, quer vazia", pair[0], pair[1], got)
		}
	}
}
