package presentation

import (
	"reflect"
	"strings"
	"testing"
)

func deck(texts ...string) []Slide {
	var out []Slide
	for i, t := range texts {
		out = append(out, Slide{N: i + 1, Text: t})
	}
	return out
}

func TestCarryNotes(t *testing.T) {
	before := deck("intro", "cells", "same", "same", "end")
	for name, c := range map[string]struct {
		notes []Note
		after []Slide
		want  []Note
	}{
		"follow their slide":  {[]Note{{1, "a"}, {2, "b"}}, deck("intro", "new", "cells"), []Note{{1, "a"}, {3, "b"}}},
		"unsure, keep number": {[]Note{{3, "c"}, {4, "d"}}, deck("same", "x", "y", "same"), []Note{{3, "c"}, {4, "d"}}},
		"past the end stay":   {[]Note{{5, "e"}}, deck("intro"), []Note{{5, "e"}}},
		"meeting are joined":  {[]Note{{2, "b"}, {3, "c"}}, deck("intro", "x", "cells"), []Note{{3, "b\n\nc"}}},
	} {
		if got := carryNotes(c.notes, before, c.after); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	long := strings.Repeat("x", 3000)
	got := carryNotes([]Note{{2, long}, {3, long}}, before, deck("intro", "x", "cells"))
	if len(got) != 2 || got[0].N != 3 || got[1].N != 1 {
		t.Errorf("too long to join: %d notes", len(got))
	}
}
