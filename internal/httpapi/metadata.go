package httpapi

import (
	"errors"
	"log"
	"net/http"

	"arcade/internal/domain"
	"arcade/internal/metadata"
)

// Only administrators can read jobs or schedule provider work.
// Server.WebBuilds is operator config (nil = no local builds).
func (s *Server) registerMetadata(mux *http.ServeMux) {
	mux.Handle("GET /api/web-builds", s.WebGamesHandler(http.HandlerFunc(s.listWebBuilds)))
	s.route(mux, "GET /api/metadata", s.metadataOverview)
	s.route(mux, "GET /api/games/{id}/metadata", s.metadataAction)
	for _, action := range []string{"lookup", "preview", "apply", "ignore"} {
		s.route(mux, "POST /api/games/{id}/metadata/"+action, s.metadataAction)
	}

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

func (s *Server) metadataOverview(w http.ResponseWriter, _ *http.Request) {
	if s.Metadata == nil {
		problem(w, 503, "Metadata worker unavailable")
		return
	}
	writeJSON(w, 200, map[string]any{"demo": s.SyntheticMetadata, "igdb": s.Metadata.HasIGDB(), "jobs": s.Metadata.List()})
}
func (s *Server) metadataAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	detail, err := s.Store.GetGame(ctx, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	q := s.Metadata
	if q == nil {
		problem(w, 503, "Metadata worker unavailable")
		return
	}
	if r.Method == "GET" || r.Method == "HEAD" {
		writeJSON(w, 200, q.Status(detail.Game))
		return
	}
	st, err := s.Store.GetSettings(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !st.MetadataEnabled {
		problem(w, 403, "Metadata lookup is off")
		return
	}
	var input struct {
		Query, Revision string
		Index           *int
	}
	if !decode(w, r, &input) {
		return
	}
	var result any
	status := 200
	switch r.Pattern {
	case "POST /api/games/{id}/metadata/lookup":
		result, err = q.Lookup(ctx, detail.Game, st.MetadataProvider, input.Query)
		status = 202
	case "POST /api/games/{id}/metadata/preview":
		if input.Index == nil {
			writeErr(w, domain.ErrInvalid)
			return
		}
		result, err = q.Select(ctx, id, input.Revision, *input.Index)
		status = 202
	case "POST /api/games/{id}/metadata/ignore":
		result, err = q.Ignore(ctx, id, input.Revision)
	case "POST /api/games/{id}/metadata/apply":
		if input.Revision == "" {
			writeErr(w, domain.ErrInvalid)
			return
		}
		result, err = q.Apply(ctx, detail.Game, input.Revision, st.MetadataProvider)
	default:
		problem(w, 404, "Unknown metadata action")
		return
	}
	if errors.Is(err, metadata.ErrConflict) {
		problem(w, 409, "Job changed. Refresh the metadata status.")
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, status, result)
}

// New-title automation is separately opt-in and only queues a search.
// It never chooses an identity or reads source paths.
func (s *Server) queueNewGame(r *http.Request, g domain.Game) {
	if s.Metadata == nil {
		return
	}
	st, err := s.Store.GetSettings(r.Context())
	if err != nil || !st.MetadataEnabled || !st.MetadataAuto {
		return
	}
	if _, err = s.Metadata.Lookup(r.Context(), g, st.MetadataProvider, g.Title); err != nil {
		log.Print("Metadata search for a new game could not be queued")
	}
}
