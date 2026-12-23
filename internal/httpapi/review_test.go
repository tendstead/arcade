package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"arcade/internal/domain"
	"arcade/internal/sources"
	"arcade/internal/store"
)

func TestReviewCopiesMovesAndRecovery(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	body := make([]byte, 2<<20)
	write := func(p string) {
		t.Helper()
		if err := os.WriteFile(p, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	old := filepath.Join(first, "original.zip")
	write(old)
	body[150000] = 42 // A distinct edition, differing only outside the windows.
	copyPath := filepath.Join(second, "copy.zip")
	write(copyPath)
	st := store.NewMemory()
	s := New(st)
	s.Sources = &sources.Config{Roots: []sources.Root{{ID: "a", Path: first}, {ID: "b", Path: second}}}
	ts := httptest.NewServer(asAdmin(t, s))
	defer ts.Close()
	base := ts.URL + "/api/sources"
	create := func(root string) string {
		src := doJSON(t, "POST", base, `{"name":"`+root+`","kind":"local","root_id":"`+root+`","enabled":true}`, 201)
		return base + "/" + src["id"].(string)
	}
	a, b := create("a"), create("b")
	importOne := func(url, name string) string {
		d := doJSON(t, "POST", url+"/import", `{"rel_path":"`+name+`","kind":"directory","size_bytes":1,"title":"Fixture"}`, 201)
		if d["kind"] != "archive" || d["size_bytes"] != float64(len(body)) || d["sample"] != nil {
			t.Fatal("unsafe observation")
		}
		return d["id"].(string)
	}
	id := importOne(a, "original.zip")
	get := func(id string) domain.Distribution {
		d, err := st.GetDistribution(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	original := get(id)
	_, err := st.AddReport(t.Context(), domain.Report{DistributionID: id, Platform: domain.PlatformWine, Result: "playable"})
	if err != nil {
		t.Fatal(err)
	}
	compare := func(url, name string, want int) []domain.InventoryRow {
		res, err := http.Post(url+"/compare", "application/json", bytes.NewBufferString(`{"rel_path":"`+name+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var rows []domain.InventoryRow
		if err = json.NewDecoder(res.Body).Decode(&rows); err != nil || len(rows) != want {
			t.Fatalf("matches %d: %v", len(rows), err)
		}
		return rows
	}
	compare(b, "copy.zip", 1)
	other := importOne(b, "copy.zip")
	if err = os.Rename(old, filepath.Join(first, "renamed.zip")); err != nil {
		t.Fatal(err)
	}
	doJSON(t, "POST", a+"/review", `{"top_level":true}`, 200)
	if get(id).Availability != original.Availability || !get(id).UpdatedAt.Equal(original.UpdatedAt) {
		t.Fatal("quick view changed availability")
	}
	doJSON(t, "POST", a+"/review", "{}", 200)
	if get(id).Availability != "missing" {
		t.Fatal("missing after rename")
	}
	compare(a, "renamed.zip", 2)
	if get(id).RelPath != "original.zip" {
		t.Fatal("automatic relink")
	}
	relink := func(d domain.Distribution, want int) {
		data, _ := json.Marshal(map[string]any{"rel_path": "renamed.zip", "distribution_id": id, "updated_at": d.UpdatedAt})
		doJSON(t, "POST", a+"/relink", string(data), want)
	}
	relink(original, 409)
	relink(get(id), 200)
	current := get(id)
	game, err := st.GetGame(t.Context(), original.GameID)
	if err != nil || current.RelPath != "renamed.zip" || current.GameID != original.GameID || len(game.Reports) != 1 || get(other).RelPath != "copy.zip" {
		t.Fatal("history or edition changed")
	}
	if err = os.Rename(first, first+".offline"); err != nil {
		t.Fatal(err)
	}
	doJSON(t, "POST", a+"/review", "{}", 502)
	if get(id).Availability != "unavailable" {
		t.Fatal("outage marked missing")
	}
	if err = os.Rename(first+".offline", first); err != nil {
		t.Fatal(err)
	}
	doJSON(t, "POST", a+"/review", "{}", 200)
	if get(id).Availability != "available" {
		t.Fatal("offline recovery")
	}
	got, err := os.ReadFile(copyPath)
	if err != nil || !bytes.Equal(body, got) {
		t.Fatal("modified file")
	}
	for _, action := range []string{"review", "compare", "relink", "import"} {
		req := httptest.NewRequest("POST", "/api/sources/fixture/"+action, nil)
		req.Header.Set("X-Arcade", "1")
		req.AddCookie(&http.Cookie{Name: cookieName, Value: demoKey(t, s, "member")})
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		if w.Code != 403 {
			t.Fatalf("member allowed %s", action)
		}
	}
}

func TestTopLevelPagination(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"App", "saves"} {
		if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "App", "data.bin"), []byte("content"), 0600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 202; i++ {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("demo-%03d.zip", i)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "App"), filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	s := New(store.NewMemory())
	s.Sources = &sources.Config{Roots: []sources.Root{{ID: "fixture", Path: root}}}
	ts := httptest.NewServer(asAdmin(t, s))
	defer ts.Close()
	base := ts.URL + "/api/sources"
	src := doJSON(t, "POST", base, `{"name":"Sample","kind":"local","root_id":"fixture","enabled":true}`, 201)
	base += "/" + src["id"].(string)
	first := doJSON(t, "POST", base+"/review", `{"top_level":true}`, 200)
	token := first["cursor"].(string)
	doJSON(t, "POST", base+"/review", `{"cursor":"`+token+`"}`, 409)
	second := doJSON(t, "POST", base+"/review", `{"top_level":true,"cursor":"`+token+`"}`, 200)
	items := append(first["items"].([]any), second["items"].([]any)...)
	if len(items) != 203 || second["cursor"] != nil {
		t.Fatal("expected 203 top-level items")
	}
	for _, v := range items {
		c := v.(map[string]any)
		name := c["rel_path"].(string)
		if name == "App" {
			if c["size_bytes"] != nil || c["partial_bytes"] != nil {
				t.Fatal("unexpected directory size")
			}
		} else if filepath.Ext(name) != ".zip" {
			t.Fatal("unexpected candidate", name)
		}
	}
	d := doJSON(t, "POST", base+"/import", `{"title":"Test","rel_path":"App"}`, 201)
	if d["kind"] != "directory" || d["size_bytes"] != float64(7) {
		t.Fatal("folder import failed")
	}
}

func TestReviewNestedInstall(t *testing.T) {
	root := t.TempDir()
	deep := "App/data/assets/language/en/text"
	if err := os.MkdirAll(filepath.Join(root, deep), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, deep, "demo.dat"), []byte("content"), 0600); err != nil {
		t.Fatal(err)
	}
	config := sources.Config{Roots: []sources.Root{{ID: "fixture", Path: root}}}
	loc, err := config.Location(t.Context(), domain.Source{Kind: "local", RootID: "fixture", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	defer loc.Close()
	items, done, err := sources.NewWalk("").Page(loc, 200)
	if err != nil || !done || len(items) != 7 {
		t.Fatalf("nested review: %v %d", err, len(items))
	}
	app := items[len(items)-1]
	if app.RelPath != "App" || app.SizeBytes == nil || *app.SizeBytes != 7 || app.PartialBytes != nil {
		t.Fatal("incorrect nested folder size")
	}
}
