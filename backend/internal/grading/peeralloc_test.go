package grading

import (
	"fmt"
	"math/rand"
	"testing"
)

// D-207: sharing out reviews. Never one's own work, as many as asked (or as
// many as there are), spread evenly, and what someone already has counts.
func TestAllocate(t *testing.T) {
	people := func(n int) ([]string, []peerTarget) {
		var rs []string
		var ts []peerTarget
		for i := 0; i < n; i++ {
			id := fmt.Sprintf("u%d", i)
			rs = append(rs, id)
			ts = append(ts, peerTarget{ID: "t" + id, Owners: []string{id}})
		}
		return rs, ts
	}

	rs, ts := people(7)
	got := allocate(rs, ts, 3, nil, rand.New(rand.NewSource(1)))
	load := map[string]int{}
	for _, r := range rs {
		if len(got[r]) != 3 {
			t.Fatalf("%s got %v", r, got[r])
		}
		seen := map[string]bool{}
		for _, x := range got[r] {
			if x == "t"+r {
				t.Fatalf("%s reviews their own", r)
			}
			if seen[x] {
				t.Fatalf("%s twice %s", r, x)
			}
			seen[x] = true
			load[x]++
		}
	}
	for _, tg := range ts {
		if load[tg.ID] != 3 {
			t.Fatalf("load %v", load)
		}
	}

	// Two pieces of work, four reviewers (two of them the owners): each gets what isn't theirs.
	rs = []string{"a", "b", "c", "d"}
	ts = []peerTarget{{ID: "ta", Owners: []string{"a"}}, {ID: "tb", Owners: []string{"b"}}}
	got = allocate(rs, ts, 3, nil, rand.New(rand.NewSource(2)))
	if len(got["a"]) != 1 || got["a"][0] != "tb" || len(got["b"]) != 1 || len(got["c"]) != 2 || len(got["d"]) != 2 {
		t.Fatalf("got %v", got)
	}

	// A group's work: none of its members review it.
	ts = []peerTarget{{ID: "g1", Owners: []string{"a", "b"}}, {ID: "g2", Owners: []string{"c", "d"}}}
	got = allocate(rs, ts, 1, nil, rand.New(rand.NewSource(3)))
	if got["a"][0] != "g2" || got["b"][0] != "g2" || got["c"][0] != "g1" || got["d"][0] != "g1" {
		t.Fatalf("groups %v", got)
	}

	// Allocated again: what someone has counts toward their number, and isn't given twice.
	rs, ts = people(5)
	have := map[string][]string{"u0": {"tu1"}}
	got = allocate(rs, ts, 2, have, rand.New(rand.NewSource(4)))
	if len(got["u0"]) != 1 || got["u0"][0] == "tu1" || got["u0"][0] == "tu0" {
		t.Fatalf("u0 got %v", got["u0"])
	}
	if len(got["u1"]) != 2 {
		t.Fatalf("u1 got %v", got["u1"])
	}
}

// Spread evenly whatever the shuffle: no piece of work gets two more reviews than another.
func TestAllocateEven(t *testing.T) {
	for _, c := range []struct{ n, each int }{{7, 3}, {10, 3}, {5, 4}, {12, 2}, {3, 1}, {30, 5}} {
		for seed := int64(0); seed < 200; seed++ {
			var rs []string
			var ts []peerTarget
			for i := 0; i < c.n; i++ {
				id := fmt.Sprintf("u%d", i)
				rs = append(rs, id)
				ts = append(ts, peerTarget{ID: "t" + id, Owners: []string{id}})
			}
			got := allocate(rs, ts, c.each, nil, rand.New(rand.NewSource(seed)))
			load := map[string]int{}
			for _, r := range rs {
				if len(got[r]) != c.each {
					t.Fatalf("%v seed %d: %s got %v", c, seed, r, got[r])
				}
				for _, x := range got[r] {
					load[x]++
				}
			}
			lo, hi := 1<<30, 0
			for _, tg := range ts {
				lo, hi = min(lo, load[tg.ID]), max(hi, load[tg.ID])
			}
			if hi-lo > 1 {
				t.Fatalf("%v seed %d: loads %v", c, seed, load)
			}
		}
	}
}
