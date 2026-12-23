package httpapi

import (
	"context"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"arcade/internal/access"
	"arcade/internal/domain"
)

type identityKey struct{}

func user(r *http.Request) access.Principal {
	return r.Context().Value(identityKey{}).(access.Principal)
}

const cookieName = "arcade_session"

func sessionKey(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	return c.Value
}
func cookie(w http.ResponseWriter, r *http.Request, value string) {
	age := int(access.Lifetime.Seconds())
	if value == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: age})
}
func problem(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
func (s *Server) protect(next http.Handler) http.Handler {
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.Method != "GET" && r.Method != "HEAD" {
			if r.Header.Get("X-Arcade") != "1" {
				problem(w, 403, "missing request header")
				return
			}
			// Serialize catalog changes with the permission check and revision check.
			s.writes.Lock()
			defer s.writes.Unlock()
		}
		p, ok := s.Access.Resolve(sessionKey(r))
		if !ok {
			problem(w, 401, "sign in required")
			return
		}
		if id := r.Header.Get("X-Arcade-Account"); id != "" && id != p.ID {
			problem(w, 401, "account changed")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey{}, p)))
	}))
}
func (s *Server) Handler() http.Handler {
	private := s.catalog()
	private.HandleFunc("GET /api/access", s.accessList)
	private.HandleFunc("POST /api/accounts", s.account)
	private.HandleFunc("PUT /api/accounts/{id}", s.account)
	private.HandleFunc("POST /api/collections", s.collection)
	private.HandleFunc("PUT /api/collections/{id}", s.collection)
	private.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		s.Access.Logout(sessionKey(r))
		cookie(w, r, "")
		w.WriteHeader(204)
	})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var account *access.Account
		if p, ok := s.Access.Resolve(sessionKey(r)); ok {
			account = &p.Account
		}
		writeJSON(w, 200, map[string]any{"account": account, "demo": s.Access.Demo()})
	})
	mux.HandleFunc("POST /api/login", s.login)
	mux.Handle("/", s.protect(private))
	return http.NewCrossOriginProtection().Handler(mux)
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Header.Get("X-Arcade") != "1" {
		problem(w, 403, "missing request header")
		return
	}
	var input struct{ Username, Password string }
	if !decode(w, r, &input) {
		return
	}
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if time.Since(s.window) > time.Minute {
		s.window = time.Now()
		s.failures = 0
	}
	if s.failures >= 30 {
		w.Header().Set("Retry-After", "60")
		problem(w, 429, "Too many sign-in attempts. Try again in a minute.")
		return
	}
	a, key, ok := s.Access.Login(input.Username, input.Password)
	if !ok {
		s.failures++
		problem(w, 401, "Invalid username or password")
		return
	}
	s.Access.Logout(sessionKey(r))
	cookie(w, r, key)
	writeJSON(w, 200, map[string]any{"account": a, "demo": s.Access.Demo()})
}
func admin(w http.ResponseWriter, r *http.Request) bool {
	if user(r).Role == "admin" {
		return true
	}
	problem(w, 403, "administrator required")
	return false
}
func (s *Server) accessList(w http.ResponseWriter, r *http.Request) {
	if !admin(w, r) {
		return
	}
	a, c := s.Access.Snapshot()
	slices.SortFunc(a, func(x, y access.Account) int { return strings.Compare(x.Username, y.Username) })
	slices.SortFunc(c, func(x, y access.Collection) int { return strings.Compare(x.Name, y.Name) })
	writeJSON(w, 200, map[string]any{"accounts": a, "collections": c})
}
func (s *Server) account(w http.ResponseWriter, r *http.Request) {
	if !admin(w, r) {
		return
	}
	var input struct {
		access.Account
		Password string `json:"password"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.ID = r.PathValue("id")
	status := 200
	if input.ID == "" {
		status = 201
		input.Profile = access.DefaultProfile(domain.Settings{PreferredPlatforms: []string{"linux", "windows"}, DefaultPlatform: "linux"})
	}
	a, err := s.Access.PutAccount(r.Context(), user(r).ID, input.Account, input.Password)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, status, a)
}
func (s *Server) collection(w http.ResponseWriter, r *http.Request) {
	if !admin(w, r) {
		return
	}
	var c access.Collection
	if !decode(w, r, &c) {
		return
	}
	c.ID = r.PathValue("id")
	status := 200
	if c.ID == "" {
		status = 201
	}
	games, err := s.Store.ListGames(r.Context(), "")
	if err != nil {
		writeErr(w, err)
		return
	}
	known := map[string]bool{}
	for _, g := range games {
		known[g.ID] = true
	}
	for _, id := range c.GameIDs {
		if !known[id] {
			problem(w, 400, "unknown or duplicate game")
			return
		}
		delete(known, id)
	}
	saved, err := s.Access.PutCollection(r.Context(), user(r).ID, c)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, status, saved)
}

// Route policy is evaluated after ServeMux resolves path parameters. New
// endpoints are admin-only until granted an explicit capability.
func (s *Server) route(mux *http.ServeMux, pattern string, h http.HandlerFunc) {
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		p := user(r)
		if p.Role == "admin" {
			h(w, r)
			return
		}
		switch pattern {
		case "GET /api/web-games/{id}/backups", "POST /api/web-games/{id}/backups", "GET /api/web-games/{id}/backups/{item}", "DELETE /api/web-games/{id}/backups/{item}":
		case "GET /api/web-games", "POST /api/web-games/{id}/play", "GET /api/statistics", "GET /api/downloads", "GET /api/games", "GET /api/inventory", "GET /api/summary", "GET /api/settings", "PUT /api/settings":
		case "PUT /api/games/{id}/personal", "GET /api/games/{id}/artwork/{slot}", "GET /api/games/{id}", "PUT /api/games/{id}":
			if !p.CanSee(r.PathValue("id")) {
				writeErr(w, domain.ErrNotFound)
				return
			}
			if pattern == "PUT /api/games/{id}" && p.Role != "curator" {
				problem(w, 403, "curator required")
				return
			}
		case "GET /api/distributions/{id}/guide", "PUT /api/distributions/{id}/progress", "GET /api/distributions/{id}/download", "GET /api/distributions/{id}/browse", "GET /api/distributions/{id}/browse/download", "POST /api/distributions/{id}/reports", "PUT /api/distributions/{id}":
			d, err := s.Store.GetDistribution(r.Context(), r.PathValue("id"))
			if err != nil || !p.CanSee(d.GameID) {
				writeErr(w, domain.ErrNotFound)
				return
			}
			if r.Method == "PUT" && p.Role != "curator" && pattern != "PUT /api/distributions/{id}/progress" {
				problem(w, 403, "curator required")
				return
			}
		default:
			problem(w, 403, "administrator required")
			return
		}
		h(w, r)
	})
}

type personalSettings struct {
	WebAvailable bool   `json:"web_games_available,omitempty"`
	Revision     string `json:"updated_at"`
	domain.Settings
	Theme       string `json:"theme"`
	Language    string `json:"language"`
	DisplayName string `json:"display_name"`
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	p := user(r)
	st, err := s.Store.GetSettings(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	available := false
	if p.Role != "admin" {
		if st.WebGamesEnabled {
			entries, err := s.Store.WebGames(r.Context(), "")
			if err != nil {
				writeErr(w, err)
				return
			}
			for _, entry := range entries {
				if s.canPlay(p, entry) {
					available = true
					break
				}
			}
		}
		st = domain.Settings{}
	}
	st.PreferredPlatforms = p.Profile.PreferredPlatforms
	st.DefaultPlatform = p.Profile.DefaultPlatform
	st.ShowUntestedFirst = p.Profile.ShowUntestedFirst
	writeJSON(w, 200, personalSettings{available, p.Revision, st, p.Profile.Theme, p.Profile.Language, p.Profile.DisplayName})
}
func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	a := user(r).Account
	input := personalSettings{Theme: a.Profile.Theme, Language: a.Profile.Language, DisplayName: a.Profile.DisplayName}
	if !decode(w, r, &input) {
		return
	}
	if err := domain.ValidateSettings(&input.Settings); err != nil {
		writeErr(w, err)
		return
	}
	profile := access.DefaultProfile(input.Settings)
	profile.Theme = input.Theme
	profile.Language = input.Language
	profile.DisplayName = input.DisplayName
	if err := profile.Validate(); err != nil {
		writeErr(w, err)
		return
	}
	if a.Role != "admin" && (input.MetadataEnabled || input.MetadataProvider != "" || input.WebGamesEnabled) {
		problem(w, 403, "administrator required")
		return
	}
	if input.Revision != a.Revision {
		writeErr(w, access.ErrConflict)
		return
	}
	if a.Role == "admin" {
		if input.MetadataEnabled && input.MetadataProvider != "wikidata" && (s.Metadata == nil || !s.Metadata.HasIGDB()) {
			problem(w, 400, "IGDB is not configured")
			return
		}
		if _, err := s.Store.UpdateSettings(r.Context(), input.Settings); err != nil {
			writeErr(w, err)
			return
		}
	}
	if a.Role == "admin" && !input.WebGamesEnabled {
		s.play.clear()
	}
	a.Profile = profile
	saved, err := s.Access.PutAccount(r.Context(), a.ID, a, "")
	if err != nil {
		writeErr(w, err)
		return
	}
	input.PreferredPlatforms = saved.Profile.PreferredPlatforms
	input.Revision = saved.Revision
	writeJSON(w, 200, input)
}
func (s *Server) visibleRows(r *http.Request) ([]domain.InventoryRow, error) {
	rows, err := s.Store.Inventory(r.Context())
	if err != nil {
		return nil, err
	}
	p := user(r)
	if p.Role == "admin" {
		if err := s.sourceNames(r.Context(), rows); err != nil {
			return nil, err
		}
	}
	out := []domain.InventoryRow{}
	for _, row := range rows {
		if p.CanSee(row.GameID) {
			if p.Role != "admin" {
				row.WebURL = ""
				row.WebBuildID = ""
			}
			out = append(out, row)
		}
	}
	return out, nil
}
func (s *Server) visibleSummary(r *http.Request) (domain.Summary, error) {
	sm := domain.Summary{}
	games, err := s.Store.ListGames(r.Context(), "")
	if err != nil {
		return sm, err
	}
	p := user(r)
	for _, g := range games {
		if p.CanSee(g.ID) {
			sm.Games++
		}
	}
	rows, err := s.visibleRows(r)
	if err != nil {
		return sm, err
	}
	for _, row := range rows {
		sm.Distributions++
		sm.ReportCount += row.ReportCount
		if row.SizeBytes == nil {
			sm.UnknownSizeCount++
		} else {
			sm.KnownSizeBytes += *row.SizeBytes
		}
		if row.ReportCount == 0 {
			sm.UntestedCount++
		}
		if row.HasPlayable {
			sm.PlayableCount++
		}
	}
	return sm, nil
}

// Frontend gates artwork even when opened outside the catalog. Only a
// reference from a currently visible game grants access to a cover.
func (s *Server) Frontend(files http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := path.Clean("/" + r.URL.Path)
		switch {
		case name == "/" || name == "/index.html" || name == "/arcade.svg" || strings.HasPrefix(name, "/assets/"):
			files.ServeHTTP(w, r)
			return
		case strings.HasPrefix(name, "/art/"):
			w.Header().Set("Cache-Control", "private, no-store")
			p, ok := s.Access.Resolve(sessionKey(r))
			if ok && domain.ValidateCoverURL(name) == nil {
				ids, err := s.Store.CoverGames(r.Context(), name)
				if err != nil {
					writeErr(w, err)
					return
				}
				for _, id := range ids {
					if p.CanSee(id) {
						files.ServeHTTP(w, r)
						return
					}
				}
			}
		}
		http.NotFound(w, r)
	})
}
