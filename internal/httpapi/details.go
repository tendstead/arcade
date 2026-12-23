package httpapi

import (
	"arcade/internal/domain"
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
)

func (s *Server) registerDetails(mux *http.ServeMux) {
	s.route(mux, "GET /api/games/{id}/artwork/{slot}", s.artwork)
	s.route(mux, "PUT /api/games/{id}/artwork/{slot}", s.artwork)
	s.route(mux, "DELETE /api/games/{id}/artwork/{slot}", s.artwork)
	s.route(mux, "GET /api/distributions/{id}/guide", s.guide)
	s.route(mux, "PUT /api/distributions/{id}/progress", s.progress)
}
func (s *Server) artwork(w http.ResponseWriter, r *http.Request) {
	id, slot := r.PathValue("id"), r.PathValue("slot")
	switch slot {
	case "cover", "banner", "screen1", "screen2", "screen3", "screen4":
	default:
		writeErr(w, domain.ErrNotFound)
		return
	}
	ctx := r.Context()
	if r.Method == "GET" || r.Method == "HEAD" {
		img, err := s.Store.Image(ctx, id, slot)
		if err != nil {
			writeErr(w, err)
			return
		}
		if rev := r.URL.Query().Get("v"); rev != "" && rev != img.Revision {
			writeErr(w, domain.ErrNotFound)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Write(img.Content)
		return
	}
	if _, err := s.Store.GetGame(ctx, id); err != nil {
		writeErr(w, err)
		return
	}
	var data []byte
	if r.Method == "PUT" {
		// Accept only bounded static rasters. Re-encode pixels without comments,
		// EXIF, location data, attached profiles or the original filename.
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
		if err != nil {
			problem(w, 413, "Choose a PNG or JPEG up to 8 MiB.")
			return
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || (format != "jpeg" && format != "png") || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > 12000000 {
			problem(w, 400, "Choose a valid PNG or JPEG up to 12 megapixels.")
			return
		}
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			problem(w, 400, "Image could not be decoded.")
			return
		}
		var out bytes.Buffer
		if err = png.Encode(&out, img); err != nil {
			writeErr(w, err)
			return
		}
		data = out.Bytes()
	}
	if err := s.Store.SetImage(ctx, id, slot, data); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s *Server) progress(w http.ResponseWriter, r *http.Request) {
	var v domain.Progress
	if !decode(w, r, &v) {
		return
	}
	d, err := s.Store.GetDistribution(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if d.Revision() != v.Revision {
		problem(w, 409, "Guide changed. Reload the instructions before checking steps.")
		return
	}
	m, ok := d.Method(v.MethodID)
	if !ok || len(v.Done) != len(m.Checklist)+len(m.RunSteps) {
		writeErr(w, domain.ErrInvalid)
		return
	}
	v.MethodID = m.ID
	v.Revision = m.Revision()
	if err = s.Store.PutProgress(r.Context(), user(r).ID, d.ID, v); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s *Server) guide(w http.ResponseWriter, r *http.Request) {
	d, err := s.Store.GetDistribution(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	m, ok := d.Method(r.URL.Query().Get("method"))
	if !ok {
		writeErr(w, domain.ErrNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", `attachment; filename="installation-guide.txt"`)
	fmt.Fprintln(w, d.Label, d.Version, "—", m.Name)
	note := func(title, v string) {
		if v != "" {
			fmt.Fprintf(w, "\n%s\n%s\n", title, v)
		}
	}
	steps := func(title string, items []string) {
		if len(items) == 0 {
			return
		}
		fmt.Fprintln(w, "\n"+title)
		for i, line := range items {
			fmt.Fprintf(w, "%d. %s\n", i+1, line)
		}
	}
	note("Runtime", m.Runtime)
	steps("Install", m.Checklist)
	steps("Run", m.RunSteps)
	note("Patches", d.PatchNotes)
	note("Mods", d.ModNotes)
	note("Known issues", m.KnownIssues)
	note("Compatibility", d.CompatibilityNotes)
	for _, link := range d.Links {
		note(link.Label, link.URL)
	}
}
