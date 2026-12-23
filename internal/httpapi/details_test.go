package httpapi

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http/httptest"
	"testing"

	"arcade/internal/domain"
	"arcade/internal/store"
)

func TestArtworkRoundTrip(t *testing.T) {
	st := store.NewMemory()
	g, err := st.CreateGame(context.Background(), domain.Game{Title: "Sample"})
	if err != nil {
		t.Fatal(err)
	}
	h := asAdmin(t, New(st))
	call := func(method, slot string, data []byte, code int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, "/api/games/"+g.ID+"/artwork/"+slot, bytes.NewReader(data))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s: got %d want %d", method, slot, w.Code, code)
		}
		return w.Body.Bytes()
	}
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	b.WriteString("discard this trailer")
	call("PUT", "screen5", b.Bytes(), 404)
	call("PUT", "banner", make([]byte, 8<<20+1), 413)
	call("PUT", "screen1", b.Bytes(), 204)
	got := call("GET", "screen1", nil, 200)
	if bytes.Contains(got, []byte("discard this trailer")) {
		t.Fatal("trailing data preserved")
	}
	if _, err := png.Decode(bytes.NewReader(got)); err != nil {
		t.Fatal(err)
	}
	call("DELETE", "screen1", nil, 204)
	call("GET", "screen1", nil, 404)
}
