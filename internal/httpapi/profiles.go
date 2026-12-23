package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"arcade/internal/domain"
	"arcade/internal/sources"
)

func (s *Server) capabilities(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]bool{"managed_ssh": s.Sources != nil && s.Sources.Managed != nil, "demo": s.Access.Demo()})
}

func (s *Server) manageProfile(w http.ResponseWriter, r *http.Request) {
	if s.Sources == nil || s.Sources.Managed == nil {
		problem(w, 409, "Managed SSH is disabled")
		return
	}
	v := s.Sources.Managed
	id := r.PathValue("id")
	var p sources.Profile
	var err error
	status := 200
	switch r.Method {
	case "POST":
		if !decode(w, r, &p) {
			return
		}
		p, err = v.Create(p)
		status = 201
	case "PUT":
		var edit struct{ Name, Fingerprint string }
		if !decode(w, r, &edit) {
			return
		}
		p, err = v.Update(id, edit.Name, edit.Fingerprint)
	case "DELETE":
		list, e := s.Store.ListSources(r.Context())
		if e != nil {
			writeErr(w, e)
			return
		}
		for _, src := range list {
			if src.ProfileID == id {
				problem(w, 409, "Remove linked sources first")
				return
			}
		}
		if err = v.Delete(id); err == nil {
			w.WriteHeader(204)
			return
		}
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, status, p)
}

func storageMessage(err error) string {
	switch {
	case errors.Is(err, sources.ErrHostKey):
		return "SSH host key mismatch. Verify the new fingerprint independently before changing the profile."
	case errors.Is(err, os.ErrPermission):
		return "Permission denied. Check directory access for the storage account."
	case errors.Is(err, os.ErrNotExist):
		return "Source path unavailable."
	case errors.Is(err, context.DeadlineExceeded):
		return "Storage request timed out."
	case errors.Is(err, sources.ErrScanLimit):
		return "Scan limit reached. Choose a narrower subpath."
	}
	return "Storage unavailable. Check the connection, key and directory permissions."
}

func (s *Server) testStorage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	id := r.PathValue("id")
	src := domain.Source{ProfileID: r.PathValue("profile")}
	var err error
	if id != "" {
		src, err = s.Store.GetSource(ctx, id)
		if err != nil {
			writeErr(w, err)
			return
		}
		if !src.Enabled {
			problem(w, 409, "Source disabled")
			return
		}
	}
	if src.Kind == domain.SourceLocal {
		root, ok := s.Sources.Root(src.RootID)
		if !ok {
			problem(w, 409, "Root unavailable")
			return
		}
		var dir *os.File
		dir, err = sources.OpenLocal(root.Path, src.Subpath, "")
		if err == nil {
			defer dir.Close()
			_, err = dir.ReadDir(1)
			if errors.Is(err, io.EOF) {
				err = nil
			}
		}
	} else {
		p, ok := s.Sources.Profile(src.ProfileID)
		if !ok {
			writeErr(w, domain.ErrNotFound)
			return
		}
		var fs *sources.SFTPFS
		fs, err = sources.ConnectSFTP(ctx, p)
		if err == nil {
			defer fs.Close()
			_, err = sources.ListRemote(ctx, fs, p.BasePath, src.Subpath, "")
		}
	}
	if err != nil {
		problem(w, 502, storageMessage(err))
		return
	}
	w.WriteHeader(204)
}
