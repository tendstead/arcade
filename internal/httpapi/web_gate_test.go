package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"arcade/internal/store"
)

func TestWebGamesGateFollowsOperatorSetting(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemory()
	api := New(st)
	key := demoKey(t, api, "admin")
	content := api.WebGamesHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	settings, err := st.GetSettings(ctx)
	if err != nil || settings.WebGamesEnabled {
		t.Fatalf("default web games setting: %v, %v", settings, err)
	}
	for _, enabled := range []bool{false, true, false} {
		settings.WebGamesEnabled = enabled
		if _, err := st.UpdateSettings(ctx, settings); err != nil {
			t.Fatal(err)
		}
		for path, handler := range map[string]http.Handler{"/api/web-builds": api.Handler(), "/example/index.html": content} {
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.AddCookie(&http.Cookie{Name: cookieName, Value: key})
			handler.ServeHTTP(rr, req)
			want := http.StatusNotFound
			if enabled {
				want = http.StatusOK
			}
			if rr.Code != want {
				t.Errorf("%s enabled=%v: got %d want %d", path, enabled, rr.Code, want)
			}
		}
	}
}
