// Package mix puts choices in an order that doesn't give the answer away.
package mix

import (
	"hash/fnv"
	"math/rand"
	"slices"
)

// Seeded is a copy of xs in an order fixed by seed, so a page loaded again
// shows the same one. It never gives the solved order: solved lists the
// items' ids (nil when no order is the answer).
func Seeded[T any](xs []T, seed string, solved []string, id func(T) string) []T {
	out := slices.Clone(xs)
	h := fnv.New64a()
	_, _ = h.Write([]byte(seed))
	rng := rand.New(rand.NewSource(int64(h.Sum64())))
	rng.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	if len(out) > 1 && slices.EqualFunc(out, solved, func(x T, want string) bool { return id(x) == want }) {
		out[0], out[1] = out[1], out[0]
	}
	return out
}
