package httpapi

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"arcade/internal/domain"
	"arcade/internal/downloads"
)

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	u := user(r)
	p, err := s.Transfers.Policy(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	rows, err := s.Transfers.History(r.Context(), u.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	items := []downloads.Item{}
	for _, it := range rows {
		if u.CanSee(it.Game) {
			items = append(items, it)
		}
	}
	response := map[string]any{"items": items, "global_mib": p.Global, "limit_mib": p.Limit(u.ID), "slots": p.Slots}
	if u.Role == "admin" {
		if p.Limits == nil {
			p.Limits = map[string]int{}
		}
		response["limits"] = p.Limits
	}
	writeJSON(w, 200, response)
}
func (s *Server) configureDownloads(w http.ResponseWriter, r *http.Request) {
	var p downloads.Policy
	if !decode(w, r, &p) {
		return
	}
	if p.Slots < 1 || p.Slots > 64 || p.Global < 1 || p.Global > 1024 {
		problem(w, 400, "Choose 1–64 slots and 1–1024 MiB/s")
		return
	}
	accounts, _ := s.Access.Snapshot()
	known := map[string]bool{}
	for _, a := range accounts {
		known[a.ID] = true
	}
	for id, n := range p.Limits {
		if !known[id] || n < 1 || n > 1024 {
			problem(w, 400, "Invalid account or bandwidth limit")
			return
		}
	}
	if err := s.Transfers.Configure(r.Context(), p); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

// Native download managers use one inclusive byte range per request.
// Internally offsets are half-open to avoid double counting overlaps.
func byteRange(header string, size int64) (int64, int64, bool) {
	if header == "" {
		return 0, size, true
	}
	spec, ok := strings.CutPrefix(header, "bytes=")
	if !ok || size == 0 {
		return 0, 0, false
	}
	a, b, ok := strings.Cut(spec, "-")
	if !ok {
		return 0, 0, false
	}
	parse := func(v string) int64 {
		n, err := strconv.ParseUint(v, 10, 63)
		if err != nil {
			return -1
		}
		return int64(n)
	}
	if a == "" {
		n := parse(b)
		return max(0, size-n), size, n > 0
	}
	start := parse(a)
	end := size
	if b != "" {
		end = min(size-1, parse(b)) + 1
	}
	return start, end, start >= 0 && start < end
}

func (s *Server) streamFile(w http.ResponseWriter, r *http.Request, src domain.Source, d domain.Distribution, member string) {
	ctx := r.Context()
	if s.Sources == nil {
		problem(w, 409, "Storage unavailable")
		return
	}
	loc, err := s.Sources.Location(ctx, src)
	if err != nil {
		problem(w, 502, "Cannot connect to source")
		return
	}
	defer loc.Close()
	rel := joinRel(d.RelPath, member)
	f, info, sample, err := loc.Download(rel)
	if err != nil {
		problem(w, 404, "File unavailable")
		return
	}
	defer f.Close()
	size := info.Size()
	if member == "" && ((d.Sample != "" && d.Sample != sample) || (d.SizeBytes != nil && *d.SizeBytes != size)) {
		problem(w, 409, "File changed. Rescan in Inventory.")
		return
	}
	resource := fmt.Sprintf("%x", sha256.Sum256([]byte(d.ID+"\x00"+member)))
	version := fmt.Sprintf("%q", fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d|%d|%d|%s", src.ID, rel, src.UpdatedAt.UnixNano(), size, info.ModTime().UnixNano(), sample)))))
	h := w.Header()
	h.Set("ETag", version)
	modified := info.ModTime().UTC().Format(http.TimeFormat)
	h.Set("Last-Modified", modified)
	h.Set("Accept-Ranges", "bytes")
	if match := r.Header.Get("If-Match"); match != "" && match != "*" && match != version {
		w.WriteHeader(412)
		return
	}
	if match := r.Header.Get("If-None-Match"); match == version || match == "*" {
		w.WriteHeader(304)
		return
	}
	if when, err := http.ParseTime(r.Header.Get("If-Unmodified-Since")); err == nil && info.ModTime().Unix() > when.Unix() {
		w.WriteHeader(412)
		return
	}
	requested := r.Header.Get("Range")
	if r.Method == "HEAD" {
		requested = ""
	}
	if match := r.Header.Get("If-Range"); requested != "" && match != "" && match != version && match != modified {
		problem(w, 412, "File changed. Restart the download.")
		return
	}
	start, end, ok := byteRange(requested, size)
	if !ok {
		h.Set("Content-Range", "bytes */"+itoa(size))
		w.WriteHeader(416)
		return
	}
	name := path.Base(rel)
	u := user(r)
	allowed := func() bool {
		current, ok := s.Access.Resolve(sessionKey(r))
		return ok && current.ID == u.ID && current.CanSee(d.GameID)
	}
	stable := func() bool {
		now, e := f.Stat()
		return e == nil && now.Size() == size && now.ModTime().Equal(info.ModTime())
	}
	if !allowed() || !stable() {
		problem(w, 409, "File or access changed")
		return
	}
	var tr *downloads.Transfer
	if r.Method != "HEAD" {
		game, err := s.Store.GetGame(ctx, d.GameID)
		if err != nil {
			writeErr(w, err)
			return
		}
		item := downloads.Item{Game: d.GameID, Distribution: d.ID, Title: game.Game.Title, Filename: name, Size: size}
		tr, err = s.Transfers.Start(ctx, u.ID, resource, version, item, requested != "")
		if errors.Is(err, downloads.ErrBusy) {
			h.Set("Retry-After", "5")
			problem(w, 429, "A download is already active or the server is busy.")
			return
		}
		if errors.Is(err, downloads.ErrChanged) {
			problem(w, 412, "File changed. Restart the download.")
			return
		}
		if err != nil {
			writeErr(w, err)
			return
		}
		defer func() {
			if err := tr.Save(true); err != nil {
				log.Print("Could not finalize download history")
			}
		}()
	}
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("Content-Type", "application/octet-stream")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Length", itoa(end-start))
	if requested != "" {
		h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end-1, size))
		w.WriteHeader(206)
	} else {
		w.WriteHeader(200)
	}
	if tr == nil {
		return
	}
	buf := make([]byte, min(end-start, 256<<10))
	for off := start; off < end; {
		n := min(int64(len(buf)), end-off)
		if ctx.Err() != nil {
			return
		}
		if _, err = f.ReadAt(buf[:n], off); err != nil {
			return
		}
		if err = tr.Wait(ctx, n); err != nil || !allowed() {
			return
		}
		if time.Since(tr.Updated) > time.Second || off+n == end {
			if !stable() {
				return
			}
			current, e := s.Store.GetSource(ctx, src.ID)
			if e != nil || !current.Enabled || !current.UpdatedAt.Equal(src.UpdatedAt) {
				return
			}
			edition, e := s.Store.GetDistribution(ctx, d.ID)
			if e != nil || edition.SourceID != src.ID || edition.RelPath != d.RelPath {
				return
			}
			if err = tr.Save(false); err != nil {
				return
			}
		}
		rc := http.NewResponseController(w)
		_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
		wrote, e := w.Write(buf[:n])
		_ = rc.SetWriteDeadline(time.Time{})
		tr.Add(off, int64(wrote))
		if e != nil || int64(wrote) != n {
			return
		}
		off += n
	}
}
