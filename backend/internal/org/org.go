// Package org is the institution (D-171): universities, their faculties,
// the faculties' departments and the departments' batches. People belong to
// a department and a student to one batch. A batch takes many courses
// (classrooms): linking one enrols its students, and students who join the
// batch later are enrolled too. Admins keep the tree and who is where;
// teachers link batches to the courses they teach.
package org

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nadun96/quizplatform/internal/platform/audit"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// Service keeps the institution.
type Service struct{ pool *pgxpool.Pool }

// NewService makes the service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Batch is a group of students who study together.
type Batch struct {
	ID           string `json:"id"`
	DepartmentID string `json:"department_id"`
	Name         string `json:"name"`
	IntakeYear   *int   `json:"intake_year"`
	Students     int    `json:"students"`
	Courses      int    `json:"courses"`
}

// Department is a department of a faculty.
type Department struct {
	ID        string  `json:"id"`
	FacultyID string  `json:"faculty_id"`
	Name      string  `json:"name"`
	People    int     `json:"people"`
	Batches   []Batch `json:"batches"`
}

// Faculty is a faculty of a university.
type Faculty struct {
	ID           string       `json:"id"`
	UniversityID string       `json:"university_id"`
	Name         string       `json:"name"`
	Departments  []Department `json:"departments"`
}

// University is the top of the tree.
type University struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	ShortName string    `json:"short_name"`
	Faculties []Faculty `json:"faculties"`
}

// Tree is every university with everything under it.
func (s *Service) Tree(ctx context.Context) ([]University, error) {
	out := []University{}
	rows, err := s.pool.Query(ctx, `SELECT id::text, name, short_name FROM org.universities ORDER BY lower(name)`)
	if err != nil {
		return nil, err
	}
	unis, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (University, error) {
		var u University
		return u, r.Scan(&u.ID, &u.Name, &u.ShortName)
	})
	if err != nil {
		return nil, err
	}
	rows, err = s.pool.Query(ctx, `SELECT id::text, university_id::text, name FROM org.faculties ORDER BY lower(name)`)
	if err != nil {
		return nil, err
	}
	facs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Faculty, error) {
		var f Faculty
		return f, r.Scan(&f.ID, &f.UniversityID, &f.Name)
	})
	if err != nil {
		return nil, err
	}
	rows, err = s.pool.Query(ctx, `SELECT d.id::text, d.faculty_id::text, d.name,
			(SELECT count(*)::int FROM auth.users u WHERE u.department_id = d.id AND u.status <> 'deleted')
		FROM org.departments d ORDER BY lower(d.name)`)
	if err != nil {
		return nil, err
	}
	deps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Department, error) {
		var d Department
		return d, r.Scan(&d.ID, &d.FacultyID, &d.Name, &d.People)
	})
	if err != nil {
		return nil, err
	}
	rows, err = s.pool.Query(ctx, `SELECT b.id::text, b.department_id::text, b.name, b.intake_year,
			(SELECT count(*)::int FROM auth.users u WHERE u.batch_id = b.id AND u.status <> 'deleted'),
			(SELECT count(*)::int FROM org.course_batches cb WHERE cb.batch_id = b.id)
		FROM org.batches b ORDER BY b.intake_year DESC NULLS LAST, lower(b.name)`)
	if err != nil {
		return nil, err
	}
	bats, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Batch, error) {
		var b Batch
		return b, r.Scan(&b.ID, &b.DepartmentID, &b.Name, &b.IntakeYear, &b.Students, &b.Courses)
	})
	if err != nil {
		return nil, err
	}
	for i := range deps {
		deps[i].Batches = []Batch{}
		for _, b := range bats {
			if b.DepartmentID == deps[i].ID {
				deps[i].Batches = append(deps[i].Batches, b)
			}
		}
	}
	for i := range facs {
		facs[i].Departments = []Department{}
		for _, d := range deps {
			if d.FacultyID == facs[i].ID {
				facs[i].Departments = append(facs[i].Departments, d)
			}
		}
	}
	for _, u := range unis {
		u.Faculties = []Faculty{}
		for _, f := range facs {
			if f.UniversityID == u.ID {
				u.Faculties = append(u.Faculties, f)
			}
		}
		out = append(out, u)
	}
	return out, nil
}

// Node is what's made or renamed: a university, faculty, department or batch.
type NodeInput struct {
	Name       string `json:"name"`
	ShortName  string `json:"short_name"`  // a university's
	IntakeYear *int   `json:"intake_year"` // a batch's
}

// Kinds of node, parent first.
const (
	KindUniversity = "university"
	KindFaculty    = "faculty"
	KindDepartment = "department"
	KindBatch      = "batch"
)

var tables = map[string]struct{ table, parent string }{
	KindUniversity: {"org.universities", ""},
	KindFaculty:    {"org.faculties", "university_id"},
	KindDepartment: {"org.departments", "faculty_id"},
	KindBatch:      {"org.batches", "department_id"},
}

func (in *NodeInput) check(kind string) error {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	in.ShortName = strings.TrimSpace(in.ShortName)
	bad := map[string]string{}
	max := 200
	if kind == KindBatch {
		max = 100
	}
	if in.Name == "" || utf8.RuneCountInString(in.Name) > max {
		bad["name"] = "a name of at most " + itoa(max) + " characters"
	}
	if utf8.RuneCountInString(in.ShortName) > 40 {
		bad["short_name"] = "at most 40 characters"
	}
	if in.IntakeYear != nil && (*in.IntakeYear < 1990 || *in.IntakeYear > 2100) {
		bad["intake_year"] = "a year from 1990 to 2100"
	}
	if len(bad) > 0 {
		return httpx.Invalid(bad)
	}
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

var errTaken = httpx.Invalid(map[string]string{"name": "there's already one by that name here"})

func taken(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

// Create adds a node under its parent ("" for a university).
func (s *Service) Create(ctx context.Context, actor, kind, parentID string, in NodeInput) (string, error) {
	t, ok := tables[kind]
	if !ok {
		return "", httpx.ErrNotFound
	}
	if err := in.check(kind); err != nil {
		return "", err
	}
	var id string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		switch kind {
		case KindUniversity:
			err = tx.QueryRow(ctx, `INSERT INTO org.universities (name, short_name) VALUES ($1, $2) RETURNING id::text`, in.Name, in.ShortName).Scan(&id)
		case KindBatch:
			err = tx.QueryRow(ctx, `INSERT INTO org.batches (department_id, name, intake_year) SELECT id, $2, $3 FROM org.departments WHERE id::text = $1 RETURNING id::text`,
				parentID, in.Name, in.IntakeYear).Scan(&id)
		default:
			parentTable := map[string]string{KindFaculty: "org.universities", KindDepartment: "org.faculties"}[kind]
			err = tx.QueryRow(ctx, `INSERT INTO `+t.table+` (`+t.parent+`, name) SELECT id, $2 FROM `+parentTable+` WHERE id::text = $1 RETURNING id::text`,
				parentID, in.Name).Scan(&id)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.ErrNotFound
		}
		if taken(err) {
			return errTaken
		}
		if err != nil {
			return err
		}
		return audit.Log(ctx, tx, actor, "org_"+kind+"_created", kind, id, in)
	})
	return id, err
}

// Update renames a node.
func (s *Service) Update(ctx context.Context, actor, kind, id string, in NodeInput) error {
	t, ok := tables[kind]
	if !ok {
		return httpx.ErrNotFound
	}
	if err := in.check(kind); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var tag pgconn.CommandTag
		var err error
		switch kind {
		case KindUniversity:
			tag, err = tx.Exec(ctx, `UPDATE org.universities SET name = $2, short_name = $3 WHERE id::text = $1`, id, in.Name, in.ShortName)
		case KindBatch:
			tag, err = tx.Exec(ctx, `UPDATE org.batches SET name = $2, intake_year = $3 WHERE id::text = $1`, id, in.Name, in.IntakeYear)
		default:
			tag, err = tx.Exec(ctx, `UPDATE `+t.table+` SET name = $2 WHERE id::text = $1`, id, in.Name)
		}
		if taken(err) {
			return errTaken
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return audit.Log(ctx, tx, actor, "org_"+kind+"_updated", kind, id, in)
	})
}

// Delete removes a node and everything under it. People stay, without it;
// students already enrolled through a batch stay in their courses.
func (s *Service) Delete(ctx context.Context, actor, kind, id string) error {
	t, ok := tables[kind]
	if !ok {
		return httpx.ErrNotFound
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM `+t.table+` WHERE id::text = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return audit.Log(ctx, tx, actor, "org_"+kind+"_deleted", kind, id, nil)
	})
}

// Placement is where a person is: their department and, for a student, batch.
type Placement struct {
	DepartmentID *string `json:"department_id"`
	BatchID      *string `json:"batch_id"`
}

// Place puts a person in a department and (a student) a batch; a batch
// brings its department. Joining a batch enrols them in its courses.
func (s *Service) Place(ctx context.Context, actor, userID string, in Placement) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var role string
		if err := tx.QueryRow(ctx, `SELECT role FROM auth.users WHERE id::text = $1 AND status <> 'deleted'`, userID).Scan(&role); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.ErrNotFound
			}
			return err
		}
		dept := in.DepartmentID
		if in.BatchID != nil && *in.BatchID != "" {
			if role != "student" {
				return httpx.Invalid(map[string]string{"batch_id": "only students are in batches"})
			}
			var d string
			if err := tx.QueryRow(ctx, `SELECT department_id::text FROM org.batches WHERE id::text = $1`, *in.BatchID).Scan(&d); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return httpx.Invalid(map[string]string{"batch_id": "no such batch"})
				}
				return err
			}
			dept = &d
		} else {
			in.BatchID = nil
		}
		if dept != nil && *dept == "" {
			dept = nil
		}
		if dept != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM org.departments WHERE id::text = $1)`, *dept).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return httpx.Invalid(map[string]string{"department_id": "no such department"})
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE auth.users SET department_id = $2::uuid, batch_id = $3::uuid, updated_at = now() WHERE id::text = $1`, userID, dept, in.BatchID); err != nil {
			return err
		}
		if in.BatchID != nil {
			if err := enrolBatch(ctx, tx, *in.BatchID, userID); err != nil {
				return err
			}
		}
		return audit.Log(ctx, tx, actor, "org_placed", "user", userID, in)
	})
}

// enrolBatch enrols a batch's students (or just userID) in the batch's
// courses: new enrolments are active; a student the teacher removed or
// refused stays out.
func enrolBatch(ctx context.Context, tx pgx.Tx, batchID, userID string) error {
	_, err := tx.Exec(ctx, `INSERT INTO content.enrolments (classroom_id, user_id, status, via_batch)
		SELECT cb.classroom_id, u.id, 'active', cb.batch_id
		FROM org.course_batches cb JOIN auth.users u ON u.batch_id = cb.batch_id
		WHERE cb.batch_id::text = $1 AND u.role = 'student' AND u.status = 'active' AND ($2 = '' OR u.id::text = $2)
		ON CONFLICT (classroom_id, user_id) DO UPDATE SET status = 'active', via_batch = EXCLUDED.via_batch
			WHERE content.enrolments.status = 'pending'`, batchID, userID)
	return err
}

// AddToBatch puts students in a batch by email, one per line or separated by
// commas; it says which weren't found or aren't students.
func (s *Service) AddToBatch(ctx context.Context, actor, batchID string, emails []string) (BatchAdd, error) {
	res := BatchAdd{Missing: []string{}}
	var dept string
	if err := s.pool.QueryRow(ctx, `SELECT department_id::text FROM org.batches WHERE id::text = $1`, batchID).Scan(&dept); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return res, httpx.ErrNotFound
		}
		return res, err
	}
	seen := map[string]bool{}
	for _, e := range emails {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" || seen[e] {
			continue
		}
		seen[e] = true
		var id, role string
		err := s.pool.QueryRow(ctx, `SELECT id::text, role FROM auth.users WHERE email = $1 AND status <> 'deleted'`, e).Scan(&id, &role)
		if errors.Is(err, pgx.ErrNoRows) || role != "student" {
			res.Missing = append(res.Missing, e)
			continue
		}
		if err != nil {
			return res, err
		}
		if err := s.Place(ctx, actor, id, Placement{DepartmentID: &dept, BatchID: &batchID}); err != nil {
			return res, err
		}
		res.Added++
	}
	return res, nil
}

// BatchAdd is what adding students to a batch did.
type BatchAdd struct {
	Added   int      `json:"added"`
	Missing []string `json:"missing"` // not found, or not students
}

// Member is a person in a batch or department.
type Member struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

// Members lists a batch's students.
func (s *Service) Members(ctx context.Context, batchID string) ([]Member, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text, name, email, role FROM auth.users WHERE batch_id::text = $1 AND status <> 'deleted' ORDER BY lower(name)`, batchID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Member, error) {
		var m Member
		return m, r.Scan(&m.ID, &m.Name, &m.Email, &m.Role)
	})
}

// BatchRef is a batch with where it sits, for choosing one.
type BatchRef struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	IntakeYear *int   `json:"intake_year"`
	Path       string `json:"path"` // University · Faculty · Department
	Students   int    `json:"students"`
}

const batchRefCols = `b.id::text, b.name, b.intake_year, coalesce(nullif(un.short_name, ''), un.name) || ' · ' || f.name || ' · ' || d.name,
	(SELECT count(*)::int FROM auth.users u WHERE u.batch_id = b.id AND u.status = 'active')`
const batchRefFrom = ` FROM org.batches b JOIN org.departments d ON d.id = b.department_id JOIN org.faculties f ON f.id = d.faculty_id JOIN org.universities un ON un.id = f.university_id`

func scanRef(r pgx.CollectableRow) (BatchRef, error) {
	var b BatchRef
	return b, r.Scan(&b.ID, &b.Name, &b.IntakeYear, &b.Path, &b.Students)
}

// Batches lists every batch, for a teacher linking one to a course.
func (s *Service) Batches(ctx context.Context) ([]BatchRef, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+batchRefCols+batchRefFrom+` ORDER BY lower(un.name), lower(f.name), lower(d.name), b.intake_year DESC NULLS LAST, lower(b.name)`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanRef)
}

func (s *Service) teaches(ctx context.Context, teacherID, classroomID string) error {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT content.teaches(id, $2) FROM content.classrooms WHERE id::text = $1`, classroomID, teacherID).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !ok) {
		return httpx.ErrNotFound
	}
	return err
}

// CourseBatches are the batches a course is taught to.
func (s *Service) CourseBatches(ctx context.Context, teacherID, classroomID string) ([]BatchRef, error) {
	if err := s.teaches(ctx, teacherID, classroomID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+batchRefCols+batchRefFrom+` JOIN org.course_batches cb ON cb.batch_id = b.id
		WHERE cb.classroom_id::text = $1 ORDER BY cb.linked_at`, classroomID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanRef)
}

// LinkBatch teaches a course to a batch, enrolling its students.
func (s *Service) LinkBatch(ctx context.Context, teacherID, classroomID, batchID string, link bool) error {
	if err := s.teaches(ctx, teacherID, classroomID); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if !link {
			// Unlinking keeps the students: they may have work here. The
			// teacher removes anyone who shouldn't stay.
			if _, err := tx.Exec(ctx, `DELETE FROM org.course_batches WHERE classroom_id::text = $1 AND batch_id::text = $2`, classroomID, batchID); err != nil {
				return err
			}
			return audit.Log(ctx, tx, teacherID, "course_batch_unlinked", "classroom", classroomID, map[string]string{"batch_id": batchID})
		}
		tag, err := tx.Exec(ctx, `INSERT INTO org.course_batches (classroom_id, batch_id, linked_by) SELECT $1::uuid, id, $3 FROM org.batches WHERE id::text = $2
			ON CONFLICT DO NOTHING`, classroomID, batchID, teacherID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM org.batches WHERE id::text = $1)`, batchID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return httpx.Invalid(map[string]string{"batch_id": "no such batch"})
			}
		}
		if err := enrolBatch(ctx, tx, batchID, ""); err != nil {
			return err
		}
		return audit.Log(ctx, tx, teacherID, "course_batch_linked", "classroom", classroomID, map[string]string{"batch_id": batchID})
	})
}

// Mine is where a person is, for their own account page.
type Mine struct {
	University string `json:"university"`
	Faculty    string `json:"faculty"`
	Department string `json:"department"`
	Batch      string `json:"batch"`
}

// Where says where a person is.
func (s *Service) Where(ctx context.Context, userID string) (Mine, error) {
	var m Mine
	err := s.pool.QueryRow(ctx, `SELECT coalesce(un.name, ''), coalesce(f.name, ''), coalesce(d.name, ''), coalesce(b.name, '')
		FROM auth.users u LEFT JOIN org.batches b ON b.id = u.batch_id LEFT JOIN org.departments d ON d.id = u.department_id
		LEFT JOIN org.faculties f ON f.id = d.faculty_id LEFT JOIN org.universities un ON un.id = f.university_id
		WHERE u.id = $1`, userID).Scan(&m.University, &m.Faculty, &m.Department, &m.Batch)
	return m, err
}

// PlacementOf is where a person is, as ids, for an admin changing it.
func (s *Service) PlacementOf(ctx context.Context, userID string) (Placement, error) {
	var p Placement
	err := s.pool.QueryRow(ctx, `SELECT department_id::text, batch_id::text FROM auth.users WHERE id::text = $1 AND status <> 'deleted'`, userID).Scan(&p.DepartmentID, &p.BatchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, httpx.ErrNotFound
	}
	return p, err
}
