package httpapi

import (
	"arcade/internal/store"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Canonicalize only the five fields supported by Signal Catch. Never store arbitrary uploads.
func signalSave(raw json.RawMessage) string {
	var v struct {
		Game    string `json:"game"`
		Version int    `json:"version"`
		Turns   *int64 `json:"turns"`
		Streak  *int64 `json:"streak"`
		Best    *int64 `json:"best"`
	}
	if len(raw) > 4096 || json.Unmarshal(raw, &v) != nil || v.Game != "signal-catch" || v.Version != 1 || v.Turns == nil || v.Streak == nil || v.Best == nil || *v.Streak < 0 || *v.Streak > *v.Best || *v.Best > *v.Turns || *v.Turns >= 1e12 {
		return ""
	}
	out, _ := json.Marshal(v)
	return string(out)
}

func (s *Server) backups(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	ctx := r.Context()
	p := user(r)
	if !s.webEnabled(r) {
		http.NotFound(w, r)
		return
	}
	games, err := s.Store.WebGames(ctx, r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if len(games) != 1 || !s.canPlay(p, games[0]) {
		http.NotFound(w, r)
		return
	}
	g := games[0]
	b, ok := s.WebBuilds.Find(g.BuildID)
	if !ok || !b.SupportsBackups() {
		http.NotFound(w, r)
		return
	}
	k := store.BackupKey{Account: p.ID, Game: g.ID, Build: b.ID}
	a, err := s.Store.Backups(ctx, k)
	if err != nil {
		writeErr(w, err)
		return
	}
	if a.Items == nil {
		a.Items = []store.Backup{}
	}
	item := r.PathValue("item")
	expected := r.URL.Query().Get("revision")
	conflict := func() { problem(w, 409, "Backups changed. Reload and review the list before trying again.") }
	if item != "" {
		i := slices.IndexFunc(a.Items, func(v store.Backup) bool { return v.ID == item })
		if i < 0 {
			http.NotFound(w, r)
			return
		}
		if r.Method != "DELETE" {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Disposition", `attachment; filename="signal-catch.json"`)
			io.WriteString(w, a.Items[i].Data)
			return
		}
		a.Items = slices.Delete(a.Items, i, i+1)
	} else if r.Method == "POST" {
		var in struct {
			Revision *string         `json:"revision"`
			Consent  bool            `json:"consent"`
			Device   string          `json:"device"`
			Save     json.RawMessage `json:"save"`
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
		if err != nil || json.Unmarshal(raw, &in) != nil || in.Revision == nil || !in.Consent || len([]rune(in.Device)) > 40 {
			problem(w, 400, "Confirm the backup and use a device name of up to 40 characters.")
			return
		}
		expected = *in.Revision
		if expected != a.Revision {
			conflict()
			return
		}
		data := signalSave(in.Save)
		if data == "" {
			problem(w, 400, "Choose a valid Signal Catch v1 save file.")
			return
		}
		if len(a.Items) >= 10 {
			problem(w, 400, "Delete a backup to free a slot.")
			return
		}
		a.Items = append([]store.Backup{{ID: rand.Text(), Device: strings.TrimSpace(in.Device), Created: time.Now().UTC(), Size: len(data), Data: data}}, a.Items...)
	}
	if r.Method == "POST" || r.Method == "DELETE" {
		if expected != a.Revision {
			conflict()
			return
		}
		a.Revision = rand.Text()
		updated, err := s.Store.ReplaceBackups(ctx, k, expected, a)
		if err != nil {
			writeErr(w, err)
			return
		}
		if !updated {
			conflict()
			return
		}
	}
	for i := range a.Items {
		a.Items[i].Data = ""
	}
	writeJSON(w, 200, a)
}
