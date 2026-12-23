package httpapi

import (
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"arcade/internal/domain"
)

func (s *Server) personal(w http.ResponseWriter, r *http.Request) {
	var v domain.Personal
	if !decode(w, r, &v) {
		return
	}
	if v.Rating < 0 || v.Rating > 10 {
		problem(w, 400, "Choose a rating from 1 to 10 or clear it")
		return
	}
	if v.Acquired != "" {
		date, err := time.Parse(time.DateOnly, v.Acquired)
		if err != nil || date.Year() < 1 {
			problem(w, 400, "Invalid acquisition date")
			return
		}
	}
	id := r.PathValue("id")
	if _, err := s.Store.GetGame(r.Context(), id); err != nil {
		writeErr(w, err)
		return
	}
	if err := s.Store.PutPersonal(r.Context(), user(r).ID, id, v); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}
func (s *Server) decoratePersonal(r *http.Request, games []domain.Game) error {
	id := user(r).ID
	prefs, err := s.Store.Personal(r.Context(), id)
	if err != nil {
		return err
	}
	totals, err := s.Transfers.Totals(r.Context(), id)
	if err != nil {
		return err
	}
	byID := map[string]*domain.Game{}
	for i := range games {
		byID[games[i].ID] = &games[i]
	}
	for _, v := range prefs {
		if g := byID[v.Game]; g != nil {
			g.Personal = &v.Personal
		}
	}
	for _, v := range totals {
		if g := byID[v.Game]; g != nil {
			g.Completed += v.Completed
		}
	}
	return nil
}

type outcomeCount struct {
	Tested   int `json:"tested"`
	Playable int `json:"playable"`
}
type statistics struct {
	Scope        string                  `json:"scope"`
	Games        int                     `json:"games"`
	Editions     int                     `json:"editions"`
	Resources    int                     `json:"resources"`
	Logical      int64                   `json:"logical_bytes"`
	Unique       int64                   `json:"unique_bytes"`
	Unknown      int                     `json:"unknown_sizes"`
	Unlinked     int                     `json:"unlinked"`
	Duplicates   int                     `json:"possible_duplicates"`
	Descriptions int                     `json:"descriptions"`
	Covers       int                     `json:"covers"`
	Favourites   int                     `json:"favourites"`
	Ratings      int                     `json:"ratings"`
	Average      float64                 `json:"average_rating"`
	Acquired     int                     `json:"acquired"`
	Completed    int                     `json:"completed"`
	Served       int64                   `json:"served"`
	Covered      int64                   `json:"covered"`
	Active       int                     `json:"active"`
	Interrupted  int                     `json:"interrupted"`
	Calls        *int64                  `json:"provider_calls,omitempty"`
	Hits         *int64                  `json:"cache_hits,omitempty"`
	Years        map[string]int          `json:"years"`
	Genres       map[string]int          `json:"genres"`
	Publishers   map[string]int          `json:"publishers"`
	Availability map[string]int          `json:"availability"`
	Kinds        map[string]int          `json:"kinds"`
	Platforms    map[string]outcomeCount `json:"platforms"`
	Catalog      map[string]int          `json:"catalog_months"`
	Downloads    map[string]int          `json:"download_months"`
}

func (s *Server) statistics(w http.ResponseWriter, r *http.Request) {
	p, ctx := user(r), r.Context()
	owner := p.ID
	st := statistics{Scope: "personal", Years: map[string]int{}, Genres: map[string]int{}, Publishers: map[string]int{}, Availability: map[string]int{}, Kinds: map[string]int{}, Platforms: map[string]outcomeCount{}, Catalog: map[string]int{}, Downloads: map[string]int{}}
	switch r.URL.Query().Get("scope") {
	case "", "personal":
	case "global":
		if p.Role != "admin" {
			problem(w, 403, "Administrator required")
			return
		}
		st.Scope = "global"
		owner = ""
		if s.Metadata != nil {
			calls, hits := s.Metadata.Usage()
			st.Calls = &calls
			st.Hits = &hits
		}
	default:
		problem(w, 400, "Unknown statistics scope")
		return
	}
	games, err := s.Store.ListGames(ctx, "")
	if err != nil {
		writeErr(w, err)
		return
	}
	artwork, err := s.Store.ArtIndex(ctx, "")
	if err != nil {
		writeErr(w, err)
		return
	}
	visible := map[string]bool{}
	for _, g := range games {
		if !p.CanSee(g.ID) {
			continue
		}
		visible[g.ID] = true
		st.Games++
		st.Catalog[g.CreatedAt.UTC().Format("2006-01")]++
		if g.Description != "" {
			st.Descriptions++
		}
		if g.CoverURL != "" || artwork[g.ID]["cover"] != "" {
			st.Covers++
		}
		if g.Year != nil {
			st.Years[strconv.Itoa(*g.Year)]++
		}
		if g.Publisher != "" {
			st.Publishers[g.Publisher]++
		}
		seen := map[string]bool{}
		for _, genre := range strings.Split(g.Genre, ",") {
			genre = strings.TrimSpace(genre)
			if genre != "" && !seen[genre] {
				st.Genres[genre]++
				seen[genre] = true
			}
		}
	}
	prefs, err := s.Store.Personal(ctx, owner)
	if err != nil {
		writeErr(w, err)
		return
	}
	for _, v := range prefs {
		if !visible[v.Game] {
			continue
		}
		if v.Favourite {
			st.Favourites++
		}
		if v.Acquired != "" {
			st.Acquired++
		}
		if v.Rating > 0 {
			st.Ratings++
			st.Average += float64(v.Rating)
		}
	}
	if st.Ratings > 0 {
		st.Average /= float64(st.Ratings)
	}
	reports, err := s.Store.Outcomes(ctx, owner)
	if err != nil {
		writeErr(w, err)
		return
	}
	for _, v := range reports {
		if !visible[v.Game] || v.Result == "untested" {
			continue
		}
		c := st.Platforms[v.Platform]
		c.Tested += v.Count
		if v.Result == "playable" || v.Result == "verified" {
			c.Playable += v.Count
		}
		st.Platforms[v.Platform] = c
	}
	totals, err := s.Transfers.Totals(ctx, owner)
	if err != nil {
		writeErr(w, err)
		return
	}
	for _, v := range totals {
		if !visible[v.Game] {
			continue
		}
		st.Completed += v.Completed
		st.Served += v.Served
		st.Covered += v.Covered
		st.Interrupted += v.Interrupted
		st.Active += v.Active
		if v.Completed > 0 {
			st.Downloads[v.Month] += v.Completed
		}
	}
	rows, err := s.Store.Inventory(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	sources, err := s.Store.ListSources(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	roots := map[string]domain.Source{}
	for _, src := range sources {
		roots[src.ID] = src
	}
	st.storage(rows, roots, visible)
	writeJSON(w, 200, st)
}

func (st *statistics) storage(rows []domain.InventoryRow, roots map[string]domain.Source, visible map[string]bool) {
	type key struct{ kind, root, rel string }
	resources := map[key]domain.InventoryRow{}
	for _, d := range rows {
		if !visible[d.GameID] {
			continue
		}
		st.Editions++
		st.Kinds[d.Kind]++
		if d.SourceID == "" {
			st.Unlinked++
			st.Availability["unlinked"]++
			continue
		}
		src, ok := roots[d.SourceID]
		status := d.Availability
		if !ok || !src.Enabled {
			status = "offline"
		} else if status == "" {
			status = "available"
		}
		st.Availability[status]++
		if d.SizeBytes != nil {
			st.Logical += *d.SizeBytes
		}
		root := src.RootID
		if src.Kind == "sftp" {
			root = src.ProfileID
		}
		if root == "" {
			root = d.SourceID
		}
		k := key{src.Kind, root, path.Join(src.Subpath, d.RelPath)}
		prev, found := resources[k]
		if !found || d.UpdatedAt.After(prev.UpdatedAt) {
			resources[k] = d
		}
	}
	samples := map[string]bool{}
	st.Resources = len(resources)
	for k, d := range resources {
		// A directory total includes its descendants. Count only the outer known total.
		if d.SizeBytes == nil {
			st.Unknown++
			continue
		}
		nested := false
		for parent := path.Dir(k.rel); parent != "." && parent != "/"; parent = path.Dir(parent) {
			if ancestor, ok := resources[key{k.kind, k.root, parent}]; ok && ancestor.Kind == domain.KindDirectory && ancestor.SizeBytes != nil {
				nested = true
				break
			}
		}
		if !nested {
			st.Unique += *d.SizeBytes
		}
		if d.Sample != "" && d.Kind != domain.KindDirectory {
			sig := d.Sample + ":" + itoa(*d.SizeBytes)
			if samples[sig] {
				st.Duplicates++
			}
			samples[sig] = true
		}
	}
}
