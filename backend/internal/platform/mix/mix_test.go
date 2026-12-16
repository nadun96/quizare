package mix

import (
	"fmt"
	"slices"
	"testing"
)

func TestSeeded(t *testing.T) {
	in := []string{"a", "b", "c", "d"}
	id := func(s string) string { return s }
	orders := map[string]bool{}
	for i := range 300 {
		seed := fmt.Sprint(i)
		got := Seeded(in, seed, in, id)
		if slices.Equal(got, in) {
			t.Fatalf("seed %s gave the solved order", seed)
		}
		if !slices.Equal(got, Seeded(in, seed, in, id)) {
			t.Fatalf("seed %s isn't stable", seed)
		}
		sorted := slices.Sorted(slices.Values(got))
		if !slices.Equal(sorted, in) {
			t.Fatalf("items changed: %v", got)
		}
		orders[fmt.Sprint(got)] = true
	}
	if len(orders) < 15 {
		t.Fatalf("only %d orders", len(orders))
	}
	if !slices.Equal(in, []string{"a", "b", "c", "d"}) {
		t.Fatal("the original was changed")
	}
}
