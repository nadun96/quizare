package grading

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Blended peer review (D-209). A work or answer round counted as blend makes
// the activity's mark (1 − w) × the teacher's or automatic mark + w × the
// peer mark. A contribution round counted as blend scales each member's mark
// by their rating over their group's average, held within the round's
// limits, never above the most marks.

type blendRound struct {
	id, kind, item, form, quiz, classroom string
	weight, lo, hi                        float64
}

// reportKey is the Results item an activity's marks are under.
func (b blendRound) reportKey() string {
	switch b.kind {
	case PeerSession:
		return Key("quiz", b.quiz)
	case PeerTutorial, PeerOffline, PeerPresentation, PeerPoll:
		return Key(b.kind, b.item)
	}
	return ""
}

func (s *Service) blendMarks(ctx context.Context, classroomID string, subs map[string]map[string][]submission) error {
	rows, err := s.pool.Query(ctx, `SELECT r.id::text, r.kind, r.item_id::text, r.form, coalesce(ls.quiz_id::text, ''), r.classroom_id::text,
			r.blend_weight::float8, r.factor_min::float8, r.factor_max::float8
		FROM grading.peer_rounds r LEFT JOIN live.sessions ls ON r.kind = 'session' AND ls.id = r.item_id
		WHERE r.classroom_id = $1 AND r.counts = 'blend' AND jsonb_array_length(r.criteria) > 0 ORDER BY r.created_at`, classroomID)
	if err != nil {
		return err
	}
	rounds, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (blendRound, error) {
		var b blendRound
		return b, r.Scan(&b.id, &b.kind, &b.item, &b.form, &b.quiz, &b.classroom, &b.weight, &b.lo, &b.hi)
	})
	if err != nil {
		return err
	}
	for _, b := range rounds {
		key := b.reportKey()
		if key == "" {
			continue
		}
		// A session's tries only: the quiz may have had other sessions.
		var inSession map[string]map[time.Time]bool
		if b.kind == PeerSession {
			if inSession, err = s.sessionTimes(ctx, b.item); err != nil {
				return err
			}
		}
		apply := func(user string, f func(x *submission)) {
			list := subs[user][key]
			for i := range list {
				if inSession != nil && !inSession[user][list[i].at] {
					continue
				}
				f(&list[i])
			}
		}
		if b.form == FormContribution {
			factors, err := s.contributionFactors(ctx, b)
			if err != nil {
				return err
			}
			for user, f := range factors {
				apply(user, func(x *submission) { x.setPct(min(100, x.exactPct()*f)) })
			}
			continue
		}
		peer, err := s.peerPcts(ctx, b.id)
		if err != nil {
			return err
		}
		for user, p := range peer {
			apply(user, func(x *submission) { x.setPct((1-b.weight)*x.exactPct() + b.weight*p) })
		}
	}
	return nil
}

// setPct changes the mark to a percentage of the same most marks.
func (x *submission) setPct(p float64) {
	x.pct = p
	if x.max > 0 {
		x.score = p * x.max / 100
	}
}

// sessionTimes are when each student's tries of a session were handed in, as the report has them.
func (s *Service) sessionTimes(ctx context.Context, sessionID string) (map[string]map[time.Time]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT user_id::text, coalesce(submitted_at, created_at) FROM live.attempts WHERE session_id = $1`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[time.Time]bool{}
	for rows.Next() {
		var u string
		var at time.Time
		if err := rows.Scan(&u, &at); err != nil {
			return nil, err
		}
		if out[u] == nil {
			out[u] = map[time.Time]bool{}
		}
		out[u][at] = true
	}
	return out, rows.Err()
}

// peerPcts is each owner's peer mark in a round, as a percentage: their
// pieces of work's marks added up over their most marks.
func (s *Service) peerPcts(ctx context.Context, roundID string) (map[string]float64, error) {
	rows, err := s.pool.Query(ctx, `SELECT o.user_id::text, 100 * sum(pm.avg) / sum(pm.mx)
		FROM grading.peer_rounds r
		JOIN (SELECT DISTINCT round_id, target_kind, target_id FROM grading.peer_allocations) t ON t.round_id = r.id
		CROSS JOIN LATERAL (SELECT avg(pk.total)::float8 AS avg, count(*) AS n,
				(SELECT sum((c->>'max')::numeric) FROM jsonb_array_elements(r.criteria) c)::float8 AS mx
			FROM grading.peer_allocations a JOIN grading.peer_marks pk ON pk.allocation_id = a.id
			WHERE a.round_id = r.id AND a.target_id = t.target_id AND NOT pk.excluded) pm
		CROSS JOIN LATERAL grading.peer_owners(t.target_kind, t.target_id) o (user_id)
		WHERE r.id = $1 AND pm.n > 0 AND pm.mx > 0 GROUP BY o.user_id`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var u string
		var p float64
		if err := rows.Scan(&u, &p); err != nil {
			return nil, err
		}
		out[u] = p
	}
	return out, rows.Err()
}

// contributionFactors are each rated member's rating over their group's average, held within the round's limits.
func (s *Service) contributionFactors(ctx context.Context, b blendRound) (map[string]float64, error) {
	a, err := s.activity(ctx, b.kind, b.item)
	if err != nil {
		return nil, err
	}
	ts, err := s.contributionTargets(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT a.target_id::text, avg(m.total)::float8 FROM grading.peer_allocations a JOIN grading.peer_marks m ON m.allocation_id = a.id
		WHERE a.round_id = $1 AND NOT m.excluded GROUP BY a.target_id`, b.id)
	if err != nil {
		return nil, err
	}
	avg := map[string]float64{}
	for rows.Next() {
		var u string
		var x float64
		if err := rows.Scan(&u, &x); err != nil {
			rows.Close()
			return nil, err
		}
		avg[u] = x
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sum, n := map[string]float64{}, map[string]int{}
	for _, t := range ts {
		if x, ok := avg[t.ID]; ok {
			sum[t.Group] += x
			n[t.Group]++
		}
	}
	out := map[string]float64{}
	for _, t := range ts {
		x, ok := avg[t.ID]
		if !ok || sum[t.Group] == 0 {
			continue
		}
		f := x / (sum[t.Group] / float64(n[t.Group]))
		out[t.ID] = min(b.hi, max(b.lo, f))
	}
	return out, nil
}
