package httpapi

import (
	"net/http"
	"strings"

	"arcade/internal/domain"
	"arcade/internal/metadata"
)

// Server.Metadata is the Wikidata client (nil = lookup unavailable).
// Server.WebBuilds is operator config (nil = no local builds).
func (s *Server) registerMetadata(mux *http.ServeMux) {
	mux.Handle("GET /api/web-builds", s.WebGamesHandler(http.HandlerFunc(s.listWebBuilds)))
	s.route(mux, "POST /api/games/{id}/metadata/lookup", s.metadataLookup)
	s.route(mux, "POST /api/games/{id}/metadata/apply", s.metadataApply)
}

// Gate both the catalog and the separate static origin on each request.
// Keep private builds unavailable to members until per-entry grants exist.
func (s *Server) WebGamesHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		settings, err := s.Store.GetSettings(r.Context())
		p, ok := s.Access.Resolve(sessionKey(r))
		if err != nil || !settings.WebGamesEnabled || !ok || p.Role != "admin" {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) listWebBuilds(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.WebBuilds.Public())
}

func (s *Server) metadataGate(w http.ResponseWriter, r *http.Request) (domain.Settings, bool) {
	st, err := s.Store.GetSettings(r.Context())
	if err != nil {
		writeErr(w, err)
		return st, false
	}
	if !st.MetadataEnabled {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "metadata lookup is off — enable it in Settings first (offline by default)"})
		return st, false
	}
	return st, true
}

func (s *Server) metadataLookup(w http.ResponseWriter, r *http.Request) {
	st, ok := s.metadataGate(w, r)
	if !ok {
		return
	}
	if st.MetadataProvider != "wikidata" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "no network provider is configured"})
		return
	}
	if s.Metadata == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "metadata provider is not configured on this server"})
		return
	}
	var req struct {
		Query string `json:"query"`
	}
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Query) == "" {
		// Default to the game's own title; still only the query is sent.
		d, err := s.Store.GetGame(r.Context(), r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		req.Query = d.Game.Title
	}
	hits, err := s.Metadata.Search(r.Context(), req.Query)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	// Lightweight matches only: no sequential per-result enrichment.
	// Detailed data is fetched only for the single confirmed match (batch 5
	// queue work); here the search preview is returned as-is.
	writeJSON(w, http.StatusOK, hits)
}

type applyRequest struct {
	Candidate metadata.Candidate `json:"candidate"`
}

// metadataApply confirms one match and fills only missing values on the
// game. Existing (manual) values are never overwritten; no field selection.
func (s *Server) metadataApply(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.metadataGate(w, r); !ok {
		return
	}
	var req applyRequest
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Candidate.Title) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "candidate needs a title"})
		return
	}
	d, err := s.Store.GetGame(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	g := d.Game
	if g.Year == nil {
		g.Year = req.Candidate.Year
	}
	if g.Developer == "" {
		g.Developer = req.Candidate.Developer
	}
	if g.Publisher == "" {
		g.Publisher = req.Candidate.Publisher
	}
	if g.Genre == "" {
		g.Genre = req.Candidate.Genre
	}
	if g.Description == "" {
		g.Description = req.Candidate.Description
	}
	if len(g.Tags) == 0 {
		g.Tags = req.Candidate.Tags
	}
	if g.CoverURL == "" && req.Candidate.CoverURL != "" {
		if err := domain.ValidateCoverURL(req.Candidate.CoverURL); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		g.CoverURL = req.Candidate.CoverURL
	}
	if g.Rating == nil {
		g.Rating = req.Candidate.Rating
	}
	if g.VoteCount == nil {
		g.VoteCount = req.Candidate.VoteCount
	}
	updated, err := s.Store.UpdateGame(r.Context(), g)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}
