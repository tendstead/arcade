package httpapi

import (
	"crypto/rand"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"

	"arcade/internal/access"
	"arcade/internal/domain"
)

func (s *Server) registerWebGames(mux *http.ServeMux) {
	for _, route := range []string{"GET /api/web-games/{id}/backups", "POST /api/web-games/{id}/backups", "GET /api/web-games/{id}/backups/{item}", "DELETE /api/web-games/{id}/backups/{item}"} {
		s.route(mux, route, s.backups)
	}
	for _, route := range []string{"GET /api/web-games", "POST /api/web-games", "PUT /api/web-games/{id}", "DELETE /api/web-games/{id}", "POST /api/web-games/{id}/play"} {
		s.route(mux, route, s.webGames)
	}
}

func (s *Server) webEnabled(r *http.Request) bool {
	st, err := s.Store.GetSettings(r.Context())
	return err == nil && st.WebGamesEnabled
}
func (s *Server) canPlay(p access.Principal, g domain.WebGame) bool {
	return (p.Role == "admin" || g.Published) && s.Access.CanPlay(p, g.Collections)
}
func (s *Server) webGames(w http.ResponseWriter, r *http.Request) {
	if !s.webEnabled(r) {
		http.NotFound(w, r)
		return
	}
	p := user(r)
	id := r.PathValue("id")
	entries, err := s.Store.WebGames(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	if r.Method == "GET" || r.Method == "HEAD" {
		out := []domain.WebGame{}
		for _, g := range entries {
			if !s.canPlay(p, g) {
				continue
			}
			if p.Role != "admin" {
				g.Collections = []string{}
			}
			if b, ok := s.WebBuilds.Find(g.BuildID); ok {
				g.ManualSaves = b.ManualSaves
				g.ServerBackups = b.SupportsBackups()
				g.AccountOrigins = b.AccountOrigins
			}
			out = append(out, g)
		}
		slices.SortFunc(out, func(a, b domain.WebGame) int { return strings.Compare(a.Title, b.Title) })
		writeJSON(w, 200, out)
		return
	}
	var prev domain.WebGame
	if id != "" {
		if len(entries) != 1 || !s.canPlay(p, entries[0]) {
			http.NotFound(w, r)
			return
		}
		prev = entries[0]
		if r.Method == "POST" {
			s.launch(w, r, prev)
			return
		}
		if r.Method == "DELETE" {
			if err = s.Store.PutWebGame(r.Context(), prev, true); err != nil {
				writeErr(w, err)
				return
			}
			w.WriteHeader(204)
			return
		}
	}
	var g domain.WebGame
	if !decode(w, r, &g) {
		return
	}
	// Only the read-only build manifest can declare game integration capabilities.
	g.ManualSaves = false
	g.ServerBackups = false
	g.AccountOrigins = false
	g.Title = domain.CleanTitle(g.Title)
	g.URL = strings.TrimSpace(g.URL)
	if g.Title == "" || len(g.Title) > 240 || (g.BuildID == "") == (g.URL == "") {
		problem(w, 400, "Choose one hosted build or an HTTPS link and enter a title.")
		return
	}
	g.CompatibilityNotes = strings.TrimSpace(g.CompatibilityNotes)
	g.SaveLimitations = strings.TrimSpace(g.SaveLimitations)
	switch g.LegacyRuntime {
	case "":
		g.CompatibilityNotes = ""
		g.SaveLimitations = ""
	case "dosbox", "ruffle":
		if g.BuildID == "" || len([]rune(g.CompatibilityNotes)) > 500 || len([]rune(g.SaveLimitations)) > 500 {
			problem(w, 400, "Use a hosted build and up to 500 characters per legacy note.")
			return
		}
	default:
		problem(w, 400, "Unknown legacy runtime.")
		return
	}
	if g.URL != "" {
		if err = domain.ValidateWebURL(g.URL); err != nil {
			writeErr(w, err)
			return
		}
	} else {
		b, ok := s.WebBuilds.Find(g.BuildID)
		if !ok || b.Origin == "" {
			problem(w, 400, "Configure a dedicated origin for this build.")
			return
		}
	}
	_, collections := s.Access.Snapshot()
	for _, cid := range g.Collections {
		if !slices.ContainsFunc(collections, func(c access.Collection) bool { return c.ID == cid }) {
			problem(w, 400, "Unknown collection")
			return
		}
	}
	if g.Collections == nil {
		g.Collections = []string{}
	}
	if g.Checks == nil {
		g.Checks = map[string]bool{}
	}
	status := 200
	if id == "" {
		g.ID = rand.Text()
		g.Published = false
		status = 201
	} else {
		if !prev.Updated.Equal(g.Updated) {
			problem(w, 409, "Entry changed. Refresh before editing.")
			return
		}
		g.ID = id
		before := prev
		before.Published = g.Published
		before.Updated = g.Updated
		if !reflect.DeepEqual(before, g) {
			g.Published = false
		}
	}
	g.Updated = time.Now().UTC()
	if err = s.Store.PutWebGame(r.Context(), g, false); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, status, g)
}

func (s *Server) launch(w http.ResponseWriter, r *http.Request, g domain.WebGame) {
	b, ok := s.WebBuilds.Find(g.BuildID)
	if !ok || b.Origin == "" {
		problem(w, 409, "Hosted build unavailable")
		return
	}
	manage := r.URL.Query().Get("manage") == "1"
	if manage && !b.ManualSaves {
		problem(w, 409, "This game has no save manager.")
		return
	}
	target := b.PlayerOrigin(user(r).ID)
	origin, err := url.Parse(target)
	if err != nil || strings.EqualFold(origin.Hostname(), (&url.URL{Host: r.Host}).Hostname()) {
		problem(w, 409, "Configure a separate hostname for this game.")
		return
	}
	code := s.play.issue(playGrant{manage: manage, origin: target, session: sessionKey(r), entry: g.ID, version: g.Updated, build: b.ID}, true)
	writeJSON(w, 200, map[string]string{"url": target + "/_arcade/start#" + code})
}
