package grading

import (
	"testing"
	"time"
)

// D-204: which of a student's tries the report counts.
func TestPickMark(t *testing.T) {
	t1 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	t2, t3 := t1.Add(time.Hour), t1.Add(2*time.Hour)
	list := []submission{
		{score: 4, max: 10, pct: 40, complete: true, at: t1},
		{score: 8, max: 10, pct: 80, complete: true, at: t2},
		{score: 0, max: 10, pct: 0, complete: false, at: t3}, // still being marked
	}
	for pick, want := range map[string]float64{PickHigh: 80, PickLow: 40, PickAverage: 60, PickLatest: 80} {
		if got := pickMark(list, pick); got.pct != want || !got.complete {
			t.Errorf("%s = %+v, want %v", pick, got, want)
		}
	}
	if got := pickMark(list, PickAverage); got.score != 6 || got.max != 10 {
		t.Errorf("average marks = %+v", got)
	}
	// The newest complete try, wherever it is in the list.
	if got := pickMark([]submission{list[1], list[0]}, PickLatest); got.pct != 80 {
		t.Errorf("latest out of order = %+v", got)
	}
	pending := []submission{{pct: 0, max: 10, at: t1}}
	for _, pick := range []string{PickHigh, PickLow, PickAverage, PickLatest} {
		if got := pickMark(pending, pick); got.pct != 0 || got.complete {
			t.Errorf("only pending, %s = %+v", pick, got)
		}
	}
	for in, want := range map[string]string{"highest": PickHigh, "average": PickAverage, "latest": PickLatest, "": PickHigh} {
		if got := defaultPick(in); got != want {
			t.Errorf("defaultPick(%q) = %q", in, got)
		}
	}
}
