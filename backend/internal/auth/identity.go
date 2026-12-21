package auth

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/audit"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// Who a person is, in four parts (D-201). Their name is for results and their
// teachers. Their username is theirs alone, and logs them in too. Their alias
// stands in for the name on leaderboards that don't show names. Their figure,
// an avatar picked from a list, goes with the alias, and stands in for a
// profile picture where they have none. A picture is never shown beside an
// alias: it would say who that is.

// Figures are the avatars to pick from.
var Figures = []string{
	"🦊", "🐼", "🐯", "🦁", "🐨", "🐸", "🐵", "🐰", "🐻", "🐮",
	"🐷", "🐔", "🐧", "🦉", "🦄", "🐝", "🦋", "🐢", "🐙", "🦀",
	"🐬", "🐳", "🐘", "🐺", "🐲", "🌵", "🌻", "🍄", "🍉", "🍍",
	"🥑", "🌙", "⭐", "🔥", "🌈", "🚀", "🤖", "👾", "👻", "🎧",
}

// Persona is what a person chose about how they appear.
type Persona struct {
	Username string `json:"username"`
	Alias    string `json:"alias"`
	Figure   string `json:"figure"`
	// Avatar is what User.Avatar is now: the picture's version, or "e:" and the figure.
	Avatar  string   `json:"avatar"`
	Figures []string `json:"figures"`
}

var usernameShape = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,28}[a-z0-9]$`)

// checkUsername returns what is wrong with a username, or "".
func checkUsername(u string) string {
	if !usernameShape.MatchString(u) {
		return "3 to 30 letters a-z, digits, dots, dashes or underscores, starting and ending with a letter or digit"
	}
	if strings.HasPrefix(u, "admin") || slices.Contains([]string{"support", "system", "root"}, u) {
		return "choose another username; this one is kept for the platform"
	}
	return ""
}

var errUsernameTaken = httpx.Invalid(map[string]string{"username": "someone already has this username"})

// CleanAlias keeps an alias to one line without invisible characters.
func CleanAlias(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u200b' || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// Persona returns a person's username, alias and figure.
func (s *Service) Persona(ctx context.Context, userID string) (Persona, error) {
	v := Persona{Figures: Figures}
	err := s.pool.QueryRow(ctx, `SELECT coalesce(username, ''), coalesce(alias, ''), coalesce(figure, ''), coalesce(avatar_version, 'e:' || figure, '')
		FROM auth.users WHERE id=$1`, userID).Scan(&v.Username, &v.Alias, &v.Figure, &v.Avatar)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, httpx.ErrNotFound
	}
	return v, err
}

// PersonaInput changes the parts that are given.
type PersonaInput struct {
	Username *string `json:"username"`
	Alias    *string `json:"alias"`
	Figure   *string `json:"figure"`
}

// SetPersona changes a person's username, alias or figure.
func (s *Service) SetPersona(ctx context.Context, u User, in PersonaInput) (Persona, error) {
	f := map[string]string{}
	if in.Username != nil {
		*in.Username = strings.ToLower(strings.TrimSpace(*in.Username))
		if now, err := s.Persona(ctx, u.ID); err != nil {
			return Persona{}, err
		} else if *in.Username == now.Username {
			in.Username = nil // one the platform gave may be longer than people may choose
		} else if msg := checkUsername(*in.Username); msg != "" {
			f["username"] = msg
		}
	}
	if in.Alias != nil {
		*in.Alias = CleanAlias(*in.Alias)
		if len([]rune(*in.Alias)) > 30 {
			f["alias"] = "at most 30 characters"
		} else if *in.Alias != "" && strings.EqualFold(*in.Alias, CleanAlias(u.Name)) {
			f["alias"] = "this is your name; an alias is for appearing without it"
		}
	}
	if in.Figure != nil && *in.Figure != "" && !slices.Contains(Figures, *in.Figure) {
		f["figure"] = "pick one of the avatars"
	}
	if len(f) > 0 {
		return Persona{}, httpx.Invalid(f)
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE auth.users SET username=coalesce($2, username),
			alias=CASE WHEN $3::text IS NULL THEN alias ELSE nullif($3, '') END,
			figure=CASE WHEN $4::text IS NULL THEN figure ELSE nullif($4, '') END, updated_at=$5 WHERE id=$1`,
			u.ID, in.Username, in.Alias, in.Figure, s.now()); err != nil {
			return err
		}
		if in.Username == nil {
			return nil
		}
		return audit.Log(ctx, tx, u.ID, "username_changed", "user", u.ID, map[string]string{"username": *in.Username})
	})
	if isUniqueViolation(err) {
		return Persona{}, errUsernameTaken
	}
	if err != nil {
		return Persona{}, err
	}
	s.dropUserCache(u.ID)
	return s.Persona(ctx, u.ID)
}

// emailOf is the email address of the account with a username, or "".
func (s *Service) emailOf(ctx context.Context, username string) (string, error) {
	var email string
	err := s.pool.QueryRow(ctx, `SELECT email FROM auth.users WHERE username=$1 AND status <> 'deleted'`, username).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return email, err
}

func (s *Service) identityRoutes(r chi.Router) {
	r.Method("GET", "/me/identity", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		u, ok := CurrentUser(r.Context())
		if !ok {
			return httpx.ErrUnauthorized
		}
		v, err := s.Persona(r.Context(), u.ID)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, v)
		return nil
	}))
	r.Method("PUT", "/me/identity", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		u, ok := CurrentUser(r.Context())
		if !ok {
			return httpx.ErrUnauthorized
		}
		var in PersonaInput
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		v, err := s.SetPersona(r.Context(), u, in)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, v)
		return nil
	}))
}
