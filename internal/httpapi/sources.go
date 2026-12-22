package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"path/filepath"
	"strings"

	"arcade/internal/domain"
	"arcade/internal/sources"
)

// Server.Sources is operator configuration; nil means default-deny.
func (s *Server) registerSources(mux *http.ServeMux) {
	s.route(mux, "GET /api/sources/roots", s.listRoots)
	s.route(mux, "GET /api/sources/profiles", s.listProfiles)
	s.route(mux, "GET /api/sources", s.listSources)
	s.route(mux, "POST /api/sources", s.createSource)
	s.route(mux, "PUT /api/sources/{id}", s.updateSource)
	s.route(mux, "DELETE /api/sources/{id}", s.deleteSource)
	s.route(mux, "POST /api/sources/{id}/scan", s.scanSource)
	s.route(mux, "POST /api/sources/{id}/import", s.importCandidate)
	s.route(mux, "GET /api/distributions/{id}/download", s.downloadDistribution)
	s.route(mux, "GET /api/distributions/{id}/browse", s.browseDistribution)
	s.route(mux, "GET /api/distributions/{id}/browse/download", s.browseDownload)
}

func (s *Server) listRoots(w http.ResponseWriter, _ *http.Request) {
	roots := []sources.Root{}
	if s.Sources != nil && len(s.Sources.Roots) > 0 {
		roots = s.Sources.Roots
	}
	writeJSON(w, http.StatusOK, roots)
}

func (s *Server) listProfiles(w http.ResponseWriter, _ *http.Request) {
	// Only non-secret metadata: Profile.KeyFile/KnownHostsFile have json:"-".
	profiles := []sources.Profile{}
	if s.Sources != nil && len(s.Sources.Profiles) > 0 {
		profiles = s.Sources.Profiles
	}
	writeJSON(w, http.StatusOK, profiles)
}

func (s *Server) validateSourceRefs(src domain.Source) error {
	if s.Sources == nil {
		return errors.New("no storage configured by the server operator")
	}
	if src.Kind == domain.SourceLocal {
		if _, ok := s.Sources.Root(src.RootID); !ok {
			return domain.ErrInvalid
		}
	}
	if src.Kind == domain.SourceSFTP {
		if _, ok := s.Sources.Profile(src.ProfileID); !ok {
			return domain.ErrInvalid
		}
	}
	return nil
}

func (s *Server) listSources(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.ListSources(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createSource(w http.ResponseWriter, r *http.Request) {
	var src domain.Source
	if !decode(w, r, &src) {
		return
	}
	if err := domain.ValidateSource(&src); err != nil {
		writeErr(w, err)
		return
	}
	if err := s.validateSourceRefs(src); err != nil {
		writeErr(w, err)
		return
	}
	created, err := s.Store.CreateSource(r.Context(), src)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) updateSource(w http.ResponseWriter, r *http.Request) {
	var src domain.Source
	if !decode(w, r, &src) {
		return
	}
	src.ID = r.PathValue("id")
	if err := domain.ValidateSource(&src); err != nil {
		writeErr(w, err)
		return
	}
	if err := s.validateSourceRefs(src); err != nil {
		writeErr(w, err)
		return
	}
	updated, err := s.Store.UpdateSource(r.Context(), src)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteSource(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteSource(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// associatedPaths returns rel_paths already catalogued for a source.
func (s *Server) associatedPaths(ctx context.Context, sourceID string) map[string]bool {
	rows, err := s.Store.Inventory(ctx)
	if err != nil {
		return map[string]bool{}
	}
	m := map[string]bool{}
	for _, row := range rows {
		if row.SourceID == sourceID {
			m[row.RelPath] = true
		}
	}
	return m
}

func (s *Server) scanSource(w http.ResponseWriter, r *http.Request) {
	src, err := s.Store.GetSource(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if !src.Enabled {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "source is disabled"})
		return
	}
	var cands []sources.Candidate
	switch src.Kind {
	case domain.SourceLocal:
		root, ok := s.Sources.Root(src.RootID)
		if !ok {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "allowlisted root no longer configured"})
			return
		}
		cands, err = sources.ScanLocal(root.Path, src.Subpath)
	case domain.SourceSFTP:
		prof, ok := s.Sources.Profile(src.ProfileID)
		if !ok {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "SSH profile no longer configured"})
			return
		}
		fs, err2 := sources.ConnectSFTP(r.Context(), prof)
		if err2 != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "SFTP connection failed: " + err2.Error()})
			return
		}
		defer fs.Close()
		cands, err = sources.ScanRemote(r.Context(), fs, prof.BasePath, src.Subpath)
	default:
		writeErr(w, domain.ErrInvalid)
		return
	}
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "scan failed: " + err.Error()})
		return
	}
	assoc := s.associatedPaths(r.Context(), src.ID)
	for i := range cands {
		cands[i].AlreadyAssociated = assoc[cands[i].RelPath]
	}
	if cands == nil {
		cands = []sources.Candidate{}
	}
	writeJSON(w, http.StatusOK, cands)
}

type importRequest struct {
	RelPath string `json:"rel_path"`
	Label   string `json:"label"`
	Kind    string `json:"kind"`
	GameID  string `json:"game_id,omitempty"`
	Title   string `json:"title,omitempty"` // new game title when GameID empty
}

func (s *Server) importCandidate(w http.ResponseWriter, r *http.Request) {
	src, err := s.Store.GetSource(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	var req importRequest
	if !decode(w, r, &req) {
		return
	}
	if err := domain.ValidateRelPath(req.RelPath); err != nil {
		writeErr(w, err)
		return
	}
	if req.Kind == "" {
		req.Kind = domain.KindUnknown
	}
	// Verify the candidate still exists (read-only stat) before cataloguing.
	if err := s.verifyCandidate(r.Context(), src, req.RelPath); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	gameID := req.GameID
	if gameID == "" {
		if strings.TrimSpace(req.Title) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "choose an existing game or give a new game title"})
			return
		}
		g, err := s.Store.CreateGame(r.Context(), domain.Game{Title: req.Title})
		if err != nil {
			writeErr(w, err)
			return
		}
		gameID = g.ID
	} else if _, err := s.Store.GetGame(r.Context(), gameID); err != nil {
		writeErr(w, err)
		return
	}
	label := strings.TrimSpace(req.Label)
	if label == "" {
		label = path.Base(req.RelPath)
	}
	d, err := s.Store.AddDistribution(r.Context(), domain.Distribution{
		GameID: gameID, Label: label, Kind: req.Kind, RelPath: req.RelPath, SourceID: src.ID,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (s *Server) verifyCandidate(ctx context.Context, src domain.Source, rel string) error {
	switch src.Kind {
	case domain.SourceLocal:
		root, ok := s.Sources.Root(src.RootID)
		if !ok {
			return errors.New("allowlisted root no longer configured")
		}
		_, _, err := sources.ResolveLocal(root.Path, src.Subpath, rel)
		return err
	case domain.SourceSFTP:
		prof, ok := s.Sources.Profile(src.ProfileID)
		if !ok {
			return errors.New("SSH profile no longer configured")
		}
		fs, err := sources.ConnectSFTP(ctx, prof)
		if err != nil {
			return err
		}
		defer fs.Close()
		target, err := sources.JoinRemote(prof.BasePath, src.Subpath, rel)
		if err != nil {
			return err
		}
		_, err = fs.Stat(ctx, target)
		return err
	}
	return domain.ErrInvalid
}

// resolveDistribution returns the source + distribution, or writes an error.
func (s *Server) resolveDistribution(w http.ResponseWriter, r *http.Request) (domain.Source, domain.Distribution, bool) {
	d, err := s.Store.GetDistribution(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return domain.Source{}, domain.Distribution{}, false
	}
	if d.SourceID == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "this distribution is not linked to a storage source; add it from a source scan first"})
		return domain.Source{}, domain.Distribution{}, false
	}
	src, err := s.Store.GetSource(r.Context(), d.SourceID)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "the source for this distribution was removed"})
		return domain.Source{}, domain.Distribution{}, false
	}
	return src, d, true
}

func (s *Server) downloadDistribution(w http.ResponseWriter, r *http.Request) {
	src, d, ok := s.resolveDistribution(w, r)
	if !ok {
		return
	}
	if d.Kind == domain.KindDirectory {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "directory distribution: browse it and download individual files"})
		return
	}
	switch src.Kind {
	case domain.SourceLocal:
		root, ok := s.Sources.Root(src.RootID)
		if !ok {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "allowlisted root no longer configured"})
			return
		}
		target, info, err := sources.ResolveLocal(root.Path, src.Subpath, d.RelPath)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		if info.IsDir() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "path is a directory; browse it instead"})
			return
		}
		f, err := openLocal(target)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "file unavailable"})
			return
		}
		defer f.Close()
		w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(target)+`"`)
		http.ServeContent(w, r, filepath.Base(target), info.ModTime(), f)
	case domain.SourceSFTP:
		prof, ok := s.Sources.Profile(src.ProfileID)
		if !ok {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "SSH profile no longer configured"})
			return
		}
		fs, err := sources.ConnectSFTP(r.Context(), prof)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "SFTP connection failed: " + err.Error()})
			return
		}
		defer fs.Close()
		target, err := sources.JoinRemote(prof.BasePath, src.Subpath, d.RelPath)
		if err != nil {
			writeErr(w, err)
			return
		}
		st, err := fs.Stat(r.Context(), target)
		if err != nil || st.IsDir || st.Mode&0o170000 == 0o120000 {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found in source"})
			return
		}
		rc, err := fs.Open(r.Context(), target)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "cannot open file: " + err.Error()})
			return
		}
		defer rc.Close()
		w.Header().Set("Content-Disposition", `attachment; filename="`+path.Base(target)+`"`)
		w.Header().Set("Content-Length", itoa(st.Size))
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, io.LimitReader(rc, sources.MaxDownload))
	}
}

func (s *Server) browseDistribution(w http.ResponseWriter, r *http.Request) {
	src, d, ok := s.resolveDistribution(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	if rel != "" {
		if err := domain.ValidateRelPath(rel); err != nil {
			writeErr(w, err)
			return
		}
	}
	var entries []sources.BrowseEntry
	var err error
	switch src.Kind {
	case domain.SourceLocal:
		root, ok := s.Sources.Root(src.RootID)
		if !ok {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "allowlisted root no longer configured"})
			return
		}
		entries, err = sources.ListLocal(root.Path, src.Subpath, joinRel(d.RelPath, rel))
	case domain.SourceSFTP:
		prof, ok := s.Sources.Profile(src.ProfileID)
		if !ok {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "SSH profile no longer configured"})
			return
		}
		fs, err2 := sources.ConnectSFTP(r.Context(), prof)
		if err2 != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "SFTP connection failed: " + err2.Error()})
			return
		}
		defer fs.Close()
		entries, err = sources.ListRemote(r.Context(), fs, prof.BasePath, src.Subpath, joinRel(d.RelPath, rel))
	}
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "browse failed: " + err.Error()})
		return
	}
	if entries == nil {
		entries = []sources.BrowseEntry{}
	}
	writeJSON(w, http.StatusOK, entries)
}

func (s *Server) browseDownload(w http.ResponseWriter, r *http.Request) {
	src, d, ok := s.resolveDistribution(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	if err := domain.ValidateRelPath(rel); err != nil {
		writeErr(w, err)
		return
	}
	full := joinRel(d.RelPath, rel)
	switch src.Kind {
	case domain.SourceLocal:
		root, ok := s.Sources.Root(src.RootID)
		if !ok {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "allowlisted root no longer configured"})
			return
		}
		target, info, err := sources.ResolveLocal(root.Path, src.Subpath, full)
		if err != nil || info.IsDir() {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found in source"})
			return
		}
		f, err := openLocal(target)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "file unavailable"})
			return
		}
		defer f.Close()
		w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(target)+`"`)
		http.ServeContent(w, r, filepath.Base(target), info.ModTime(), f)
	case domain.SourceSFTP:
		prof, ok := s.Sources.Profile(src.ProfileID)
		if !ok {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "SSH profile no longer configured"})
			return
		}
		fs, err := sources.ConnectSFTP(r.Context(), prof)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "SFTP connection failed: " + err.Error()})
			return
		}
		defer fs.Close()
		target, err := sources.JoinRemote(prof.BasePath, src.Subpath, full)
		if err != nil {
			writeErr(w, err)
			return
		}
		st, err := fs.Stat(r.Context(), target)
		if err != nil || st.IsDir {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found in source"})
			return
		}
		rc, err := fs.Open(r.Context(), target)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "cannot open file: " + err.Error()})
			return
		}
		defer rc.Close()
		w.Header().Set("Content-Disposition", `attachment; filename="`+path.Base(target)+`"`)
		w.Header().Set("Content-Length", itoa(st.Size))
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, io.LimitReader(rc, sources.MaxDownload))
	}
}

func joinRel(base, rel string) string {
	if rel == "" {
		return base
	}
	return base + "/" + rel
}
