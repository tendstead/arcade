// Package httpapi serves the catalog and read-only source downloads.
package httpapi

import (
	"arcade/internal/access"
	"arcade/internal/downloads"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"arcade/internal/domain"
	"arcade/internal/metadata"
	"arcade/internal/sources"
	"arcade/internal/store"
	"arcade/internal/webbuilds"
)

type Server struct {
	play              playSessions
	Transfers         *downloads.Manager
	reviews           map[string]*scanSession
	Access            *access.Directory
	writes, loginMu   sync.Mutex
	window            time.Time
	failures          int
	Store             store.Store
	Sources           *sources.Config // nil = default-deny for storage endpoints
	Metadata          *metadata.Queue
	SyntheticMetadata bool
	WebBuilds         *webbuilds.Config // nil = no local web builds
}

func New(s store.Store) *Server {
	var db *sql.DB
	if pg, ok := s.(*store.PostgresStore); ok {
		db = pg.DownloadDB()
	}
	return &Server{Store: s, Access: access.New(), Transfers: downloads.New(db)}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

func (s *Server) catalog() *http.ServeMux {
	mux := http.NewServeMux()
	s.registerWebGames(mux)
	s.route(mux, "GET /api/statistics", s.statistics)
	s.route(mux, "PUT /api/games/{id}/personal", s.personal)
	s.route(mux, "GET /api/downloads", s.history)
	s.route(mux, "PUT /api/downloads/limits", s.configureDownloads)

	s.route(mux, "GET /api/games", s.listGames)
	s.route(mux, "POST /api/games", s.createGame)
	s.route(mux, "GET /api/games/{id}", s.getGame)
	s.route(mux, "PUT /api/games/{id}", s.updateGame)
	s.route(mux, "DELETE /api/games/{id}", s.deleteGame)
	s.route(mux, "POST /api/games/{id}/distributions", s.addDistribution)
	s.route(mux, "PUT /api/distributions/{id}", s.updateDistribution)
	s.route(mux, "DELETE /api/distributions/{id}", s.deleteDistribution)
	s.route(mux, "POST /api/distributions/{id}/reports", s.addReport)
	s.route(mux, "GET /api/summary", s.summary)
	s.route(mux, "GET /api/inventory", s.inventory)
	s.route(mux, "GET /api/settings", s.getSettings)
	s.route(mux, "PUT /api/settings", s.updateSettings)
	s.registerSources(mux)
	s.registerMetadata(mux)
	s.registerDetails(mux)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, access.ErrConflict):
		problem(w, 409, err.Error())
	case errors.Is(err, domain.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	case errors.Is(err, domain.ErrInvalid):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
	}
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return false
	}
	return true
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) listGames(w http.ResponseWriter, r *http.Request) {
	games, err := s.Store.ListGames(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		writeErr(w, err)
		return
	}
	p := user(r)
	art, err := s.Store.ArtIndex(r.Context(), "")
	if err != nil {
		writeErr(w, err)
		return
	}
	visible := []domain.Game{}
	for _, g := range games {
		if p.CanSee(g.ID) {
			g.Artwork = art[g.ID]
			visible = append(visible, g)
		}
	}
	if err := s.decoratePersonal(r, visible); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, visible)
}

func (s *Server) createGame(w http.ResponseWriter, r *http.Request) {
	var g domain.Game
	if !decode(w, r, &g) {
		return
	}
	created, err := s.Store.CreateGame(r.Context(), g)
	if err != nil {
		writeErr(w, err)
		return
	}
	s.queueNewGame(r, created)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) getGame(w http.ResponseWriter, r *http.Request) {
	d, err := s.Store.GetGame(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	art, err := s.Store.ArtIndex(r.Context(), d.Game.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	d.Game.Artwork = art[d.Game.ID]
	games := []domain.Game{d.Game}
	if err := s.decoratePersonal(r, games); err != nil {
		writeErr(w, err)
		return
	}
	d.Game = games[0]
	progress, err := s.Store.GameProgress(r.Context(), user(r).ID, d.Game.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	for i := range d.Distributions {
		dist := &d.Distributions[i]
		dist.GuideRevision = dist.Revision()
		dist.Progress = map[string][]bool{}
		for _, v := range progress[dist.ID] {
			if method, ok := dist.Method(v.MethodID); ok && method.Revision() == v.Revision {
				dist.Progress[v.MethodID] = v.Done
			}
		}
	}
	if user(r).Role != "admin" {
		for i := range d.Distributions {
			d.Distributions[i].WebURL = ""
			d.Distributions[i].WebBuildID = ""
		}
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) updateGame(w http.ResponseWriter, r *http.Request) {
	var g domain.Game
	if !decode(w, r, &g) {
		return
	}
	g.ID = r.PathValue("id")
	current, err := s.Store.GetGame(r.Context(), g.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !g.UpdatedAt.Equal(current.Game.UpdatedAt) {
		problem(w, 409, "Game changed elsewhere. Review your draft before retrying.")
		return
	}
	if user(r).Role != "admin" {
		g.CoverURL = current.Game.CoverURL
		g.Rating = current.Game.Rating
		g.VoteCount = current.Game.VoteCount
	}
	metadata.Protect(current.Game, &g)
	updated, err := s.Store.UpdateGame(r.Context(), g)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteGame(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteGame(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	if s.Metadata != nil {
		s.Metadata.Forget(r.PathValue("id"))
	}
	s.Access.ForgetGame(r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) addDistribution(w http.ResponseWriter, r *http.Request) {
	var d domain.Distribution
	if !decode(w, r, &d) {
		return
	}
	if d.SourceID != "" {
		problem(w, 400, "Import linked files through a source")
		return
	}
	d.SizeBytes, d.PartialBytes, d.Availability = nil, nil, ""
	d.GameID = r.PathValue("id")
	created, err := s.Store.AddDistribution(r.Context(), d)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) updateDistribution(w http.ResponseWriter, r *http.Request) {
	var d domain.Distribution
	if !decode(w, r, &d) {
		return
	}
	d.ID = r.PathValue("id")
	old, err := s.Store.GetDistribution(r.Context(), d.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !d.UpdatedAt.Equal(old.UpdatedAt) {
		problem(w, 409, "Distribution changed elsewhere. Review your draft before retrying.")
		return
	}
	if d.SourceID != old.SourceID || d.RelPath != old.RelPath {
		problem(w, 403, "Cannot change storage binding")
		return
	}
	d.SizeBytes, d.PartialBytes, d.Availability = old.SizeBytes, old.PartialBytes, old.Availability
	d.Sample, d.ObservedMtime = old.Sample, old.ObservedMtime
	if old.SourceID != "" && (old.Kind == domain.KindDirectory) != (d.Kind == domain.KindDirectory) {
		problem(w, 403, "Cannot change physical type")
		return
	}
	if user(r).Role != "admin" {
		d.WebURL = old.WebURL
		d.WebBuildID = old.WebBuildID
		d.Kind = old.Kind
	}
	updated, err := s.Store.UpdateDistribution(r.Context(), d)
	if err != nil {
		writeErr(w, err)
		return
	}
	if user(r).Role != "admin" {
		updated.WebURL = ""
		updated.WebBuildID = ""
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteDistribution(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteDistribution(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) addReport(w http.ResponseWriter, r *http.Request) {
	var rep domain.Report
	if !decode(w, r, &rep) {
		return
	}
	rep.AuthorID = user(r).ID
	rep.DistributionID = r.PathValue("id")
	dist, err := s.Store.GetDistribution(r.Context(), rep.DistributionID)
	if err != nil {
		writeErr(w, err)
		return
	}
	method, ok := dist.Method(rep.MethodID)
	if !ok {
		problem(w, 409, "Installation method changed. Reopen this report.")
		return
	}
	rep.MethodID, rep.MethodName, rep.Version = method.ID, method.Name, dist.Version
	created, err := s.Store.AddReport(r.Context(), rep)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	var sm domain.Summary
	var err error
	if user(r).Role == "admin" {
		sm, err = s.Store.Summary(r.Context())
	} else {
		sm, err = s.visibleSummary(r)
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sm)
}

func (s *Server) inventory(w http.ResponseWriter, r *http.Request) {
	rows, err := s.visibleRows(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

// ParseSize accepts a human size like "1.2 GB" or plain bytes; used by tests/docs.
func ParseSize(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToUpper(s))
	mult := int64(1)
	for _, u := range []struct {
		suffix string
		mult   int64
	}{{"TB", 1 << 40}, {"GB", 1 << 30}, {"MB", 1 << 20}, {"KB", 1 << 10}} {
		if strings.HasSuffix(s, u.suffix) {
			mult = u.mult
			s = strings.TrimSpace(strings.TrimSuffix(s, u.suffix))
			break
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, err
	}
	return int64(f * float64(mult)), nil
}
