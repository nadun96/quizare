package content

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"

	"github.com/nadun96/quizplatform/internal/platform/audit"
	"github.com/nadun96/quizplatform/internal/platform/balance"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// Purposes (D-192) and the groups under them: "Lab work", "Field trip". They
// began as groups made for an assessment (D-187); any later activity can use
// them again, and a purpose can be attached to topics, whose activities are
// offered its groups first. Groups are filled by hand, copied from another
// purpose, or made by joining or at random:
//
// The teacher says how many; students join
// by themselves for a time, or are spread at random. When joining is over,
// whoever has no group is spread at random over the emptiest ones. Then each
// group gets a leader: its members vote for a time, the teacher chooses, or
// chance does; a group without one when the time is up gets the member with
// the most votes, or anyone at random when nobody voted.

const (
	FormingJoin   = "join"
	FormingRandom = "random"
	FormingManual = "manual" // filled by hand, or copied from others (D-192)
	FormingCopy   = "copy"   // asked for only; kept as manual

	LeadersVote    = "vote"
	LeadersTeacher = "teacher"
	LeadersRandom  = "random"
	LeadersNone    = "none"

	// The phases of a set.
	PhaseJoining = "joining"
	PhaseLeader  = "leader"
	PhaseDone    = "done"

	maxGroupSets = 50
	maxMinutes   = 30 * 24 * 60
)

// GroupSet is a purpose and its groups.
type GroupSet struct {
	ID          string     `json:"id"`
	ClassroomID string     `json:"classroom_id"`
	Name        string     `json:"name"`
	Forming     string     `json:"forming"`
	MaxSize     *int       `json:"max_size"`
	JoinUntil   *time.Time `json:"join_until"`
	Leaders     string     `json:"leaders"`
	LeadUntil   *time.Time `json:"lead_until"`
	Phase       string     `json:"phase"`
	Groups      int        `json:"groups"`
	Waiting     int        `json:"waiting"` // students with no group in it
	Votes       int        `json:"votes"`   // members who voted
	CreatedAt   time.Time  `json:"created_at"`
	Topics      []SetTopic `json:"topics"` // attached to (D-192)
	Uses        int        `json:"uses"`   // assignments and presentation tasks using it

	balance     bool
	leadMinutes *int
	placedAt    *time.Time
	ledAt       *time.Time
}

// SetTopic is a topic a purpose is attached to.
type SetTopic struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

const groupSetCols = `SELECT g.id::text, g.classroom_id::text, g.name, g.forming, g.max_size, g.balance, g.join_until, g.placed_at, g.leaders, g.lead_minutes, g.lead_until, g.led_at, g.created_at,
	(SELECT count(*)::int FROM content.categories c WHERE c.set_id = g.id),
	(SELECT count(*)::int FROM content.enrolments e WHERE e.classroom_id = g.classroom_id AND e.status = 'active'
		AND NOT EXISTS (SELECT 1 FROM content.enrolment_categories ec JOIN content.categories c ON c.id = ec.category_id WHERE ec.enrolment_id = e.id AND c.set_id = g.id)),
	(SELECT count(*)::int FROM content.group_votes v JOIN content.categories c ON c.id = v.category_id WHERE c.set_id = g.id),
	(SELECT coalesce(jsonb_agg(jsonb_build_object('id', t.id, 'name', t.name) ORDER BY m.position, t.position, lower(t.name)), '[]') FROM content.group_set_topics x
		JOIN content.topics t ON t.id = x.topic_id JOIN content.modules m ON m.id = t.module_id WHERE x.set_id = g.id),
	(SELECT count(*)::int FROM grading.offline_assignments a WHERE a.group_set_id = g.id) + (SELECT count(*)::int FROM grading.pres_tasks p WHERE p.group_set_id = g.id)
	FROM content.group_sets g`

func scanGroupSet(r pgx.Row) (GroupSet, error) {
	var g GroupSet
	err := r.Scan(&g.ID, &g.ClassroomID, &g.Name, &g.Forming, &g.MaxSize, &g.balance, &g.JoinUntil, &g.placedAt, &g.Leaders, &g.leadMinutes, &g.LeadUntil, &g.ledAt, &g.CreatedAt,
		&g.Groups, &g.Waiting, &g.Votes, &g.Topics, &g.Uses)
	switch {
	case g.placedAt == nil:
		g.Phase = PhaseJoining
	case g.ledAt == nil:
		g.Phase = PhaseLeader
	default:
		g.Phase = PhaseDone
	}
	return g, err
}

// GroupSetInput makes a set.
type GroupSetInput struct {
	Name        string `json:"name"` // the groups are "<name> 1", "<name> 2"...
	Count       int    `json:"count"`
	MaxSize     *int   `json:"max_size"`
	Forming     string `json:"forming"`
	Balance     bool   `json:"balance"`
	JoinMinutes *int   `json:"join_minutes"` // none: until the teacher closes it
	Leaders     string `json:"leaders"`
	LeadMinutes *int   `json:"lead_minutes"` // vote: needed; teacher: then chance decides
	// copy: the purpose whose groups are copied, with their members; "": the general ones.
	CopyOf   string   `json:"copy_of"`
	TopicIDs []string `json:"topic_ids"` // attached to these topics (D-192)
}

func (in *GroupSetInput) check(students int) map[string]string {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	bad := map[string]string{}
	minutes := func(key string, m *int) {
		if m != nil && (*m < 1 || *m > maxMinutes) {
			bad[key] = "from 1 minute to 30 days"
		}
	}
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 50 {
		bad["name"] = "1 to 50 characters"
	}
	if in.Forming == FormingManual || in.Forming == FormingCopy {
		// Filled already or by the teacher: nothing to join, vote on or limit.
		in.Leaders, in.JoinMinutes, in.LeadMinutes, in.MaxSize = LeadersNone, nil, nil, nil
		if in.Forming == FormingManual && (in.Count < 0 || in.Count > maxCategories) {
			bad["count"] = fmt.Sprintf("up to %d groups", maxCategories)
		}
		return bad
	}
	if in.Count < 2 || in.Count > maxCategories {
		bad["count"] = fmt.Sprintf("from 2 to %d groups", maxCategories)
	}
	if in.MaxSize != nil {
		switch {
		case *in.MaxSize < 1 || *in.MaxSize > 1000:
			bad["max_size"] = "between 1 and 1000 students, or no limit"
		case bad["count"] == "" && *in.MaxSize*in.Count < students:
			bad["max_size"] = fmt.Sprintf("%d groups of %d hold %d students; the course has %d", in.Count, *in.MaxSize, *in.MaxSize*in.Count, students)
		}
	}
	if in.Forming != FormingJoin && in.Forming != FormingRandom {
		bad["forming"] = "join, random, manual or copy"
	}
	minutes("join_minutes", in.JoinMinutes)
	switch in.Leaders {
	case LeadersVote:
		if in.LeadMinutes == nil {
			bad["lead_minutes"] = "give the groups a time to vote"
		}
	case LeadersTeacher, LeadersRandom, LeadersNone:
	default:
		bad["leaders"] = "vote, teacher, random or none"
	}
	minutes("lead_minutes", in.LeadMinutes)
	return bad
}

// CreateGroupSet makes the groups and, with random forming, fills them.
func (s *Service) CreateGroupSet(ctx context.Context, teacherID, classroomID string, in GroupSetInput) (GroupSet, error) {
	if _, err := s.GetClassroom(ctx, teacherID, classroomID); err != nil {
		return GroupSet{}, err
	}
	var students, sets int
	if err := s.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM content.enrolments WHERE classroom_id=$1 AND status='active'),
		(SELECT count(*) FROM content.group_sets WHERE classroom_id=$1)`, classroomID).Scan(&students, &sets); err != nil {
		return GroupSet{}, err
	}
	if bad := in.check(students); len(bad) > 0 {
		return GroupSet{}, httpx.Invalid(bad)
	}
	if sets >= maxGroupSets {
		return GroupSet{}, httpx.Conflict(fmt.Sprintf("a course can have at most %d purposes; delete some first", maxGroupSets))
	}
	now := time.Now()
	var joinUntil *time.Time
	if in.Forming == FormingJoin && in.JoinMinutes != nil {
		t := now.Add(time.Duration(*in.JoinMinutes) * time.Minute)
		joinUntil = &t
	}
	copied := in.Forming == FormingCopy
	var from *string
	if copied {
		from, in.Forming = &in.CopyOf, FormingManual
		n, _, err := s.roomFor(ctx, classroomID, &from)
		if err != nil {
			return GroupSet{}, err
		}
		if n == 0 {
			return GroupSet{}, httpx.Invalid(map[string]string{"copy_of": "there are no groups to copy"})
		}
	}
	var ready *time.Time
	if in.Forming == FormingManual {
		ready = &now
	}
	var id string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := freePurpose(ctx, tx, classroomID, in.Name, ""); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO content.group_sets (classroom_id, name, forming, max_size, balance, join_until, leaders, lead_minutes, created_by, placed_at, led_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10) RETURNING id::text`,
			classroomID, in.Name, in.Forming, in.MaxSize, in.Balance, joinUntil, in.Leaders, in.LeadMinutes, teacherID, ready).Scan(&id); err != nil {
			return err
		}
		if err := attachTopics(ctx, tx, id, classroomID, in.TopicIDs); err != nil {
			return err
		}
		if copied {
			if err := copyGroups(ctx, tx, classroomID, from, id); err != nil {
				return err
			}
		} else {
			for i := range in.Count {
				if _, err := tx.Exec(ctx, `INSERT INTO content.categories (classroom_id, name, color, position, set_id) VALUES ($1, $2, $3, $4, $5)`,
					classroomID, fmt.Sprintf("%s %d", in.Name, i+1), i%8+1, setPosition(&id)+i, id); err != nil {
					return err
				}
			}
		}
		if err := audit.Log(ctx, tx, teacherID, "group_set_made", "group_set", id, in); err != nil {
			return err
		}
		if ready != nil {
			return nil
		}
		return s.settleGroupSet(ctx, tx, id, now, in.Forming == FormingRandom)
	})
	if err != nil {
		return GroupSet{}, err
	}
	return scanGroupSet(s.pool.QueryRow(ctx, groupSetCols+` WHERE g.id=$1`, id))
}

// freePurpose refuses a name another purpose of the course has.
func freePurpose(ctx context.Context, tx pgx.Tx, classroomID, name, except string) error {
	var taken bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM content.group_sets WHERE classroom_id=$1 AND lower(name)=lower($2) AND id::text<>$3)`, classroomID, name, except).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return httpx.Invalid(map[string]string{"name": "this course already has groups with this name; use them or give another name"})
	}
	return nil
}

// attachTopics makes these the topics a purpose is attached to.
func attachTopics(ctx context.Context, tx pgx.Tx, setID, classroomID string, topics []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM content.group_set_topics WHERE set_id=$1`, setID); err != nil {
		return err
	}
	want := map[string]bool{}
	for _, t := range topics {
		want[strings.ToLower(t)] = true
	}
	if len(want) == 0 {
		return nil
	}
	tag, err := tx.Exec(ctx, `INSERT INTO content.group_set_topics (set_id, topic_id)
		SELECT $1, t.id FROM content.topics t JOIN content.modules m ON m.id=t.module_id WHERE m.classroom_id=$2 AND t.id::text = ANY($3)`, setID, classroomID, slices.Collect(maps.Keys(want)))
	if err != nil {
		return err
	}
	if int(tag.RowsAffected()) != len(want) {
		return httpx.Invalid(map[string]string{"topic_ids": "topics of this course"})
	}
	return nil
}

// copyGroups copies the groups under a purpose (nil: the general ones) with
// their active members, roles, public names and avatars.
func copyGroups(ctx context.Context, tx pgx.Tx, classroomID string, from *string, to string) error {
	rows, err := tx.Query(ctx, `SELECT id::text FROM content.categories WHERE classroom_id=$1 AND set_id IS NOT DISTINCT FROM $2::uuid ORDER BY position, lower(name)`, classroomID, from)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for i, old := range ids {
		if _, err := tx.Exec(ctx, `WITH made AS (
				INSERT INTO content.categories (classroom_id, name, color, position, set_id, public_name, figure)
				SELECT classroom_id, name, color, $3, $2, public_name, figure FROM content.categories WHERE id=$1 RETURNING id)
			INSERT INTO content.enrolment_categories (enrolment_id, category_id, role)
			SELECT ec.enrolment_id, made.id, ec.role FROM made, content.enrolment_categories ec
			JOIN content.enrolments e ON e.id=ec.enrolment_id AND e.status='active' WHERE ec.category_id=$1`, old, to, setPosition(&to)+i); err != nil {
			return err
		}
	}
	return nil
}

// freeNames gives n names "<prefix> 1", "<prefix> 2"... that no general group of the course has.
func freeNames(ctx context.Context, tx pgx.Tx, classroomID, prefix string, n int) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT lower(name) FROM content.categories WHERE classroom_id = $1 AND set_id IS NULL`, classroomID)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, x := range names {
		taken[x] = true
	}
	out := make([]string, 0, n)
	for k := 1; len(out) < n; k++ {
		if name := fmt.Sprintf("%s %d", prefix, k); !taken[strings.ToLower(name)] {
			out = append(out, name)
		}
	}
	return out, nil
}

// settleGroupSet moves a set on when its time is up, or now when next is
// set: first joining ends, then the leaders are settled.
func (s *Service) settleGroupSet(ctx context.Context, tx pgx.Tx, id string, now time.Time, next bool) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM content.group_sets WHERE id=$1 FOR UPDATE`, id); err != nil {
		return err
	}
	g, err := scanGroupSet(tx.QueryRow(ctx, groupSetCols+` WHERE g.id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	due := func(t *time.Time) bool { return t != nil && !now.Before(*t) }
	if g.Phase == PhaseJoining {
		if !next && !due(g.JoinUntil) {
			return nil
		}
		next = false
		if _, err := placeLeft(ctx, tx, g.ClassroomID, &g.ID, g.MaxSize, g.balance); err != nil {
			return err
		}
		if g.leadMinutes != nil && (g.Leaders == LeadersVote || g.Leaders == LeadersTeacher) {
			t := now.Add(time.Duration(*g.leadMinutes) * time.Minute)
			g.LeadUntil = &t
		}
		if _, err := tx.Exec(ctx, `UPDATE content.group_sets SET placed_at=$2, lead_until=$3 WHERE id=$1`, id, now, g.LeadUntil); err != nil {
			return err
		}
		g.Phase = PhaseLeader
	}
	if g.Phase != PhaseLeader {
		return nil
	}
	settle := next || due(g.LeadUntil)
	switch g.Leaders {
	case LeadersNone, LeadersRandom:
		settle = true
	case LeadersTeacher: // over as soon as each group with students has one
		if !settle {
			if err := tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM content.categories c WHERE c.set_id=$1
				AND EXISTS (SELECT 1 FROM content.enrolment_categories ec WHERE ec.category_id=c.id)
				AND NOT EXISTS (SELECT 1 FROM content.enrolment_categories ec WHERE ec.category_id=c.id AND ec.role='leader'))
				AND EXISTS (SELECT 1 FROM content.enrolment_categories ec JOIN content.categories c ON c.id=ec.category_id WHERE c.set_id=$1)`, id).Scan(&settle); err != nil {
				return err
			}
		}
	}
	if !settle {
		return nil
	}
	if g.Leaders != LeadersNone {
		// The most votes, else anyone: ties and no votes at all go by chance.
		if _, err := tx.Exec(ctx, `UPDATE content.enrolment_categories ec SET role='leader' FROM (
				SELECT DISTINCT ON (m.category_id) m.category_id, m.enrolment_id
				FROM content.enrolment_categories m
				JOIN content.categories c ON c.id = m.category_id AND c.set_id = $1
				JOIN content.enrolments e ON e.id = m.enrolment_id AND e.status = 'active'
				CROSS JOIN LATERAL (SELECT count(*) AS n FROM content.group_votes v
					JOIN content.enrolment_categories vm ON vm.category_id = v.category_id AND vm.enrolment_id = v.voter_id
					WHERE v.category_id = m.category_id AND v.candidate_id = m.enrolment_id) t
				WHERE NOT EXISTS (SELECT 1 FROM content.enrolment_categories l WHERE l.category_id = m.category_id AND l.role = 'leader')
				ORDER BY m.category_id, t.n DESC, random()) p
			WHERE ec.category_id = p.category_id AND ec.enrolment_id = p.enrolment_id`, id); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE content.group_sets SET led_at=$2 WHERE id=$1`, id, now)
	return err
}

// placeLeft spreads the course's students who have no group under a purpose
// (nil: no general group) over its groups, the emptiest first, and says how many.
func placeLeft(ctx context.Context, tx pgx.Tx, classroomID string, set *string, maxSize *int, even bool) (int, error) {
	rows, err := tx.Query(ctx, `SELECT c.id::text, coalesce(u.gender, ''), ec.enrolment_id IS NOT NULL FROM content.categories c
		LEFT JOIN content.enrolment_categories ec ON ec.category_id = c.id
		LEFT JOIN content.enrolments e ON e.id = ec.enrolment_id LEFT JOIN auth.users u ON u.id = e.user_id
		WHERE c.classroom_id = $1 AND c.set_id IS NOT DISTINCT FROM $2::uuid ORDER BY c.position, c.id`, classroomID, set)
	if err != nil {
		return 0, err
	}
	var ids []string
	var groups []balance.Group
	taken := 0
	for rows.Next() {
		var id, gender string
		var someone bool
		if err := rows.Scan(&id, &gender, &someone); err != nil {
			rows.Close()
			return 0, err
		}
		if n := len(ids); n == 0 || ids[n-1] != id {
			ids = append(ids, id)
			groups = append(groups, balance.Group{Genders: map[string]int{}})
		}
		if someone {
			last := &groups[len(groups)-1]
			last.Size++
			taken++
			if !even {
				gender = ""
			}
			last.Genders[gender]++
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return 0, err
	}
	prows, err := tx.Query(ctx, `SELECT e.id::text, coalesce(u.gender, '') FROM content.enrolments e LEFT JOIN auth.users u ON u.id = e.user_id
		WHERE e.classroom_id = $1 AND e.status = 'active'
		AND NOT EXISTS (SELECT 1 FROM content.enrolment_categories ec JOIN content.categories c ON c.id = ec.category_id WHERE ec.enrolment_id = e.id AND c.classroom_id = $1 AND c.set_id IS NOT DISTINCT FROM $2::uuid)`, classroomID, set)
	if err != nil {
		return 0, err
	}
	people, err := pgx.CollectRows(prows, func(r pgx.CollectableRow) (balance.Person, error) {
		var p balance.Person
		err := r.Scan(&p.ID, &p.Gender)
		return p, err
	})
	if err != nil {
		return 0, err
	}
	// Nobody stays out: a course that has grown past its groups' limit goes over it.
	limit := 0
	if maxSize != nil && *maxSize*len(ids) >= taken+len(people) {
		limit = *maxSize
	}
	placed := 0
	for i, at := range balance.Share(people, groups, limit, even, nil) {
		if at < 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO content.enrolment_categories (enrolment_id, category_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, people[i].ID, ids[at]); err != nil {
			return 0, err
		}
		placed++
	}
	return placed, nil
}

// ShareOutInput spreads a course's students over the groups under a purpose (D-192).
type ShareOutInput struct {
	SetID       string `json:"set_id"`       // "": the general groups
	Who         string `json:"who"`          // ungrouped: those in none of these groups; all: everyone afresh
	KeepLeaders bool   `json:"keep_leaders"` // all: each group keeps its leader
	Balance     bool   `json:"balance"`      // spread each gender evenly
}

// ShareOut puts students in the groups a purpose already has.
func (s *Service) ShareOut(ctx context.Context, teacherID, classroomID string, in ShareOutInput) (int, error) {
	if _, err := s.GetClassroom(ctx, teacherID, classroomID); err != nil {
		return 0, err
	}
	if in.Who != "all" && in.Who != "ungrouped" {
		return 0, httpx.Invalid(map[string]string{"who": "all or ungrouped"})
	}
	set := &in.SetID
	n, _, err := s.roomFor(ctx, classroomID, &set)
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, httpx.Invalid(map[string]string{"set_id": "there are no groups to share students out to; add some first"})
	}
	placed := 0
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// One at a time in a course, so nobody lands in two groups.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM content.classrooms WHERE id=$1 FOR UPDATE`, classroomID); err != nil {
			return err
		}
		var most *int
		if set == nil {
			if err := tx.QueryRow(ctx, `SELECT max_size FROM content.group_policy WHERE classroom_id=$1`, classroomID).Scan(&most); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		} else {
			var joining bool
			if err := tx.QueryRow(ctx, `SELECT max_size, placed_at IS NULL FROM content.group_sets WHERE id=$1 FOR UPDATE`, *set).Scan(&most, &joining); err != nil {
				return err
			}
			if joining {
				return httpx.Conflict("students are still joining these groups; end joining first")
			}
		}
		if in.Who == "all" {
			if _, err := tx.Exec(ctx, `DELETE FROM content.enrolment_categories ec USING content.categories c
				WHERE c.id=ec.category_id AND c.classroom_id=$1 AND c.set_id IS NOT DISTINCT FROM $2::uuid AND NOT ($3 AND ec.role='leader')`, classroomID, set, in.KeepLeaders); err != nil {
				return err
			}
		}
		var err error
		if placed, err = placeLeft(ctx, tx, classroomID, set, most, in.Balance); err != nil {
			return err
		}
		return audit.Log(ctx, tx, teacherID, "groups_shared_out", "classroom", classroomID, in)
	})
	return placed, err
}

// SettleGroupSets moves on every set whose time is up; with a classroom, only its own.
func (s *Service) SettleGroupSets(ctx context.Context, classroomID string) error {
	rows, err := s.pool.Query(ctx, `SELECT id::text FROM content.group_sets WHERE led_at IS NULL AND ($1 = '' OR classroom_id::text = $1)
		AND ((placed_at IS NULL AND join_until <= now()) OR (placed_at IS NOT NULL AND (lead_until <= now() OR leaders = 'teacher')))`, classroomID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return s.settleGroupSet(ctx, tx, id, time.Now(), false) }); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) groupSets(ctx context.Context, classroomID string) ([]GroupSet, error) {
	if err := s.SettleGroupSets(ctx, classroomID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, groupSetCols+` WHERE g.classroom_id=$1 ORDER BY g.created_at DESC`, classroomID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (GroupSet, error) { return scanGroupSet(r) })
	if out == nil {
		out = []GroupSet{}
	}
	return out, err
}

// GroupSets lists a course's purposes, newest first.
func (s *Service) GroupSets(ctx context.Context, teacherID, classroomID string) ([]GroupSet, error) {
	if _, err := s.GetClassroom(ctx, teacherID, classroomID); err != nil {
		return nil, err
	}
	return s.groupSets(ctx, classroomID)
}

func (s *Service) ownedGroupSet(ctx context.Context, teacherID, id string) (GroupSet, error) {
	g, err := scanGroupSet(s.pool.QueryRow(ctx, groupSetCols+` WHERE g.id::text=$1 AND content.teaches(g.classroom_id, $2)`, id, teacherID))
	if errors.Is(err, pgx.ErrNoRows) {
		return g, httpx.ErrNotFound
	}
	return g, err
}

// GroupSetStep is the teacher moving a set on now, or giving more time.
type GroupSetStep struct {
	Phase   string `json:"phase"`   // the phase they saw, so two clicks don't skip one
	Minutes int    `json:"minutes"` // 0: end the phase now; else it lasts this much longer from now
}

// StepGroupSet ends the set's phase now, or sets how long it still lasts.
func (s *Service) StepGroupSet(ctx context.Context, teacherID, id string, in GroupSetStep) (GroupSet, error) {
	g, err := s.ownedGroupSet(ctx, teacherID, id)
	if err != nil {
		return g, err
	}
	if in.Minutes < 0 || in.Minutes > maxMinutes {
		return g, httpx.Invalid(map[string]string{"minutes": "from 1 minute to 30 days"})
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		now := time.Now()
		var placed, led bool
		if err := tx.QueryRow(ctx, `SELECT placed_at IS NOT NULL, led_at IS NOT NULL FROM content.group_sets WHERE id=$1 FOR UPDATE`, id).Scan(&placed, &led); err != nil {
			return err
		}
		phase, col := PhaseJoining, "join_until"
		if placed {
			phase, col = PhaseLeader, "lead_until"
		}
		if led || phase != in.Phase {
			return httpx.Conflict("these groups have moved on; look again")
		}
		if in.Minutes == 0 {
			if err := s.settleGroupSet(ctx, tx, id, now, true); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, `UPDATE content.group_sets SET `+col+`=$2 WHERE id=$1`, id, now.Add(time.Duration(in.Minutes)*time.Minute)); err != nil {
			return err
		}
		return audit.Log(ctx, tx, teacherID, "group_set_step", "group_set", id, in)
	})
	if err != nil {
		return g, err
	}
	return s.ownedGroupSet(ctx, teacherID, id)
}

// GroupSetChange renames a purpose, or changes the topics it is attached to
// (D-192); what is left out stays.
type GroupSetChange struct {
	Name     *string   `json:"name"`
	TopicIDs *[]string `json:"topic_ids"`
}

func (s *Service) UpdateGroupSet(ctx context.Context, teacherID, id string, in GroupSetChange) (GroupSet, error) {
	g, err := s.ownedGroupSet(ctx, teacherID, id)
	if err != nil {
		return g, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if in.Name != nil {
			name := strings.Join(strings.Fields(*in.Name), " ")
			if n := utf8.RuneCountInString(name); n < 1 || n > 50 {
				return httpx.Invalid(map[string]string{"name": "1 to 50 characters"})
			}
			if err := freePurpose(ctx, tx, g.ClassroomID, name, id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE content.group_sets SET name=$2 WHERE id=$1`, id, name); err != nil {
				return err
			}
		}
		if in.TopicIDs != nil {
			if err := attachTopics(ctx, tx, id, g.ClassroomID, *in.TopicIDs); err != nil {
				return err
			}
		}
		return audit.Log(ctx, tx, teacherID, "group_set_changed", "group_set", id, in)
	})
	if err != nil {
		return g, err
	}
	return s.ownedGroupSet(ctx, teacherID, id)
}

// DeleteGroupSet removes the set with its groups, unless an assessment uses it.
func (s *Service) DeleteGroupSet(ctx context.Context, teacherID, id string) error {
	if _, err := s.ownedGroupSet(ctx, teacherID, id); err != nil {
		return err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM content.group_sets WHERE id=$1`, id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, teacherID, "group_set_deleted", "group_set", id, nil)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return httpx.Conflict("an assessment uses these groups; delete it or give it other groups first")
	}
	return err
}

// ---------- students ----------

var (
	errJoiningOver = httpx.NewError(http.StatusConflict, "groups_closed", "the time to choose a group is over")
	errVotingOver  = httpx.NewError(http.StatusConflict, "voting_closed", "there's no vote for this group's leader now")
)

const joiningOpen = `SELECT placed_at IS NULL AND (join_until IS NULL OR join_until > now()), max_size FROM content.group_sets WHERE id=$1 FOR UPDATE`

// joinSetGroup puts the student in a group of a set, out of the one they
// had chosen in it, while joining is open.
func (s *Service) joinSetGroup(ctx context.Context, userID, enrolment, categoryID, setID string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var open bool
		var most *int
		// The set's lock makes students take turns, so the limit holds.
		if err := tx.QueryRow(ctx, joiningOpen, setID).Scan(&open, &most); err != nil {
			return err
		}
		if !open {
			return errJoiningOver
		}
		var size int
		var in bool
		if err := tx.QueryRow(ctx, `SELECT count(*), coalesce(bool_or(ec.enrolment_id=$2), false) FROM content.enrolment_categories ec JOIN content.enrolments e ON e.id=ec.enrolment_id AND e.status='active'
			WHERE ec.category_id=$1`, categoryID, enrolment).Scan(&size, &in); err != nil {
			return err
		}
		if in {
			return nil
		}
		if most != nil && size >= *most {
			return httpx.NewError(http.StatusConflict, "group_full", "this group is full")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM content.enrolment_categories ec USING content.categories c WHERE c.id=ec.category_id AND c.set_id=$2 AND ec.enrolment_id=$1`, enrolment, setID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO content.enrolment_categories (enrolment_id, category_id, self_joined) VALUES ($1, $2, true)`, enrolment, categoryID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, userID, "group_joined", "category", categoryID, nil)
	})
}

// leaveSetGroup takes them out again while joining is open.
func (s *Service) leaveSetGroup(ctx context.Context, enrolment, categoryID, setID string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var open bool
		var most *int
		if err := tx.QueryRow(ctx, joiningOpen, setID).Scan(&open, &most); err != nil {
			return err
		}
		if !open {
			return errJoiningOver
		}
		_, err := tx.Exec(ctx, `DELETE FROM content.enrolment_categories WHERE enrolment_id=$1 AND category_id=$2`, enrolment, categoryID)
		return err
	})
}

// VoteLeader is a member voting for their group's leader (themself allowed);
// voting again changes it.
func (s *Service) VoteLeader(ctx context.Context, userID, categoryID, candidate string) error {
	c, enrolment, err := s.groupOfStudent(ctx, userID, categoryID)
	if err != nil {
		return err
	}
	if c.SetID == nil {
		return errVotingOver
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var open bool
		if err := tx.QueryRow(ctx, `SELECT leaders='vote' AND placed_at IS NOT NULL AND led_at IS NULL AND lead_until > now() FROM content.group_sets WHERE id=$1 FOR SHARE`, *c.SetID).Scan(&open); err != nil {
			return err
		}
		if !open {
			return errVotingOver
		}
		var mine bool
		var chosen *string
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM content.enrolment_categories WHERE category_id=$1 AND enrolment_id=$2),
			(SELECT e.id::text FROM content.enrolment_categories ec JOIN content.enrolments e ON e.id=ec.enrolment_id AND e.status='active' WHERE ec.category_id=$1 AND e.user_id::text=$3)`,
			categoryID, enrolment, candidate).Scan(&mine, &chosen); err != nil {
			return err
		}
		if !mine {
			return httpx.NewError(http.StatusForbidden, "no_group", "you aren't in that group")
		}
		if chosen == nil {
			return httpx.Invalid(map[string]string{"user_id": "choose someone in your group"})
		}
		_, err := tx.Exec(ctx, `INSERT INTO content.group_votes (category_id, voter_id, candidate_id) VALUES ($1, $2, $3)
			ON CONFLICT (category_id, voter_id) DO UPDATE SET candidate_id=$3, voted_at=now()`, categoryID, enrolment, *chosen)
		return err
	})
}

// MyGroupSet is a set as a student of the course sees it.
type MyGroupSet struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	ClassroomID string     `json:"classroom_id"`
	Classroom   string     `json:"classroom"`
	Phase       string     `json:"phase"`
	JoinUntil   *time.Time `json:"join_until"`
	Leaders     string     `json:"leaders"`
	LeadUntil   *time.Time `json:"lead_until"`
	MaxSize     *int       `json:"max_size"`
	GroupID     *string    `json:"group_id"` // the student's group in it
	Vote        *string    `json:"vote"`     // whom they voted for
}

// mySets lists the sets of one course, or (classroomID "") those still being
// made in every course the student is in.
func (s *Service) mySets(ctx context.Context, userID, classroomID string) ([]MyGroupSet, error) {
	rows, err := s.pool.Query(ctx, `SELECT g.id::text, g.name, g.classroom_id::text, k.name,
			CASE WHEN g.placed_at IS NULL THEN 'joining' WHEN g.led_at IS NULL THEN 'leader' ELSE 'done' END,
			g.join_until, g.leaders, g.lead_until, g.max_size, mine.id::text, v.user_id::text
		FROM content.group_sets g
		JOIN content.classrooms k ON k.id = g.classroom_id AND k.archived_at IS NULL
		JOIN content.enrolments e ON e.classroom_id = g.classroom_id AND e.user_id = $1 AND e.status = 'active'
		LEFT JOIN LATERAL (SELECT c.id FROM content.enrolment_categories ec JOIN content.categories c ON c.id = ec.category_id WHERE ec.enrolment_id = e.id AND c.set_id = g.id LIMIT 1) mine ON true
		LEFT JOIN LATERAL (SELECT ce.user_id FROM content.group_votes x JOIN content.enrolments ce ON ce.id = x.candidate_id WHERE x.category_id = mine.id AND x.voter_id = e.id) v ON true
		WHERE CASE WHEN $2 = '' THEN g.led_at IS NULL AND (g.placed_at IS NULL OR g.leaders = 'vote') ELSE g.classroom_id::text = $2 END
		ORDER BY g.created_at DESC`, userID, classroomID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (MyGroupSet, error) {
		var g MyGroupSet
		err := r.Scan(&g.ID, &g.Name, &g.ClassroomID, &g.Classroom, &g.Phase, &g.JoinUntil, &g.Leaders, &g.LeadUntil, &g.MaxSize, &g.GroupID, &g.Vote)
		return g, err
	})
	if out == nil {
		out = []MyGroupSet{}
	}
	return out, err
}

// ---------- the job ----------

// SettleArgs is the job that settles deadlines nobody is looking at.
type SettleArgs struct{}

func (SettleArgs) Kind() string { return "group_sets_settle" }

type SettleWorker struct {
	river.WorkerDefaults[SettleArgs]
	Service *Service
}

func (w *SettleWorker) Work(ctx context.Context, _ *river.Job[SettleArgs]) error {
	return w.Service.SettleGroupSets(ctx, "")
}

// SettlePeriodic runs it every minute.
func SettlePeriodic() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(time.Minute), func() (river.JobArgs, *river.InsertOpts) { return SettleArgs{}, nil }, nil)
}

// ---------- HTTP ----------

func (s *Service) groupSetRoutes(r chi.Router) {
	r.Method("GET", "/classrooms/{id}/group-sets", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		sets, err := s.GroupSets(r.Context(), uid(r), chi.URLParam(r, "id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"sets": sets})
		return nil
	}))
	r.Method("POST", "/classrooms/{id}/group-sets", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in GroupSetInput
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		g, err := s.CreateGroupSet(r.Context(), uid(r), chi.URLParam(r, "id"), in)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, g)
		return nil
	}))
	r.Method("POST", "/classrooms/{id}/groups/share", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in ShareOutInput
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		n, err := s.ShareOut(r.Context(), uid(r), chi.URLParam(r, "id"), in)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]int{"placed": n})
		return nil
	}))
	r.Method("POST", "/group-sets/{id}/step", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in GroupSetStep
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		g, err := s.StepGroupSet(r.Context(), uid(r), chi.URLParam(r, "id"), in)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, g)
		return nil
	}))
	r.Method("PATCH", "/group-sets/{id}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in GroupSetChange
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		g, err := s.UpdateGroupSet(r.Context(), uid(r), chi.URLParam(r, "id"), in)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, g)
		return nil
	}))
	r.Method("DELETE", "/group-sets/{id}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		if err := s.DeleteGroupSet(r.Context(), uid(r), chi.URLParam(r, "id")); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))
}
