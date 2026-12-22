// Package app is the composition root: it wires modules together and builds
// the HTTP router. Modules depend only on interfaces; this is the one place
// that knows every concrete type.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/nadun96/quizplatform/internal/admin"
	"github.com/nadun96/quizplatform/internal/analytics"
	"github.com/nadun96/quizplatform/internal/apidocs"
	"github.com/nadun96/quizplatform/internal/archive"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/content"
	"github.com/nadun96/quizplatform/internal/dashboard"
	"github.com/nadun96/quizplatform/internal/deck"
	"github.com/nadun96/quizplatform/internal/directory"
	"github.com/nadun96/quizplatform/internal/drive"
	"github.com/nadun96/quizplatform/internal/eval"
	"github.com/nadun96/quizplatform/internal/exam"
	"github.com/nadun96/quizplatform/internal/grading"
	"github.com/nadun96/quizplatform/internal/imageurl"
	"github.com/nadun96/quizplatform/internal/inbox"
	"github.com/nadun96/quizplatform/internal/insight"
	"github.com/nadun96/quizplatform/internal/live"
	"github.com/nadun96/quizplatform/internal/llm"
	"github.com/nadun96/quizplatform/internal/loadtest"
	"github.com/nadun96/quizplatform/internal/mail"
	"github.com/nadun96/quizplatform/internal/mailing"
	"github.com/nadun96/quizplatform/internal/media"
	"github.com/nadun96/quizplatform/internal/meet"
	"github.com/nadun96/quizplatform/internal/oidc"
	"github.com/nadun96/quizplatform/internal/org"
	"github.com/nadun96/quizplatform/internal/oversight"
	"github.com/nadun96/quizplatform/internal/platform/config"
	"github.com/nadun96/quizplatform/internal/platform/db"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
	"github.com/nadun96/quizplatform/internal/platform/jobs"
	"github.com/nadun96/quizplatform/internal/platform/page"
	"github.com/nadun96/quizplatform/internal/poll"
	"github.com/nadun96/quizplatform/internal/presentation"
	"github.com/nadun96/quizplatform/internal/progress"
	"github.com/nadun96/quizplatform/internal/quiz"
	"github.com/nadun96/quizplatform/internal/settings"
	"github.com/nadun96/quizplatform/internal/storage"
	"github.com/nadun96/quizplatform/internal/tutorial"
	"github.com/nadun96/quizplatform/internal/tutorlink"
	"github.com/nadun96/quizplatform/migrations"
)

type App struct {
	cfg     config.Config
	log     *slog.Logger
	pool    *pgxpool.Pool
	river   *river.Client[pgx.Tx]
	router  chi.Router
	ownPool bool

	Auth      *auth.Service
	Settings  *settings.Store
	Content   *content.Service
	Quiz      *quiz.Service
	Live      *live.Service
	Eval      *eval.Service
	LLM       *llm.Service
	Analytics *analytics.Service
	Insight   *insight.Service
	Grading   *grading.Service
	Deck      *deck.Service // slides in meetings and tutoring sessions (D-170)
	Org       *org.Service  // universities, faculties, departments, batches (D-171)
	Archive   *archive.Service
	LoadTest  *loadtest.Service // the admin's capacity test (D-125)
	Admin     *admin.Service
	Poll      *poll.Service
	Storage   *storage.Service
	Directory *directory.Service    // school sign-in (D-64)
	Meet      *meet.Service         // peer-to-peer meetings (D-69)
	OIDC      *oidc.Service         // sign-in with OpenID Connect providers (D-70)
	Drive     *drive.Service        // teachers' Google Drive (D-71)
	Tutorial  *tutorial.Service     // interactive tutorials (D-74)
	Slides    *presentation.Service // presentations (D-76)
	Tutor     *tutorlink.Service    // nil when tutoring is off
	Oversight *oversight.Service    // the admin's live activity (D-90)
	Progress  *progress.Service     // students' own XP, levels and badges (D-97)
	Dashboard *dashboard.Service    // each person's own overview (D-99)
	Mailing   *mailing.Service      // email to groups of accounts (D-102)
	Media     *media.Service        // pictures in rich text (D-113)
	Inbox     *inbox.Service        // announcements and messages (D-103)
}

// Options let tests swap infrastructure.
type Options struct {
	RunJobs bool        // false: insert-only River client
	Mailer  mail.Sender // nil: chosen from config
	// Checker validates resource URLs; nil uses the SSRF-safe public checker.
	Checker *imageurl.Checker
	// KEK is the 32-byte master key; New loads it from cfg.KEKFile.
	KEK []byte
	// Providers overrides the LLM adapters (tests point them at fakes).
	Providers map[string]llm.Provider
	// TutoringSecret is the key shared with the tutoring service; New loads
	// it from cfg.TutoringSecretFile.
	TutoringSecret []byte
	// HTTPClient talks to outside services: OpenID Connect providers. nil:
	// a default with a timeout (tests pass one that trusts their fakes).
	HTTPClient *http.Client
	// Google is where Google Drive is reached (D-71); zero means Google.
	Google drive.Endpoints
}

// New opens the database, applies migrations and builds the app.
func New(ctx context.Context, cfg config.Config, log *slog.Logger) (*App, error) {
	pool, err := db.OpenWait(ctx, cfg.DatabaseURL, cfg.DBMaxConns, cfg.DBWait)
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		pool.Close()
		return nil, err
	}
	if err := jobs.Migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	if cfg.KEKGenerate {
		created, err := llm.EnsureKEK(cfg.KEKFile)
		if err != nil {
			pool.Close()
			return nil, err
		}
		if created {
			log.Warn("generated a new master key; back it up, losing it means teachers must re-enter their API keys", "path", cfg.KEKFile)
		}
	}
	kek, err := llm.LoadKEK(cfg.KEKFile)
	if err != nil {
		pool.Close()
		return nil, err
	}
	var tutorSecret []byte
	if cfg.TutoringSecretFile != "" {
		if cfg.TutoringSecretGenerate {
			if _, err := llm.EnsureKEK(cfg.TutoringSecretFile); err != nil {
				pool.Close()
				return nil, fmt.Errorf("tutoring secret: %w", err)
			}
		}
		// Same file format and permission rules as the master key.
		if tutorSecret, err = llm.LoadKEK(cfg.TutoringSecretFile); err != nil {
			pool.Close()
			return nil, fmt.Errorf("tutoring secret: %w", err)
		}
	}
	a, err := Build(cfg, log, pool, Options{RunJobs: true, KEK: kek, TutoringSecret: tutorSecret})
	if err != nil {
		pool.Close()
		return nil, err
	}
	a.ownPool = true
	// The admin's sign-in limits (D-126).
	if err := a.Auth.LoadSignInLimits(ctx); err != nil {
		log.Error("sign-in limits", "err", err)
	}
	// A capacity test cut short by a stop or a crash leaves accounts behind (D-125).
	if err := a.LoadTest.Recover(ctx); err != nil {
		log.Error("capacity test: removing a cut-short test's accounts", "err", err)
	}
	return a, nil
}

// Build wires modules onto an existing pool.
func Build(cfg config.Config, log *slog.Logger, pool *pgxpool.Pool, opt Options) (*App, error) {
	a := &App{cfg: cfg, log: log, pool: pool}
	if err := httpx.TrustProxies(cfg.TrustedProxies); err != nil {
		return nil, err
	}

	mailer := opt.Mailer
	if mailer == nil {
		var err error
		if mailer, err = newMailer(cfg, log); err != nil {
			return nil, err
		}
	}
	checker := opt.Checker
	if checker == nil {
		checker = imageurl.NewChecker(false)
	}
	workers := river.NewWorkers()
	mailWorker := &mail.Worker{Sender: mailer}
	river.AddWorker(workers, mailWorker)
	quizWorker := &quiz.CheckResourcesWorker{}
	river.AddWorker(workers, quizWorker)
	evalWorker := &eval.EvaluateWorker{}
	river.AddWorker(workers, evalWorker)
	batchWorker := &eval.BatchWorker{}
	river.AddWorker(workers, batchWorker)
	llmWorker := &llm.Worker{}
	river.AddWorker(workers, llmWorker)
	llmTutorialWorker := &llm.TutorialWorker{}
	river.AddWorker(workers, llmTutorialWorker)
	llmPollWorker := &llm.PollWorker{}
	river.AddWorker(workers, llmPollWorker)
	analyticsWorker := &analytics.Worker{}
	river.AddWorker(workers, analyticsWorker)
	rollupWorker := &analytics.RollupWorker{}
	river.AddWorker(workers, rollupWorker)
	insightWorker := &insight.LoadWorker{}
	river.AddWorker(workers, insightWorker)

	var w *river.Workers
	if opt.RunJobs {
		w = workers
	}
	snapshotWorker := &storage.SnapshotWorker{}
	river.AddWorker(workers, snapshotWorker)
	directoryWorker := &directory.CheckWorker{}
	river.AddWorker(workers, directoryWorker)
	driveBackup, driveSync := &drive.BackupWorker{}, &drive.SyncWorker{}
	river.AddWorker(workers, driveBackup)
	river.AddWorker(workers, driveSync)
	groupSetsWorker := &content.SettleWorker{}
	river.AddWorker(workers, groupSetsWorker)
	var periodic []*river.PeriodicJob
	if opt.RunJobs {
		periodic = append(periodic, storage.Periodic())         // hourly storage figures (PL-FR-04)
		periodic = append(periodic, directory.Periodic())       // sign out accounts the directory disabled (D-64)
		periodic = append(periodic, drive.SyncPeriodic())       // classroom Drive files follow enrolments (D-71)
		periodic = append(periodic, analytics.RollupPeriodic()) // month-by-month trends (D-119)
		periodic = append(periodic, content.SettlePeriodic())   // groups' joining and voting deadlines (D-187)
		periodic = append(periodic, insight.Periodic())         // the analysis warehouse (D-120)
	}
	rc, err := jobs.NewClient(pool, w, log, periodic...)
	if err != nil {
		return nil, err
	}
	a.river = rc

	a.Auth = auth.NewService(pool, auth.NewHasher(cfg.Argon2Workers), rc, cfg.BaseURL)
	a.Settings = settings.NewStore(pool)
	a.Content = content.NewService(pool, a.Settings, a.Auth)
	a.Auth.SetRelations(a.Content)
	groupSetsWorker.Service = a.Content
	// Co-teacher invitations go out as email jobs (D-121).
	a.Content.SetMailer(func(ctx context.Context, tx pgx.Tx, m mail.Message) error {
		_, err := rc.InsertTx(ctx, tx, mail.Args{Message: m}, nil)
		return err
	}, cfg.BaseURL)
	a.Quiz = quiz.NewService(pool, a.Content, a.Settings, rc, checker)
	quizWorker.Service = a.Quiz
	a.Live = live.NewService(pool, a.Quiz, a.Content, a.Auth, cfg.BaseURL, log)
	a.Quiz.SetSessionGuard(a.Live.HasSessions) // BR-16: run quizzes are archived, not deleted
	a.Eval = eval.NewService(pool, a.Live, rc)
	evalWorker.Service, batchWorker.Service = a.Eval, a.Eval
	vault, err := llm.NewVault(opt.KEK)
	if err != nil {
		return nil, err
	}
	providers := opt.Providers
	if providers == nil {
		providers = llm.DefaultProviders()
	}
	a.LLM = llm.NewService(pool, vault, providers, rc, a.Live, a.Eval, log)
	a.Directory = directory.NewService(pool, vault, a.Auth, log)
	a.OIDC = oidc.NewService(pool, vault, a.Auth, cfg.BaseURL, opt.HTTPClient, log)
	if a.Meet, err = meet.NewService(pool, a.Content, a.Auth, cfg.BaseURL, meet.Options{STUN: cfg.MeetSTUN, TURNURLs: cfg.MeetTURNURLs, TURNSecretFile: cfg.MeetTURNSecretFile}, log); err != nil {
		return nil, err
	}
	directoryWorker.Service = a.Directory
	llmWorker.Service, llmTutorialWorker.Service, llmPollWorker.Service = a.LLM, a.LLM, a.LLM
	a.Eval.SetLLM(a.LLM)
	a.Analytics = analytics.NewService(pool, a.Live, a.Eval, a.Auth, rc)
	a.Analytics.SetProgress(a.Live)
	analyticsWorker.Service = a.Analytics
	rollupWorker.Service = a.Analytics
	a.Insight = insight.NewService(pool)
	a.Grading = grading.NewService(pool)
	a.Deck = deck.NewService(pool)
	a.Org = org.NewService(pool)
	a.Archive = archive.NewService(pool)
	a.Archive.OnDelete(archive.KindQuiz, a.Live.Forget)
	a.LoadTest = loadtest.NewService(pool, a.Auth, selfURL(cfg), cfg.BaseURL, log)
	insightWorker.Service = a.Insight
	a.Admin = admin.NewService(pool, a.Auth)
	a.Poll = poll.NewService(pool, a.Content, a.Auth, cfg.BaseURL, log)
	a.Archive.OnDelete(archive.KindPoll, a.Poll.Forget)
	a.Grading.SetTeamScores(func(ctx context.Context, id string) ([]grading.GroupScore, error) {
		list, err := a.Eval.CategoryScores(ctx, id)
		out := make([]grading.GroupScore, len(list))
		for i, x := range list {
			out[i] = grading.GroupScore{GroupID: x.CategoryID, Score: x.Score, Max: x.Max}
		}
		return out, err
	}, func(ctx context.Context, id string) ([]grading.GroupScore, error) {
		list, err := a.Poll.CategoryScores(ctx, id)
		out := make([]grading.GroupScore, len(list))
		for i, x := range list {
			out[i] = grading.GroupScore{GroupID: x.CategoryID, Score: x.Score, Max: x.Max}
		}
		return out, err
	})
	a.Poll.SetFeedback(a.LLM) // AI feedback on answers as they come in (D-182)
	a.LLM.SetPolls(a.Poll)
	a.Storage = storage.NewService(pool, a.Auth, log, cfg.BackupDir, cfg.NightlyBackupDir, opt.KEK)
	snapshotWorker.Service = a.Storage
	// Tutoring's reminders and notices go out as the platform's email jobs (D-84).
	tutorMail := func(ctx context.Context, msgs []mail.Message) error {
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			for _, m := range msgs {
				if _, err := rc.InsertTx(ctx, tx, mail.Args{Message: m}, nil); err != nil {
					return err
				}
			}
			return nil
		})
	}
	a.Tutor = tutorlink.New(opt.TutoringSecret, cfg.TutoringURL, a.Content, a.Auth, tutorMail)
	// Old quiz results (D-94): on demand, and every hour when a retention
	// period is set.
	a.Storage.AddArea(storage.Area{ID: "quiz_sessions", Label: "Quiz sessions that ended before the date, with their results", RetainDays: cfg.ResultsRetentionDays,
		Preview: func(ctx context.Context, before time.Time) (storage.Freed, error) {
			n, b, err := a.Live.PreviewOldSessions(ctx, before)
			return storage.Freed{Items: n, Bytes: b}, err
		},
		Run: func(ctx context.Context, _ string, before time.Time) (storage.Freed, error) {
			n, b, err := a.Live.DeleteOldSessions(ctx, before)
			return storage.Freed{Items: n, Bytes: b}, err
		}})
	a.Storage.AddArea(storage.Area{ID: "poll_files", Label: "Uploaded files of polls closed before the date",
		Preview: func(ctx context.Context, before time.Time) (storage.Freed, error) {
			n, b, err := a.Poll.PreviewOldFiles(ctx, before)
			return storage.Freed{Items: n, Bytes: b}, err
		},
		Run: func(ctx context.Context, _ string, before time.Time) (storage.Freed, error) {
			n, b, err := a.Poll.DeleteOldFiles(ctx, before)
			return storage.Freed{Items: n, Bytes: b}, err
		}})
	a.Analytics.SetPolls(a.Poll)
	a.Drive = drive.NewService(pool, vault, a.Auth, a.Content, a.Quiz, driveResults{a}, rc, cfg.BaseURL, opt.Google, opt.HTTPClient, log)
	driveBackup.Service, driveSync.Service = a.Drive, a.Drive
	a.Tutorial = tutorial.NewService(pool, a.Content, a.Quiz, a.Auth)
	a.Tutorial.SetResultAccess(a.Grading.ResultAccess) // what students see of their results (D-140)
	a.Eval.SetResultAccess(a.Grading.ResultAccess)
	// What a classmate sees of a piece of work in peer review (D-207).
	a.Grading.SetPeerWork("attempt", func(ctx context.Context, id string) ([]grading.PeerAnswer, error) {
		d, err := a.Live.MarkingData(ctx, id)
		if err != nil {
			return nil, err
		}
		out := make([]grading.PeerAnswer, 0, len(d.Items))
		for _, it := range d.Items {
			out = append(out, grading.PeerAnswer{QuestionID: it.Question.ID, Question: it.Question.StudentView(), Response: it.Response})
		}
		return out, nil
	})
	a.Grading.SetPeerWork("run", a.Tutorial.RunWork)
	a.Tutorial.SetLLM(a.LLM) // AI marking of written answers (D-75)
	a.LLM.SetTutorials(a.Tutorial)
	a.Slides = presentation.NewService(pool, a.Content, a.Auth, cfg.BaseURL)
	a.Slides.SetMarks(presentationMarks{a}) // time on slides against marks (D-78)
	// The admin's live activity: ending anything live, and pausing new
	// activities (D-90).
	a.Oversight = oversight.NewService(pool, map[string]oversight.Kind{
		oversight.KindSession:      {End: a.Live.ForceEnd},
		oversight.KindPoll:         {End: a.Poll.ForceClose},
		oversight.KindMeeting:      {End: a.Meet.ForceEnd, Online: a.Meet.Online},
		oversight.KindPresentation: {End: a.Slides.ForceEndLive, Online: a.Slides.Online},
	}, tutorMail)
	a.Progress = progress.NewService(pool)
	a.Dashboard = dashboard.NewService(pool)
	a.Dashboard.SetFinishedQuizzes(func(ctx context.Context, userID, classroomID string) ([]dashboard.FinishedQuiz, error) {
		list, err := a.Live.MyFinishedIn(ctx, userID, classroomID)
		if err != nil {
			return nil, err
		}
		out := make([]dashboard.FinishedQuiz, len(list))
		for i, x := range list {
			out[i] = dashboard.FinishedQuiz{AttemptID: x.AttemptID, Title: x.SessionTitle, State: x.State, Released: x.Released, At: x.SubmittedAt}
		}
		return out, nil
	})
	a.Dashboard.SetPeerOwed(func(ctx context.Context, userID, classroomID string) ([]dashboard.PeerOwed, error) {
		list, err := a.Grading.Owed(ctx, userID, classroomID)
		out := make([]dashboard.PeerOwed, len(list))
		for i, x := range list {
			out[i] = dashboard.PeerOwed{RoundID: x.RoundID, Title: x.Title, Classroom: x.Classroom, Left: x.Left, ClosesAt: x.ClosesAt}
		}
		return out, err
	})
	a.Mailing = mailing.NewService(pool, rc, cfg.BaseURL) // email to groups (D-102)
	// The mail server set in the console takes over from the config file (D-104).
	a.Mailing.SetServer(vault, mailer, mailing.ConfigInfo{Addr: cfg.SMTPAddr, From: cfg.SMTPFrom, User: cfg.SMTPUser})
	a.Mailing.SetRetrier(rc)
	mailWorker.Sender = a.Mailing.Sender()
	a.Media = media.NewService(pool)
	a.Storage.AddArea(storage.Area{ID: "images", Label: "Pictures uploaded before the date that no question, poll or tutorial uses",
		Preview: func(ctx context.Context, before time.Time) (storage.Freed, error) {
			n, b, err := a.Media.PreviewUnused(ctx, before)
			return storage.Freed{Items: n, Bytes: b}, err
		},
		Run: func(ctx context.Context, _ string, before time.Time) (storage.Freed, error) {
			n, b, err := a.Media.DeleteUnused(ctx, before)
			return storage.Freed{Items: n, Bytes: b}, err
		}})
	a.Inbox = inbox.NewService(pool, rc, cfg.BaseURL) // announcements and messages (D-103)
	a.Live.SetGate(a.Oversight.Check)
	a.Poll.SetGate(a.Oversight.Check)
	a.Poll.SetSlideConverter(a.Drive.SlidesToPDF) // students' PowerPoint through the teacher's Drive (D-165)
	a.Deck.SetSlideConverter(a.Drive.SlidesToPDF)
	a.Grading.SetSlideConverter(a.Drive.SlidesToPDF) // and in classroom group presentations (D-166)
	a.Meet.SetGate(a.Oversight.Check)
	a.Slides.SetGate(a.Oversight.Check)
	a.Tutor.SetPauses(a.Oversight.Paused)
	// How a teacher's new polls, meetings and tutoring sessions look (D-169).
	look := func(ctx context.Context, teacherID string) string {
		if e, err := a.Settings.Base(ctx, teacherID); err == nil && e.ActivityLook != "" {
			return e.ActivityLook
		}
		return "cartoon"
	}
	a.Poll.SetLookDefault(look)
	a.Meet.SetLookDefault(look)
	a.Tutor.SetLookDefault(look)
	a.Eval.SetResultsHook(a.Analytics.OnResults)
	a.Live.SetHooks(live.Hooks{
		AttemptFinished: a.Eval.OnAttemptFinished,
		AttemptReopened: a.Eval.OnAttemptReopened,
		SessionEnded: func(ctx context.Context, tx pgx.Tx, sessionID string) error {
			if err := a.Eval.OnSessionEnded(ctx, tx, sessionID); err != nil {
				return err
			}
			if err := a.Analytics.OnResults(ctx, tx, sessionID); err != nil { // completion and invalidation rates change at the end
				return err
			}
			return a.Drive.OnSessionEnded(ctx, tx, sessionID) // save results to Drive, if the teacher asked (D-71)
		},
	})

	r := chi.NewRouter()
	r.Use(httpx.Recover, httpx.SecurityHeaders)
	r.Get("/healthz", a.health)
	// Search engines (D-114).
	r.Get("/robots.txt", httpx.Robots(cfg.BaseURL, cfg.SearchIndex))
	r.Get("/sitemap.xml", httpx.Sitemap(cfg.BaseURL, cfg.SearchIndex, time.Now()))
	r.Route("/api", func(api chi.Router) {
		api.Use(httpx.SameOrigin(cfg.BaseURL), a.Auth.Middleware)
		api.Route("/auth", func(r chi.Router) {
			a.Auth.Routes(r)
			a.OIDC.Routes(r) // sign-in with providers (D-70)
		})
		api.Route("/public", a.Analytics.PublicRoutes)
		a.Media.PublicRoutes(api) // pictures in rich text, by id (D-113)
		// Polls: anyone with the code; the poll decides whether login is needed (D-40).
		api.Route("/polls", a.Poll.PublicRoutes)
		if cfg.APIDocs {
			// The API reference is for admins only (D-100).
			api.With(auth.RequireRole(auth.RoleAdmin)).Route("/docs", apidocs.Routes)
		}
		api.Route("/admin", func(ad chi.Router) {
			// Admins and managers; each route checks its own feature (PL-NFR-06, D-56).
			ad.Use(auth.RequireStaff)
			a.Auth.AdminRoutes(ad)
			ad.With(a.Auth.RequireFeature(auth.FeatSettings)).Route("/settings", a.Settings.AdminRoutes)
			a.Admin.AdminRoutes(ad)
			a.Storage.AdminRoutes(ad, a.Auth)
			a.Directory.AdminRoutes(ad)
			a.OIDC.AdminRoutes(ad)
			a.Drive.AdminRoutes(ad)
			a.Meet.AdminRoutes(ad, a.Auth)
			a.Oversight.AdminRoutes(ad, a.Auth)
			a.Content.OverseeRoutes(ad, a.Auth) // every classroom (D-101)
			a.Mailing.AdminRoutes(ad, a.Auth)
			a.LLM.LocalAdminRoutes(ad, a.Auth)  // the school's Ollama server (D-115)
			a.LoadTest.AdminRoutes(ad)          // the capacity test (D-125)
			ad.Route("/org", a.Org.AdminRoutes) // the institution (D-171)
		})
		api.Route("/teacher", func(t chi.Router) {
			t.Use(auth.RequireRole(auth.RoleTeacher))
			t.Route("/settings", a.Settings.TeacherRoutes)
			a.Content.TeacherRoutes(t)
			a.Quiz.TeacherRoutes(t)
			a.Live.TeacherRoutes(t)
			a.Eval.TeacherRoutes(t)
			a.LLM.TeacherRoutes(t)
			a.LLM.LocalTeacherRoutes(t)
			a.Analytics.TeacherRoutes(t)
			a.Analytics.TrendRoutes(t) // long-term trends (D-119)
			a.Org.TeacherRoutes(t)     // batches taught a course (D-171)
			a.Grading.TeacherRoutes(t) // gradebook, weights and attendance (D-122)
			a.Archive.TeacherRoutes(t) // finished activities (D-149)
			a.Poll.TeacherRoutes(t)
			exam.NewService(a.Poll, a.Quiz).TeacherRoutes(t) // a poll as an exam (D-181)
			a.Meet.TeacherRoutes(t)
			a.Drive.TeacherRoutes(t)
			a.Tutorial.TeacherRoutes(t)
			a.Slides.TeacherRoutes(t)
			a.Inbox.TeacherRoutes(t)
			a.Media.TeacherRoutes(t)
			// A classroom's results: each student's best mark on each quiz (D-87, TS-FR-82).
			t.Method("GET", "/classrooms/{id}/results", httpx.Handler(a.classroomResults))
		})
		api.Group(func(s chi.Router) {
			s.Use(auth.RequireRole())
			a.Content.StudentRoutes(s)
			a.Admin.UserRoutes(s)
			a.Progress.StudentRoutes(s)
			a.Dashboard.Routes(s)
			a.Analytics.MyTrendRoutes(s)
			a.Insight.Routes(s) // multi-dimensional analysis, teachers and admins (D-120)
			a.Inbox.Routes(s)
			s.Route("/tutoring", tutorlink.UserRoutes(a.Tutor))
			a.Meet.UserRoutes(s)
			a.Drive.UserRoutes(s)
			a.Grading.StudentRoutes(s) // offline assignments (D-159)
			a.Deck.Routes(s)           // slides in meetings and tutoring (D-170)
			a.Org.UserRoutes(s)        // one's university, department and batch (D-171)
			a.Poll.UserRoutes(s)       // a lecture presentation's polls (D-176)
		})
		api.Group(func(s chi.Router) {
			s.Use(auth.RequireRole(auth.RoleStudent))
			a.Live.StudentRoutes(s)
			a.Tutorial.StudentRoutes(s)
			a.Slides.StudentRoutes(s)
			a.Eval.StudentRoutes(s)
		})
	})
	// WebSockets: the upgrade checks Origin itself; no CSRF header is possible.
	r.Route("/ws", func(ws chi.Router) {
		ws.Use(a.Auth.Middleware)
		a.Live.WSRoutes(ws)
		a.Poll.WSRoutes(ws)
		a.Meet.WSRoutes(ws)
		a.Slides.WSRoutes(ws) // presenting live (D-77)
	})
	// The tutoring service's calls (D-59); not under /api, so not public.
	r.Route("/internal/tutoring", tutorlink.InternalRoutes(a.Tutor))
	r.Route("/beacon", func(b chi.Router) {
		b.Use(a.Auth.Middleware)
		a.Live.BeaconRoutes(b)
	})
	if cfg.StaticDir != "" {
		robots := "index, follow"
		if !cfg.SearchIndex {
			robots = "noindex, nofollow"
		}
		r.NotFound(httpx.SPA(cfg.StaticDir, "__SITE_URL__", strings.TrimRight(cfg.BaseURL, "/"), "__ROBOTS__", robots).ServeHTTP)
	}
	a.router = r
	return a, nil
}

// selfURL is where the capacity test reaches this server directly, past
// the proxy: its listening address on loopback (D-125).
func selfURL(cfg config.Config) string {
	host, port, err := net.SplitHostPort(cfg.ListenAddr)
	if err != nil || port == "" {
		return strings.TrimRight(cfg.BaseURL, "/")
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func newMailer(cfg config.Config, log *slog.Logger) (mail.Sender, error) {
	if cfg.SMTPAddr == "" {
		return mail.LogSender{Log: log}, nil
	}
	s := mail.SMTPSender{Addr: cfg.SMTPAddr, From: cfg.SMTPFrom, Username: cfg.SMTPUser}
	if cfg.SMTPPasswordFile != "" {
		b, err := os.ReadFile(cfg.SMTPPasswordFile)
		if err != nil {
			return nil, err
		}
		s.Password = strings.TrimSpace(string(b))
	}
	return s, nil
}

func (a *App) Handler() http.Handler { return a.router }

// Start runs background workers and the live-session ticker.
func (a *App) Start(ctx context.Context) error {
	go a.Live.Run(ctx)
	go a.Poll.Run(ctx)
	if err := a.Storage.Recover(ctx); err != nil {
		return err
	}
	return a.river.Start(ctx)
}

func (a *App) Close() {
	a.Storage.Wait() // let a running backup finish its file
	_ = a.river.Stop(context.Background())
	if a.ownPool {
		a.pool.Close()
	}
}

func (a *App) health(w http.ResponseWriter, r *http.Request) {
	if err := a.pool.Ping(r.Context()); err != nil {
		httpx.JSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db_unavailable"})
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// presentationMarks finds a topic's quizzes and tutorials, and students'
// scores on them, for presentations (D-78).
type presentationMarks struct{ a *App }

func (m presentationMarks) Linkable(ctx context.Context, teacherID, topicID string) ([]presentation.Linkable, error) {
	var out []presentation.Linkable
	for pg := 1; ; pg++ {
		qs, total, err := m.a.Quiz.ListQuizzes(ctx, teacherID, topicID, "", page.Request{Page: pg, Size: page.MaxSize})
		if err != nil {
			return nil, err
		}
		for _, q := range qs {
			out = append(out, presentation.Linkable{Kind: "quiz", ID: q.ID, Title: q.Title})
		}
		if pg*page.MaxSize >= total {
			break
		}
	}
	ts, err := m.a.Tutorial.List(ctx, teacherID, topicID)
	if err != nil {
		return nil, err
	}
	for _, t := range ts {
		out = append(out, presentation.Linkable{Kind: "tutorial", ID: t.ID, Title: t.Title})
	}
	return out, nil
}

func (m presentationMarks) Scores(ctx context.Context, quizIDs, tutorialIDs []string) (map[string][2]float64, error) {
	out, err := m.a.Eval.QuizScores(ctx, quizIDs)
	if err != nil {
		return nil, err
	}
	ts, err := m.a.Tutorial.Scores(ctx, tutorialIDs)
	if err != nil {
		return nil, err
	}
	for user, v := range ts {
		w := out[user]
		out[user] = [2]float64{w[0] + v[0], w[1] + v[1]}
	}
	return out, nil
}

// driveResults gives the Drive integration results to save (D-71).
type driveResults struct{ a *App }

func (d driveResults) SessionCSV(ctx context.Context, teacherID, sessionID string) (string, []byte, error) {
	info, err := d.a.Live.SessionInfo(ctx, teacherID, sessionID)
	if err != nil {
		return "", nil, err
	}
	data, err := d.a.Analytics.ExportSessionCSV(ctx, teacherID, sessionID)
	if err != nil {
		return "", nil, err
	}
	name := info.QuizTitle
	if info.Title != "" && info.Title != info.QuizTitle {
		name += " – " + info.Title
	}
	return fmt.Sprintf("%s (%s)", name, info.CreatedAt.Format("2 Jan 2006 15:04")), data, nil
}

func (d driveResults) PresentationCSV(ctx context.Context, teacherID, id string) (string, []byte, error) {
	return d.a.Slides.CSV(ctx, teacherID, id)
}

func (d driveResults) PollCSV(ctx context.Context, teacherID, pollID string) (string, []byte, error) {
	return d.a.Poll.ExportCSV(ctx, teacherID, pollID)
}

func (d driveResults) SessionTeacher(ctx context.Context, sessionID string) (string, error) {
	info, err := d.a.Live.SessionInfo(ctx, "", sessionID)
	return info.TeacherID, err
}

// ClassroomStudentResult is one active student's row in a classroom's results.
type ClassroomStudentResult struct {
	UserID        string             `json:"user_id"`
	Name          string             `json:"name"`
	StudentNumber *string            `json:"student_number,omitempty"`
	Scores        map[string]float64 `json:"scores"`            // quiz id → best %
	Average       *float64           `json:"average,omitempty"` // of the quizzes they took
}

// classroomResults is GET /api/teacher/classrooms/{id}/results (D-87,
// TS-FR-82): the roster from content (which checks the classroom is the
// teacher's) with the marks from eval. Attendance comes from the tutoring
// service; the page sets it beside these.
func (a *App) classroomResults(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	roster, err := a.Content.ListEnrolments(r.Context(), auth.MustUser(r.Context()).ID, id, "active")
	if err != nil {
		return err
	}
	quizzes, best, err := a.Eval.ClassroomScores(r.Context(), id)
	if err != nil {
		return err
	}
	students := []ClassroomStudentResult{}
	for _, e := range roster {
		row := ClassroomStudentResult{UserID: e.UserID, Name: e.StudentName, StudentNumber: e.StudentNumber, Scores: best[e.UserID]}
		if row.Scores == nil {
			row.Scores = map[string]float64{}
		}
		if n := len(row.Scores); n > 0 {
			var sum float64
			for _, v := range row.Scores {
				sum += v
			}
			avg := math.Round(sum/float64(n)*10) / 10
			row.Average = &avg
		}
		students = append(students, row)
	}
	sort.Slice(students, func(i, j int) bool { return strings.ToLower(students[i].Name) < strings.ToLower(students[j].Name) })
	httpx.JSON(w, http.StatusOK, map[string]any{"quizzes": quizzes, "students": students})
	return nil
}
