package grading

import (
	"math/rand"
	"sort"
)

// peerTarget is a piece of work to review and whose it is.
type peerTarget struct {
	ID     string
	Owners []string
}

// allocate shares out reviews (D-207): each reviewer is given up to each
// targets that aren't theirs and that they don't have already (have), always
// the least reviewed first, so the work is spread evenly. Reviewers and
// targets are shuffled; ties go round the circle from the reviewer's own
// work, which gives a plain rotation when everyone reviews everyone's. It
// returns the new targets per reviewer.
func allocate(reviewers []string, targets []peerTarget, each int, have map[string][]string, rnd *rand.Rand) map[string][]string {
	ts := append([]peerTarget(nil), targets...)
	rnd.Shuffle(len(ts), func(a, b int) { ts[a], ts[b] = ts[b], ts[a] })
	rs := append([]string(nil), reviewers...)
	rnd.Shuffle(len(rs), func(a, b int) { rs[a], rs[b] = rs[b], rs[a] })

	n := len(ts)
	own := map[string]map[string]bool{} // reviewer: targets of theirs
	start := map[string]int{}           // reviewer: where their circle starts
	load := map[string]int{}
	for i, t := range ts {
		for _, o := range t.Owners {
			if own[o] == nil {
				own[o] = map[string]bool{}
				start[o] = i
			}
			own[o][t.ID] = true
		}
	}
	for _, list := range have {
		for _, id := range list {
			load[id]++
		}
	}
	// Owners go in the order of their work, so the rotation lines up.
	sort.SliceStable(rs, func(a, b int) bool {
		sa, oka := start[rs[a]]
		sb, okb := start[rs[b]]
		if oka != okb {
			return oka
		}
		return sa < sb
	})

	out := map[string][]string{}
	next := 0 // where the circle starts for reviewers with no work of their own
	for _, r := range rs {
		had := map[string]bool{}
		for _, id := range have[r] {
			had[id] = true
		}
		need := each - len(have[r])
		if need <= 0 {
			continue
		}
		from, ok := start[r]
		if !ok {
			from, next = next, next+1
		}
		type cand struct{ id, dist int }
		var cands []cand
		for i, t := range ts {
			if own[r][t.ID] || had[t.ID] {
				continue
			}
			cands = append(cands, cand{i, ((i-from-1)%n + n) % n})
		}
		sort.Slice(cands, func(a, b int) bool {
			la, lb := load[ts[cands[a].id].ID], load[ts[cands[b].id].ID]
			if la != lb {
				return la < lb
			}
			return cands[a].dist < cands[b].dist
		})
		for _, c := range cands {
			if need == 0 {
				break
			}
			id := ts[c.id].ID
			out[r] = append(out[r], id)
			load[id]++
			need--
		}
	}
	return out
}
