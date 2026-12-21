package content

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/audit"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
	"github.com/nadun96/quizplatform/internal/platform/page"
	"github.com/nadun96/quizplatform/internal/settings"
)

var (
	errRejected       = httpx.NewError(http.StatusForbidden, "enrolment_rejected", "your enrolment in this classroom was declined")
	errNeedStudentNum = httpx.Invalid(map[string]string{"student_number": "this classroom requires your student ID"})
	errNumberTaken    = httpx.Invalid(map[string]string{"student_number": "this student ID is already used in this classroom"})
)

// ClassroomPreview is what a student sees on the join page before enrolling.
type ClassroomPreview struct {
	ClassroomID       string     `json:"classroom_id"`
	Name              string     `json:"name"`
	StudentIDRequired bool       `json:"student_id_required"`
	Enrolment         *Enrolment `json:"enrolment"`
}

func (s *Service) classroomByCode(ctx context.Context, code string) (Classroom, settings.Effective, error) {
	c, err := scanClassroom(s.pool.QueryRow(ctx, `SELECT `+classroomCols+propCols+` FROM content.classrooms c WHERE c.join_code=$1`,
		strings.ToUpper(strings.TrimSpace(code))))
	if err != nil {
		return c, settings.Effective{}, err
	}
	eff, err := s.effectiveFor(ctx, c)
	return c, eff, err
}

func (s *Service) effectiveFor(ctx context.Context, c Classroom) (settings.Effective, error) {
	base, err := s.settings.Base(ctx, c.TeacherID)
	if err != nil {
		return settings.Effective{}, err
	}
	return settings.Resolve(base, c.Settings), nil
}

func (s *Service) Preview(ctx context.Context, userID, code string) (ClassroomPreview, error) {
	c, eff, err := s.classroomByCode(ctx, code)
	if err != nil {
		return ClassroomPreview{}, err
	}
	if c.Archived {
		return ClassroomPreview{}, errArchived
	}
	p := ClassroomPreview{ClassroomID: c.ID, Name: c.Name, StudentIDRequired: eff.StudentIDRequired}
	if e, ok, err := s.GetEnrolment(ctx, c.ID, userID); err != nil {
		return p, err
	} else if ok {
		p.Enrolment = &e
	}
	return p, nil
}

// EnrolByCode enrols the user using a classroom join code, link or QR (FR-CLS-03).
func (s *Service) EnrolByCode(ctx context.Context, userID, code, studentNumber string) (Enrolment, error) {
	c, eff, err := s.classroomByCode(ctx, code)
	if err != nil {
		return Enrolment{}, err
	}
	return s.enrol(ctx, c, eff, userID, studentNumber)
}

// EnsureEnrolled implements BR-02 for session joins: an existing active
// enrolment passes; otherwise the student is enrolled automatically when the
// classroom allows it. The returned enrolment may still be "pending" when the
// classroom requires approval; callers must check Status.
func (s *Service) EnsureEnrolled(ctx context.Context, classroomID, userID, studentNumber string) (Enrolment, error) {
	c, err := scanClassroom(s.pool.QueryRow(ctx, `SELECT `+classroomCols+propCols+` FROM content.classrooms c WHERE c.id=$1`, classroomID))
	if err != nil {
		return Enrolment{}, err
	}
	eff, err := s.effectiveFor(ctx, c)
	if err != nil {
		return Enrolment{}, err
	}
	if e, ok, err := s.GetEnrolment(ctx, classroomID, userID); err != nil {
		return e, err
	} else if ok && e.Status == "active" && (e.StudentNumber != nil || !eff.StudentIDRequired) {
		return e, nil
	} else if (!ok || e.Status == "removed") && !eff.AutoEnrolOnJoin {
		return e, httpx.NewError(http.StatusForbidden, "not_enrolled", "you are not enrolled in this classroom")
	}
	return s.enrol(ctx, c, eff, userID, studentNumber)
}

func (s *Service) enrol(ctx context.Context, c Classroom, eff settings.Effective, userID, studentNumber string) (Enrolment, error) {
	if c.Archived {
		return Enrolment{}, errArchived
	}
	studentNumber = strings.TrimSpace(studentNumber)
	if len(studentNumber) > 64 {
		return Enrolment{}, httpx.Invalid(map[string]string{"student_number": "at most 64 characters"})
	}
	existing, ok, err := s.GetEnrolment(ctx, c.ID, userID)
	if err != nil {
		return existing, err
	}
	if ok && existing.Status == "rejected" {
		return existing, errRejected
	}
	if eff.StudentIDRequired && studentNumber == "" && (!ok || existing.StudentNumber == nil) {
		return existing, errNeedStudentNum
	}
	if !ok || existing.StudentNumber == nil {
		if err := s.checkID(ctx, c.ID, studentNumber); err != nil {
			return existing, err
		}
	}
	var num any
	if studentNumber != "" {
		num = studentNumber
	}
	status := "active"
	if eff.EnrolmentApproval {
		status = "pending"
	}
	var e Enrolment
	// Re-enrolling keeps an active status; the student number, once set, is
	// changed only by the teacher (it is attached to every answer, BR-03).
	err = s.pool.QueryRow(ctx, `INSERT INTO content.enrolments(classroom_id, user_id, student_number, status)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (classroom_id, user_id) DO UPDATE SET
			student_number = coalesce(content.enrolments.student_number, EXCLUDED.student_number),
			status = CASE WHEN content.enrolments.status IN ('active','pending') THEN content.enrolments.status ELSE EXCLUDED.status END
		RETURNING id, classroom_id, user_id, student_number, status, created_at`, c.ID, userID, num, status).
		Scan(&e.ID, &e.ClassroomID, &e.UserID, &e.StudentNumber, &e.Status, &e.CreatedAt)
	if isUnique(err, "enrolments_student_number_key") {
		return e, errNumberTaken
	}
	return e, err
}

const enrolmentCols = `id, classroom_id, user_id, student_number, status, created_at`

func scanEnrolment(r pgx.Row) (Enrolment, error) {
	var e Enrolment
	err := r.Scan(&e.ID, &e.ClassroomID, &e.UserID, &e.StudentNumber, &e.Status, &e.CreatedAt)
	return e, err
}

// GetEnrolment returns a student's enrolment in a classroom, if any.
func (s *Service) GetEnrolment(ctx context.Context, classroomID, userID string) (Enrolment, bool, error) {
	e, err := scanEnrolment(s.pool.QueryRow(ctx, `SELECT `+enrolmentCols+` FROM content.enrolments WHERE classroom_id=$1 AND user_id=$2`, classroomID, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return e, false, nil
	}
	return e, err == nil, err
}

// EnrolmentSorts are the orders of a classroom's student list (PL-FR-01).
var EnrolmentSorts = page.Sorts{"joined": "", "name": "", "number": "", "status": ""}

// ListEnrolmentsPage returns one page of a classroom's enrolments, searched by
// name, email or student ID and sorted (PL-FR-01 to PL-FR-03). Names live in
// the auth module, so the classroom's enrolments (bounded by its size) are
// filtered and sorted here and only the page is sent (ADR-25).
func (s *Service) ListEnrolmentsPage(ctx context.Context, teacherID, classroomID, status, category string, p page.Request) ([]Enrolment, int, error) {
	all, err := s.ListEnrolments(ctx, teacherID, classroomID, status)
	if err != nil {
		return nil, 0, err
	}
	list := all[:0]
	for _, e := range all {
		num := ""
		if e.StudentNumber != nil {
			num = *e.StudentNumber
		}
		if category != "" && !slices.Contains(e.Categories, category) {
			continue
		}
		if p.Matches(e.StudentName, e.StudentEmail, e.StudentUsername, num) {
			list = append(list, e)
		}
	}
	key := func(e Enrolment) string {
		switch p.Sort {
		case "name":
			return strings.ToLower(e.StudentName)
		case "number":
			if e.StudentNumber == nil {
				return "\uffff"
			}
			return strings.ToLower(*e.StudentNumber)
		case "status":
			return e.Status
		}
		return e.CreatedAt.Format(time.RFC3339Nano)
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := key(list[i]), key(list[j])
		if a == b {
			return list[i].ID < list[j].ID
		}
		return (a < b) != p.Desc
	})
	out, total := page.Slice(list, p)
	return out, total, nil
}

// ListEnrolments returns a classroom's enrolments with student names for its teacher.
func (s *Service) ListEnrolments(ctx context.Context, teacherID, classroomID, status string) ([]Enrolment, error) {
	if _, err := s.GetClassroom(ctx, teacherID, classroomID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+enrolmentCols+` FROM content.enrolments
		WHERE classroom_id=$1 AND ($2 = '' OR status=$2) ORDER BY created_at`, classroomID, status)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Enrolment, error) { return scanEnrolment(r) })
	if err != nil || len(list) == 0 {
		return list, err
	}
	ids := make([]string, len(list))
	for i, e := range list {
		ids[i] = e.UserID
	}
	users, err := s.users.UsersByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	cats, err := s.categoriesOf(ctx, classroomID)
	if err != nil {
		return nil, err
	}
	genders := map[string]string{}
	grows, err := s.pool.Query(ctx, `SELECT id::text, gender FROM auth.users WHERE id::text = ANY($1) AND gender IS NOT NULL`, ids)
	if err != nil {
		return nil, err
	}
	for grows.Next() {
		var id, g string
		if err := grows.Scan(&id, &g); err != nil {
			grows.Close()
			return nil, err
		}
		genders[id] = g
	}
	grows.Close()
	if err := grows.Err(); err != nil {
		return nil, err
	}
	_, re, err := s.idRule(ctx, classroomID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		u := users[list[i].UserID]
		list[i].StudentName, list[i].StudentEmail, list[i].StudentAvatar, list[i].StudentUsername = u.Name, u.Email, u.Avatar, u.Username
		list[i].Categories = cats[list[i].ID]
		list[i].Gender = genders[list[i].UserID]
		list[i].NumberBad = re != nil && list[i].StudentNumber != nil && !re.MatchString(*list[i].StudentNumber)
	}
	return list, nil
}

type EnrolmentUpdate struct {
	Status        *string `json:"status"`         // active (approve), rejected, removed
	StudentNumber *string `json:"student_number"` // teacher may correct it
	Gender        *string `json:"gender"`         // and the student's gender (D-162)
}

// UpdateEnrolment lets the teacher approve, reject or remove an enrolment
// and correct the student ID (FR-CLS-04).
func (s *Service) UpdateEnrolment(ctx context.Context, teacherID, enrolmentID string, in EnrolmentUpdate) (Enrolment, error) {
	if in.Status != nil {
		switch *in.Status {
		case "active", "rejected", "removed":
		default:
			return Enrolment{}, httpx.Invalid(map[string]string{"status": "must be active, rejected or removed"})
		}
	}
	var num any
	if in.StudentNumber != nil {
		if v := strings.TrimSpace(*in.StudentNumber); v != "" {
			num = v
			var classroom string
			if err := s.pool.QueryRow(ctx, `SELECT classroom_id::text FROM content.enrolments WHERE id = $1`, enrolmentID).Scan(&classroom); err == nil {
				if err := s.checkID(ctx, classroom, v); err != nil {
					return Enrolment{}, err
				}
			}
		}
	}
	var e Enrolment
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		e, err = scanEnrolment(tx.QueryRow(ctx, `UPDATE content.enrolments en SET
			status = coalesce($3, en.status),
			student_number = CASE WHEN $4 THEN $5 ELSE en.student_number END
			FROM content.classrooms c WHERE c.id=en.classroom_id AND en.id=$1 AND content.teaches(c.id, $2)
				AND ($3::text IS DISTINCT FROM 'removed' OR c.teacher_id=$2)
			RETURNING en.id, en.classroom_id, en.user_id, en.student_number, en.status, en.created_at`,
			enrolmentID, teacherID, in.Status, in.StudentNumber != nil, num))
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.ErrNotFound
		}
		if isUnique(err, "enrolments_student_number_key") {
			return errNumberTaken
		}
		if err != nil {
			return err
		}
		return audit.Log(ctx, tx, teacherID, "enrolment_updated", "enrolment", enrolmentID, in)
	})
	if err == nil && in.Gender != nil {
		err = s.users.SetGender(ctx, teacherID, e.UserID, *in.Gender)
	}
	return e, err
}

// DecidePending approves or turns away students waiting to join (D-161):
// those listed, or every one waiting when none are. It says how many changed.
func (s *Service) DecidePending(ctx context.Context, teacherID, classroomID, status string, ids []string) (int, error) {
	if status != "active" && status != "rejected" {
		return 0, httpx.Invalid(map[string]string{"status": "must be active or rejected"})
	}
	if len(ids) > 5000 {
		return 0, httpx.BadRequest("too many students at once")
	}
	if _, err := s.GetClassroom(ctx, teacherID, classroomID); err != nil {
		return 0, err
	}
	var n int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE content.enrolments SET status = $2
			WHERE classroom_id = $1 AND status = 'pending' AND (coalesce(cardinality($3::text[]), 0) = 0 OR id::text = ANY($3))`, classroomID, status, ids)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return audit.Log(ctx, tx, teacherID, "enrolments_decided", "classroom", classroomID, map[string]any{"status": status, "count": n})
	})
	return int(n), err
}

// StudentClassroom is a classroom as listed for an enrolled student.
type StudentClassroom struct {
	ClassroomID   string  `json:"classroom_id"`
	Name          string  `json:"name"`
	Status        string  `json:"status"`
	StudentNumber *string `json:"student_number"`
	Icon          string  `json:"icon"` // the icon's version; empty: none (D-167)
	// CanEditID: the teacher lets students set their own ID here (D-134).
	CanEditID bool `json:"can_edit_id"`
}

// MyClassrooms returns one page of a student's classrooms, by name.
func (s *Service) MyClassrooms(ctx context.Context, userID string, p page.Request) ([]StudentClassroom, int, error) {
	where := ` FROM content.enrolments e JOIN content.classrooms c ON c.id=e.classroom_id
		WHERE e.user_id=$1 AND e.status IN ('active','pending') AND c.archived_at IS NULL AND ($2 = '' OR c.name ILIKE $2)`
	args := []any{userID, p.Like()}
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*)`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `SELECT c.id, c.name, e.status, e.student_number, coalesce(c.icon_version, '')`+where+
		p.OrderBy(page.Sorts{"name": "lower(c.name)"}, "c.id")+p.Limit(), args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (StudentClassroom, error) {
		var sc StudentClassroom
		err := r.Scan(&sc.ClassroomID, &sc.Name, &sc.Status, &sc.StudentNumber, &sc.Icon)
		return sc, err
	})
	if err != nil {
		return nil, 0, err
	}
	for i := range list {
		if _, eff, err := s.classroomEffective(ctx, list[i].ClassroomID); err == nil {
			list[i].CanEditID = eff.StudentIDEditable
		}
	}
	return list, total, nil
}

func (s *Service) classroomEffective(ctx context.Context, classroomID string) (Classroom, settings.Effective, error) {
	c, err := scanClassroom(s.pool.QueryRow(ctx, `SELECT `+classroomCols+propCols+` FROM content.classrooms c WHERE c.id=$1`, classroomID))
	if err != nil {
		return c, settings.Effective{}, err
	}
	eff, err := s.effectiveFor(ctx, c)
	return c, eff, err
}

var errIDLocked = httpx.NewError(http.StatusForbidden, "student_id_locked", "your teacher sets student IDs in this classroom; ask them to change yours")

// SetMyStudentNumber lets a student set or change their own ID in a
// classroom whose teacher allows it (D-134). Quizzes already taken keep the
// ID they were taken with, as when a teacher changes it.
func (s *Service) SetMyStudentNumber(ctx context.Context, userID, classroomID, number string) (Enrolment, error) {
	c, eff, err := s.classroomEffective(ctx, classroomID)
	if err != nil {
		return Enrolment{}, err
	}
	if !eff.StudentIDEditable || c.Archived {
		return Enrolment{}, errIDLocked
	}
	number = strings.TrimSpace(number)
	switch {
	case len(number) > 64:
		return Enrolment{}, httpx.Invalid(map[string]string{"student_number": "at most 64 characters"})
	case number == "" && eff.StudentIDRequired:
		return Enrolment{}, errNeedStudentNum
	}
	if err := s.checkID(ctx, classroomID, number); err != nil {
		return Enrolment{}, err
	}
	var num any
	if number != "" {
		num = number
	}
	var e Enrolment
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		e, err = scanEnrolment(tx.QueryRow(ctx, `UPDATE content.enrolments SET student_number = $3
			WHERE classroom_id = $1 AND user_id = $2 AND status IN ('active','pending')
			RETURNING id, classroom_id, user_id, student_number, status, created_at`, classroomID, userID, num))
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.ErrNotFound
		}
		if isUnique(err, "enrolments_student_number_key") {
			return errNumberTaken
		}
		if err != nil {
			return err
		}
		return audit.Log(ctx, tx, userID, "student_number_changed", "enrolment", e.ID, map[string]any{"student_number": num})
	})
	return e, err
}

// TutoringClassroom is a classroom someone teaches or is actively enrolled
// in, for tutoring's calendars and feeds (D-84).
type TutoringClassroom struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"` // teacher or student
}

// TutoringClassrooms lists the classrooms, not archived, a user teaches or
// is actively enrolled in.
func (s *Service) TutoringClassrooms(ctx context.Context, userID string) ([]TutoringClassroom, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, 'teacher' FROM content.classrooms WHERE content.teaches(id, $1) AND archived_at IS NULL
		UNION ALL
		SELECT c.id, c.name, 'student' FROM content.enrolments e JOIN content.classrooms c ON c.id=e.classroom_id
		WHERE e.user_id=$1 AND e.status='active' AND c.archived_at IS NULL`, userID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (TutoringClassroom, error) {
		var c TutoringClassroom
		err := r.Scan(&c.ID, &c.Name, &c.Role)
		return c, err
	})
	if out == nil {
		out = []TutoringClassroom{}
	}
	return out, err
}

// ClassroomMembers returns a classroom's teacher and its actively enrolled
// students, for tutoring's reminders (D-84).
func (s *Service) ClassroomMembers(ctx context.Context, classroomID string) (string, []string, error) {
	var teacher string
	if err := s.pool.QueryRow(ctx, `SELECT teacher_id FROM content.classrooms WHERE id=$1`, classroomID).Scan(&teacher); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil, httpx.ErrNotFound
		}
		return "", nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT user_id::text FROM content.enrolments WHERE classroom_id=$1 AND status='active'`, classroomID)
	if err != nil {
		return "", nil, err
	}
	students, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return teacher, students, err
}

// ClassroomAccess says how a user may take part in a classroom's tutoring
// sessions (TS-FR-02, D-59): "teacher" for its teacher, "student" for an
// active enrolment. Joining may enrol the student, as joining a quiz does
// (BR-02); otherwise the error says why not.
func (s *Service) ClassroomAccess(ctx context.Context, classroomID, userID string) (Classroom, string, error) {
	c, err := scanClassroom(s.pool.QueryRow(ctx, `SELECT `+classroomCols+propCols+` FROM content.classrooms c WHERE c.id=$1`, classroomID))
	if err != nil {
		return c, "", err
	}
	if ok, err := s.Teaches(ctx, classroomID, userID); err != nil {
		return c, "", err
	} else if ok {
		return c, "teacher", nil
	}
	e, err := s.EnsureEnrolled(ctx, classroomID, userID, "")
	if err != nil {
		return c, "", err
	}
	if e.Status != "active" {
		return c, "", httpx.NewError(http.StatusForbidden, "enrolment_pending", "your teacher has not approved your enrolment yet")
	}
	return c, "student", nil
}
