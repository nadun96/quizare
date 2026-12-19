package content

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
	"github.com/nadun96/quizplatform/internal/platform/page"
	"github.com/nadun96/quizplatform/internal/platform/props"
)

// TeacherRoutes mounts teacher endpoints (teacher role enforced by caller).
func (s *Service) TeacherRoutes(r chi.Router) {
	r.Method("GET", "/classrooms", httpx.Handler(s.hListClassrooms))
	// The details in use, for the list's filters (D-128).
	r.Method("GET", "/classroom-facets", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		f, err := s.ClassroomFacets(r.Context(), uid(r), r.URL.Query().Get("archived") == "1")
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, f)
		return nil
	}))
	r.Method("POST", "/classrooms", httpx.Handler(s.hCreateClassroom))
	r.Method("GET", "/classrooms/{id}", httpx.Handler(s.hGetClassroom))
	r.Method("PATCH", "/classrooms/{id}", httpx.Handler(s.hUpdateClassroom))
	r.Method("DELETE", "/classrooms/{id}", httpx.Handler(s.hDeleteClassroom))
	r.Method("GET", "/classrooms/{id}/delete-preview", httpx.Handler(s.hDeletePreview("classroom")))
	r.Method("POST", "/classrooms/{id}/archive", httpx.Handler(s.hArchive(true)))
	r.Method("POST", "/classrooms/{id}/unarchive", httpx.Handler(s.hArchive(false)))
	r.Method("POST", "/classrooms/{id}/join-code", httpx.Handler(s.hRegenerateCode))
	r.Method("GET", "/classrooms/{id}/enrolments", httpx.Handler(s.hListEnrolments))
	r.Method("PATCH", "/enrolments/{id}", httpx.Handler(s.hUpdateEnrolment))
	r.Method("POST", "/classrooms/{id}/enrolments/pending", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			Status       string   `json:"status"`
			EnrolmentIDs []string `json:"enrolment_ids"`
		}
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		n, err := s.DecidePending(r.Context(), uid(r), chi.URLParam(r, "id"), in.Status, in.EnrolmentIDs)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]int{"changed": n})
		return nil
	}))
	r.Method("GET", "/classrooms/{id}/categories", httpx.Handler(s.hListCategories))
	r.Method("POST", "/classrooms/{id}/categories", httpx.Handler(s.hCreateCategory))
	r.Method("PATCH", "/categories/{id}", httpx.Handler(s.hUpdateCategory))
	r.Method("DELETE", "/categories/{id}", httpx.Handler(s.hDeleteCategory))
	r.Method("POST", "/categories/{id}/members", httpx.Handler(s.hAssignCategory))

	r.Method("GET", "/classrooms/{id}/modules", httpx.Handler(s.hListModules))
	r.Method("POST", "/classrooms/{id}/modules", httpx.Handler(s.hCreateModule))
	r.Method("PATCH", "/modules/{id}", httpx.Handler(s.hUpdateModule))
	r.Method("DELETE", "/modules/{id}", httpx.Handler(s.hDeleteModule))
	r.Method("GET", "/modules/{id}/delete-preview", httpx.Handler(s.hDeletePreview("module")))
	r.Method("GET", "/modules/{id}/topics", httpx.Handler(s.hListTopics))
	r.Method("POST", "/modules/{id}/topics", httpx.Handler(s.hCreateTopic))
	r.Method("GET", "/topics/{id}", httpx.Handler(s.hGetTopic))
	r.Method("PATCH", "/topics/{id}", httpx.Handler(s.hUpdateTopic))
	r.Method("DELETE", "/topics/{id}", httpx.Handler(s.hDeleteTopic))
	r.Method("GET", "/topics/{id}/delete-preview", httpx.Handler(s.hDeletePreview("topic")))
	s.teacherRoutesCo(r) // co-teachers (D-121)
	s.groupRoutes(r)     // the classroom's groups (D-158)
	s.studentIDRoutes(r) // a classroom's student ID pattern (D-162)
	s.randomGroupRoutes(r)
	s.groupSetRoutes(r)    // groups made for an assessment (D-187) // random groups, genders spread evenly (D-162)
	s.iconTeacherRoutes(r) // the classroom's icon (D-167)
}

// StudentRoutes mounts endpoints for any logged-in user (enrolment is by code).
func (s *Service) StudentRoutes(r chi.Router) {
	r.Method("GET", "/join/classrooms/{code}", httpx.Handler(s.hPreview))
	r.Method("POST", "/enrolments", httpx.Handler(s.hEnrol))
	r.Method("GET", "/my/classrooms", httpx.Handler(s.hMyClassrooms))
	s.myGroupRoutes(r) // choosing and naming groups (D-158)
	s.iconRoutes(r)    // classroom icons (D-167)
	// A student's own ID, where the teacher allows it (D-134).
	r.Method("PUT", "/my/classrooms/{id}/student-number", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			StudentNumber string `json:"student_number"`
		}
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		e, err := s.SetMyStudentNumber(r.Context(), uid(r), chi.URLParam(r, "id"), in.StudentNumber)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, e)
		return nil
	}))
}

func uid(r *http.Request) string { return auth.MustUser(r.Context()).ID }

func (s *Service) hListClassrooms(w http.ResponseWriter, r *http.Request) error {
	p := page.Parse(r, ClassroomSorts, "created", true)
	list, total, err := s.ListClassrooms(r.Context(), uid(r), r.URL.Query().Get("archived") == "1", props.FilterFrom(r.URL.Query()), p)
	if err != nil {
		return err
	}
	page.Write(w, "classrooms", list, total, p)
	return nil
}

func (s *Service) hCreateClassroom(w http.ResponseWriter, r *http.Request) error {
	var in ClassroomInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	c, err := s.CreateClassroom(r.Context(), uid(r), in)
	if err != nil {
		return err
	}
	httpx.JSON(w, 201, c)
	return nil
}

func (s *Service) hGetClassroom(w http.ResponseWriter, r *http.Request) error {
	c, err := s.GetClassroom(r.Context(), uid(r), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	httpx.JSON(w, 200, c)
	return nil
}

func (s *Service) hUpdateClassroom(w http.ResponseWriter, r *http.Request) error {
	var in ClassroomInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	c, err := s.UpdateClassroom(r.Context(), uid(r), chi.URLParam(r, "id"), in)
	if err != nil {
		return err
	}
	httpx.JSON(w, 200, c)
	return nil
}

func (s *Service) hDeleteClassroom(w http.ResponseWriter, r *http.Request) error {
	if err := s.DeleteNode(r.Context(), uid(r), "classroom", chi.URLParam(r, "id"), r.URL.Query().Get("confirm")); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s *Service) hArchive(archived bool) httpx.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		if err := s.SetArchived(r.Context(), uid(r), chi.URLParam(r, "id"), archived); err != nil {
			return err
		}
		w.WriteHeader(204)
		return nil
	}
}

func (s *Service) hRegenerateCode(w http.ResponseWriter, r *http.Request) error {
	code, err := s.RegenerateJoinCode(r.Context(), uid(r), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	httpx.JSON(w, 200, map[string]string{"join_code": code})
	return nil
}

func (s *Service) hListEnrolments(w http.ResponseWriter, r *http.Request) error {
	p := page.Parse(r, EnrolmentSorts, "joined", false)
	list, total, err := s.ListEnrolmentsPage(r.Context(), uid(r), chi.URLParam(r, "id"), r.URL.Query().Get("status"), r.URL.Query().Get("category"), p)
	if err != nil {
		return err
	}
	page.Write(w, "enrolments", list, total, p)
	return nil
}

func (s *Service) hUpdateEnrolment(w http.ResponseWriter, r *http.Request) error {
	var in EnrolmentUpdate
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	e, err := s.UpdateEnrolment(r.Context(), uid(r), chi.URLParam(r, "id"), in)
	if err != nil {
		return err
	}
	httpx.JSON(w, 200, e)
	return nil
}

func (s *Service) hListModules(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	if _, err := s.GetClassroom(r.Context(), uid(r), id); err != nil {
		return err
	}
	p := page.Parse(r, NodeSorts, "position", false)
	list, total, err := s.ListModules(r.Context(), uid(r), id, p)
	if err != nil {
		return err
	}
	page.Write(w, "modules", list, total, p)
	return nil
}

func (s *Service) hCreateModule(w http.ResponseWriter, r *http.Request) error {
	var in NodeInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	m, err := s.CreateModule(r.Context(), uid(r), chi.URLParam(r, "id"), in)
	if err != nil {
		return err
	}
	httpx.JSON(w, 201, m)
	return nil
}

func (s *Service) hUpdateModule(w http.ResponseWriter, r *http.Request) error {
	var in NodeInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if err := s.UpdateModule(r.Context(), uid(r), chi.URLParam(r, "id"), in); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s *Service) hDeleteModule(w http.ResponseWriter, r *http.Request) error {
	if err := s.DeleteNode(r.Context(), uid(r), "module", chi.URLParam(r, "id"), r.URL.Query().Get("confirm")); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s *Service) hListTopics(w http.ResponseWriter, r *http.Request) error {
	p := page.Parse(r, NodeSorts, "position", false)
	list, total, err := s.ListTopics(r.Context(), uid(r), chi.URLParam(r, "id"), p)
	if err != nil {
		return err
	}
	page.Write(w, "topics", list, total, p)
	return nil
}

func (s *Service) hCreateTopic(w http.ResponseWriter, r *http.Request) error {
	var in NodeInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	t, err := s.CreateTopic(r.Context(), uid(r), chi.URLParam(r, "id"), in)
	if err != nil {
		return err
	}
	httpx.JSON(w, 201, t)
	return nil
}

func (s *Service) hGetTopic(w http.ResponseWriter, r *http.Request) error {
	t, err := s.GetTopic(r.Context(), uid(r), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	httpx.JSON(w, 200, t)
	return nil
}

func (s *Service) hUpdateTopic(w http.ResponseWriter, r *http.Request) error {
	var in NodeInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if err := s.UpdateTopic(r.Context(), uid(r), chi.URLParam(r, "id"), in); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s *Service) hDeleteTopic(w http.ResponseWriter, r *http.Request) error {
	if err := s.DeleteNode(r.Context(), uid(r), "topic", chi.URLParam(r, "id"), r.URL.Query().Get("confirm")); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s *Service) hPreview(w http.ResponseWriter, r *http.Request) error {
	p, err := s.Preview(r.Context(), uid(r), chi.URLParam(r, "code"))
	if err != nil {
		return err
	}
	httpx.JSON(w, 200, p)
	return nil
}

func (s *Service) hEnrol(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		JoinCode      string `json:"join_code"`
		StudentNumber string `json:"student_number"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	e, err := s.EnrolByCode(r.Context(), uid(r), in.JoinCode, in.StudentNumber)
	if err != nil {
		return err
	}
	httpx.JSON(w, 200, e)
	return nil
}

func (s *Service) hMyClassrooms(w http.ResponseWriter, r *http.Request) error {
	p := page.Parse(r, page.Sorts{"name": ""}, "name", false)
	list, total, err := s.MyClassrooms(r.Context(), uid(r), p)
	if err != nil {
		return err
	}
	page.Write(w, "classrooms", list, total, p)
	return nil
}

func (s *Service) hListCategories(w http.ResponseWriter, r *http.Request) error {
	l, err := s.ListCategories(r.Context(), auth.MustUser(r.Context()).ID, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	httpx.JSON(w, 200, map[string]any{"categories": l})
	return nil
}

func (s *Service) hCreateCategory(w http.ResponseWriter, r *http.Request) error {
	var in CategoryInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	c, err := s.CreateCategory(r.Context(), auth.MustUser(r.Context()).ID, chi.URLParam(r, "id"), in)
	if err != nil {
		return err
	}
	httpx.JSON(w, 201, c)
	return nil
}

func (s *Service) hUpdateCategory(w http.ResponseWriter, r *http.Request) error {
	var in CategoryInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	c, err := s.UpdateCategory(r.Context(), auth.MustUser(r.Context()).ID, chi.URLParam(r, "id"), in)
	if err != nil {
		return err
	}
	httpx.JSON(w, 200, c)
	return nil
}

func (s *Service) hDeleteCategory(w http.ResponseWriter, r *http.Request) error {
	if err := s.DeleteCategory(r.Context(), auth.MustUser(r.Context()).ID, chi.URLParam(r, "id")); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s *Service) hAssignCategory(w http.ResponseWriter, r *http.Request) error {
	var in AssignInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	n, err := s.AssignCategory(r.Context(), auth.MustUser(r.Context()).ID, chi.URLParam(r, "id"), in)
	if err != nil {
		return err
	}
	httpx.JSON(w, 200, map[string]int{"affected": n})
	return nil
}

// hDeletePreview says what deleting a classroom, module or topic takes with
// it, and whether its name must be typed (D-92).
func (s *Service) hDeletePreview(level string) httpx.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		c, err := s.DeletePreview(r.Context(), uid(r), level, chi.URLParam(r, "id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, 200, c)
		return nil
	}
}
