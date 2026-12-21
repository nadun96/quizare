package content

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/platform/audit"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// Category is a teacher-defined label for students in a classroom (V2-03, D-41).
type Category struct {
	ID          string `json:"id"`
	ClassroomID string `json:"classroom_id"`
	Name        string `json:"name"`
	Color       int    `json:"color"` // 1-8, a slot of the categorical palette
	Position    int    `json:"position"`
	Members     int    `json:"members"`
	// What its leader named it for everyone to see (D-158); empty: its name.
	PublicName *string `json:"public_name"`
	// The purpose it is under (D-187, D-192); none: the course's general groups.
	SetID *string `json:"set_id,omitempty"`
	// That purpose's name, when a course's groups are listed.
	Purpose string `json:"purpose,omitempty"`
	// Its avatar (D-203), an emoji shown on its colour; "": just the colour.
	Figure string `json:"figure"`
}

// Shown is the name people see: the leader's choice if there is one.
func (c Category) Shown() string {
	if c.PublicName != nil && *c.PublicName != "" {
		return *c.PublicName
	}
	return c.Name
}

type CategoryInput struct {
	Name  *string `json:"name"`
	Color *int    `json:"color"`
	SetID *string `json:"set_id"` // the purpose it goes under (D-192); "": the general groups
	// Its avatar, one of auth.Figures (D-203); "": none.
	Figure *string `json:"figure"`
}

const maxCategories = 50

var errCategoryName = httpx.Conflict("a group with this name already exists there")

func validCategory(name string, color int) map[string]string {
	f := map[string]string{}
	if n := utf8.RuneCountInString(name); n < 1 || n > 60 {
		f["name"] = "name must be 1-60 characters"
	}
	if color < 1 || color > 8 {
		f["color"] = "color must be 1-8"
	}
	return f
}

// validFigure checks a group's avatar: one people can pick too, or none.
func validFigure(figure string) error {
	if figure != "" && !slices.Contains(auth.Figures, figure) {
		return httpx.Invalid(map[string]string{"figure": "pick one of the avatars"})
	}
	return nil
}

func (s *Service) ListCategories(ctx context.Context, teacherID, classroomID string) ([]Category, error) {
	if _, err := s.GetClassroom(ctx, teacherID, classroomID); err != nil {
		return nil, err
	}
	return s.categories(ctx, classroomID)
}

func (s *Service) categories(ctx context.Context, classroomID string) ([]Category, error) {
	rows, err := s.pool.Query(ctx, `SELECT c.id, c.classroom_id, c.name, c.color, c.position,
		(SELECT count(*) FROM content.enrolment_categories ec JOIN content.enrolments e ON e.id=ec.enrolment_id
		 WHERE ec.category_id=c.id AND e.status='active'), c.public_name, c.set_id, coalesce(g.name, ''), coalesce(c.figure, '')
		FROM content.categories c LEFT JOIN content.group_sets g ON g.id = c.set_id WHERE c.classroom_id=$1 ORDER BY g.created_at NULLS FIRST, g.id, c.position, lower(c.name)`, classroomID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Category, error) {
		var c Category
		err := r.Scan(&c.ID, &c.ClassroomID, &c.Name, &c.Color, &c.Position, &c.Members, &c.PublicName, &c.SetID, &c.Purpose, &c.Figure)
		return c, err
	})
	if out == nil {
		out = []Category{}
	}
	return out, err
}

func (s *Service) CreateCategory(ctx context.Context, teacherID, classroomID string, in CategoryInput) (Category, error) {
	if _, err := s.GetClassroom(ctx, teacherID, classroomID); err != nil {
		return Category{}, err
	}
	name, color := "", 0
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
	}
	var set *string
	if in.SetID != nil {
		set = in.SetID
	}
	n, position, err := s.roomFor(ctx, classroomID, &set)
	if err != nil {
		return Category{}, err
	}
	color = n%8 + 1 // next palette slot, so neighbouring categories differ
	if in.Color != nil {
		color = *in.Color
	}
	if f := validCategory(name, color); len(f) > 0 {
		return Category{}, httpx.Invalid(f)
	}
	figure := deref(in.Figure)
	if err := validFigure(figure); err != nil {
		return Category{}, err
	}
	if n >= maxCategories {
		return Category{}, errTooManyGroups
	}
	var c Category
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO content.categories (classroom_id, name, color, position, set_id, figure) VALUES ($1,$2,$3,$4,$5,nullif($6, ''))
			RETURNING id, classroom_id, name, color, position, set_id, coalesce(figure, '')`, classroomID, name, color, position, set, figure).
			Scan(&c.ID, &c.ClassroomID, &c.Name, &c.Color, &c.Position, &c.SetID, &c.Figure)
		if isUnique(err, "categories_name_key") {
			return errCategoryName
		}
		if err != nil {
			return err
		}
		return audit.Log(ctx, tx, teacherID, "category_created", "category", c.ID, map[string]any{"name": name})
	})
	return c, err
}

// ownedCategory returns the category if it belongs to one of the teacher's classrooms.
func (s *Service) ownedCategory(ctx context.Context, teacherID, id string) (Category, error) {
	var c Category
	err := s.pool.QueryRow(ctx, `SELECT c.id, c.classroom_id, c.name, c.color, c.position, c.set_id, coalesce(c.figure, '') FROM content.categories c
		JOIN content.classrooms k ON k.id=c.classroom_id WHERE c.id=$1 AND content.teaches(k.id, $2)`, id, teacherID).
		Scan(&c.ID, &c.ClassroomID, &c.Name, &c.Color, &c.Position, &c.SetID, &c.Figure)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, httpx.ErrNotFound
	}
	return c, err
}

func (s *Service) UpdateCategory(ctx context.Context, teacherID, id string, in CategoryInput) (Category, error) {
	c, err := s.ownedCategory(ctx, teacherID, id)
	if err != nil {
		return c, err
	}
	if in.Name != nil {
		c.Name = strings.TrimSpace(*in.Name)
	}
	if in.Color != nil {
		c.Color = *in.Color
	}
	if f := validCategory(c.Name, c.Color); len(f) > 0 {
		return c, httpx.Invalid(f)
	}
	if in.Figure != nil {
		if err := validFigure(*in.Figure); err != nil {
			return c, err
		}
		c.Figure = *in.Figure
	}
	if in.SetID != nil {
		to := in.SetID
		if *to == "" {
			to = nil
		}
		if deref(to) != deref(c.SetID) {
			if c, err = s.moveCategory(ctx, c, to); err != nil {
				return c, err
			}
		}
	}
	_, err = s.pool.Exec(ctx, `UPDATE content.categories SET name=$2, color=$3, set_id=$4, position=$5, figure=nullif($6, '') WHERE id=$1`, id, c.Name, c.Color, c.SetID, c.Position, c.Figure)
	if isUnique(err, "categories_name_key") || isUnique(err, "categories_public_name_key") {
		return c, errCategoryName
	}
	return c, err
}

var errTooManyGroups = httpx.Conflict("at most 50 groups can be together; make another purpose")

// roomFor counts the groups under a purpose of the course and says where the
// next one goes. A set of "" becomes nil: the general groups.
func (s *Service) roomFor(ctx context.Context, classroomID string, set **string) (n, position int, err error) {
	if *set != nil && **set == "" {
		*set = nil
	}
	if *set != nil {
		var ok bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM content.group_sets WHERE id::text=$1 AND classroom_id=$2)`, **set, classroomID).Scan(&ok); err != nil {
			return 0, 0, err
		}
		if !ok {
			return 0, 0, httpx.Invalid(map[string]string{"set_id": "a purpose of this course"})
		}
	}
	err = s.pool.QueryRow(ctx, `SELECT count(*), coalesce(max(position)+1, $3) FROM content.categories WHERE classroom_id=$1 AND set_id IS NOT DISTINCT FROM $2::uuid`,
		classroomID, *set, setPosition(*set)).Scan(&n, &position)
	return n, position, err
}

// setPosition is where the positions of a purpose's groups start: after the
// general ones, which come first where one is picked.
func setPosition(set *string) int {
	if set == nil {
		return 0
	}
	return 1000
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// moveCategory puts a group under another purpose (D-192), unless it has
// marks or work in an activity that uses the one it's under: they would go
// missing there.
func (s *Service) moveCategory(ctx context.Context, c Category, to *string) (Category, error) {
	n, position, err := s.roomFor(ctx, c.ClassroomID, &to)
	if err != nil {
		return c, err
	}
	if n >= maxCategories {
		return c, errTooManyGroups
	}
	var used bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM grading.offline_group_marks WHERE category_id=$1) OR EXISTS (SELECT 1 FROM grading.pres_submissions WHERE category_id=$1)`, c.ID).Scan(&used); err != nil {
		return c, err
	}
	if used {
		return c, httpx.Conflict("this group has marks or work in already, so it can't be moved; copy the groups instead")
	}
	c.SetID, c.Position = to, position
	return c, nil
}

func (s *Service) DeleteCategory(ctx context.Context, teacherID, id string) error {
	if _, err := s.ownedCategory(ctx, teacherID, id); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM content.categories WHERE id=$1`, id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, teacherID, "category_deleted", "category", id, nil)
	})
}

type AssignInput struct {
	EnrolmentIDs []string `json:"enrolment_ids"`
	Assigned     bool     `json:"assigned"` // true adds them to the category, false removes them
}

// AssignCategory adds students to, or removes them from, a category.
func (s *Service) AssignCategory(ctx context.Context, teacherID, categoryID string, in AssignInput) (int, error) {
	c, err := s.ownedCategory(ctx, teacherID, categoryID)
	if err != nil {
		return 0, err
	}
	if len(in.EnrolmentIDs) == 0 || len(in.EnrolmentIDs) > 1000 {
		return 0, httpx.Invalid(map[string]string{"enrolment_ids": "give 1-1000 enrolments"})
	}
	var n int64
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var tag interface{ RowsAffected() int64 }
		var err error
		if in.Assigned {
			// Only enrolments of the same classroom can be added.
			t, e := tx.Exec(ctx, `INSERT INTO content.enrolment_categories (enrolment_id, category_id)
				SELECT e.id, $1 FROM content.enrolments e WHERE e.id = ANY($2::uuid[]) AND e.classroom_id=$3
				ON CONFLICT DO NOTHING`, categoryID, in.EnrolmentIDs, c.ClassroomID)
			tag, err = t, e
		} else {
			t, e := tx.Exec(ctx, `DELETE FROM content.enrolment_categories WHERE category_id=$1 AND enrolment_id = ANY($2::uuid[])`, categoryID, in.EnrolmentIDs)
			tag, err = t, e
		}
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return audit.Log(ctx, tx, teacherID, "category_assigned", "category", categoryID, in)
	})
	return int(n), err
}

// categoriesOf returns the category ids of each enrolment, for the student list.
func (s *Service) categoriesOf(ctx context.Context, classroomID string) (map[string][]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT ec.enrolment_id, ec.category_id FROM content.enrolment_categories ec
		JOIN content.categories c ON c.id=ec.category_id WHERE c.classroom_id=$1 ORDER BY c.position, lower(c.name)`, classroomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var e, c string
		if err := rows.Scan(&e, &c); err != nil {
			return nil, err
		}
		out[e] = append(out[e], c)
	}
	return out, rows.Err()
}

// OfSet keeps the groups of one set; "" is the course's own.
func OfSet(cats []Category, setID string) []Category {
	out := []Category{}
	for _, c := range cats {
		if (c.SetID == nil && setID == "") || (c.SetID != nil && *c.SetID == setID) {
			out = append(out, c)
		}
	}
	return out
}

// CategoryMember is an active student in a category, for forming groups (V2-06).
type CategoryMember struct {
	CategoryID   string
	CategoryName string // the name people see: its public name if its leader set one
	Color        int
	UserID       string
	Role         string  // member, leader or assistant (D-158)
	SetID        *string // made for an assessment (D-187)
}

// CategoryMembers lists active students per category of a classroom the teacher owns.
func (s *Service) CategoryMembers(ctx context.Context, teacherID, classroomID string) ([]CategoryMember, error) {
	if _, err := s.GetClassroom(ctx, teacherID, classroomID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT c.id, coalesce(c.public_name, c.name), c.color, e.user_id, ec.role, c.set_id FROM content.categories c
		JOIN content.enrolment_categories ec ON ec.category_id=c.id
		JOIN content.enrolments e ON e.id=ec.enrolment_id AND e.status='active'
		WHERE c.classroom_id=$1 ORDER BY c.position, lower(c.name), e.created_at`, classroomID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (CategoryMember, error) {
		var m CategoryMember
		err := r.Scan(&m.CategoryID, &m.CategoryName, &m.Color, &m.UserID, &m.Role, &m.SetID)
		return m, err
	})
}

// SharesClassroom reports whether one of a and b teaches a classroom the
// other is enrolled in (pending or active). Teachers and their students may
// see each other's profile pictures (D-49).
func (s *Service) SharesClassroom(ctx context.Context, a, b string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM content.classrooms c JOIN content.enrolments e ON e.classroom_id=c.id
		WHERE e.status IN ('pending', 'active') AND ((content.teaches(c.id, $1) AND e.user_id=$2) OR (content.teaches(c.id, $2) AND e.user_id=$1)))`, a, b).Scan(&ok)
	return ok, err
}
