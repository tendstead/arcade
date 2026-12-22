package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"arcade/internal/domain"
	"arcade/internal/store"
)

func TestHTTPFlow(t *testing.T) {
	srv := httptest.NewServer(asAdmin(t, New(store.NewMemory())))
	defer srv.Close()
	post := func(path, body string, want int) map[string]any {
		resp, err := http.Post(srv.URL+path, "application/json", bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s -> %d, want %d", path, resp.StatusCode, want)
		}
		var v map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&v)
		return v
	}
	g := post("/api/games", `{"title":"Alpha Game"}`, http.StatusCreated)
	id := g["id"].(string)
	post("/api/games/"+id+"/distributions", `{"label":"ISO","kind":"image","rel_path":"../bad.iso"}`, http.StatusBadRequest)
	post("/api/games/"+id+"/distributions", `{"label":"ISO","kind":"image","rel_path":"Preservation/Alpha/disc.iso"}`, http.StatusCreated)
	resp, _ := http.Get(srv.URL + "/api/games?q=alpha")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("search %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp, _ = http.Get(srv.URL + "/api/summary")
	var sum domain.Summary
	_ = json.NewDecoder(resp.Body).Decode(&sum)
	resp.Body.Close()
	if sum.Games != 1 || sum.UnknownSizeCount != 1 || sum.UntestedCount != 1 {
		t.Fatalf("summary %+v", sum)
	}
	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/games/"+id, nil)
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete %d", resp.StatusCode)
	}
}
