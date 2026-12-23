package httpapi

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"arcade/internal/access"
	"arcade/internal/domain"
	"arcade/internal/downloads"
	"arcade/internal/sftptest"
	"arcade/internal/sources"
	"arcade/internal/store"
	"golang.org/x/crypto/ssh"
)

func TestNativeDownloads(t *testing.T) {
	for _, remote := range []bool{false, true} {
		t.Run(fmt.Sprintf("remote=%v", remote), func(t *testing.T) {
			ctx := t.Context()
			root := t.TempDir()
			const size int64 = 65 << 30
			file := filepath.Join(root, "sample.bin")
			f, err := os.Create(file)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = f.WriteAt([]byte("END"), size-3); err != nil {
				t.Fatal(err)
			}
			f.Close()
			st := store.NewMemory()
			s := New(st)
			s.Sources = &sources.Config{Roots: []sources.Root{{ID: "fixture", Path: root}}}
			src := domain.Source{Name: "Fixture", Kind: "local", RootID: "fixture", Enabled: true}
			prepare := func() {}
			if remote {
				dir := t.TempDir()
				if err = os.Chmod(dir, 0700); err != nil {
					t.Fatal(err)
				}
				v, err := sources.OpenVault(dir, root)
				if err != nil {
					t.Fatal(err)
				}
				l, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				defer l.Close()
				host := sftptest.Host(t)
				p, err := v.Create(sources.Profile{Name: "Test", Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, User: "reader", BasePath: root, Fingerprint: ssh.FingerprintSHA256(host.PublicKey())})
				if err != nil {
					t.Fatal(err)
				}
				prepare = func() { sftptest.ServeOnce(t, l, host, p.PublicKey) }
				src.Kind = "sftp"
				src.ProfileID = p.ID
				src.RootID = ""
				s.Sources.Managed = v
			}
			src, err = st.CreateSource(ctx, src)
			if err != nil {
				t.Fatal(err)
			}
			g, err := st.CreateGame(ctx, domain.Game{Title: "Sample"})
			if err != nil {
				t.Fatal(err)
			}
			d, err := st.AddDistribution(ctx, domain.Distribution{GameID: g.ID, SourceID: src.ID, Label: "Test file", Kind: "archive", RelPath: "sample.bin"})
			if err != nil {
				t.Fatal(err)
			}
			s.Access = access.Demo([]domain.Game{g}, domain.Settings{})
			key := demoKey(t, s, "member")
			h := s.Handler()
			get := func(method, rng, version string, want int) *httptest.ResponseRecorder {
				t.Helper()
				prepare()
				req := httptest.NewRequest(method, "/api/distributions/"+d.ID+"/download", nil)
				req.AddCookie(&http.Cookie{Name: cookieName, Value: key})
				req.Header.Set("Range", rng)
				req.Header.Set("If-Range", version)
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				if w.Code != want {
					t.Fatalf("status %d expected %d: %s", w.Code, want, w.Body.String())
				}
				return w
			}
			head := get("HEAD", "", "", 200)
			if head.Body.Len() != 0 || head.Header().Get("Content-Length") != itoa(size) {
				t.Fatal("large length")
			}
			tag := head.Header().Get("ETag")
			if tag == "" || get("GET", "bytes=-3", tag, 206).Body.String() != "END" {
				t.Fatal("tail missing")
			}
			get("GET", "bytes=0-1,5-6", "", 416)
			get("GET", "bytes=999999999999-", "", 416)
			if err := os.WriteFile(file, []byte("new copy"), 0600); err != nil {
				t.Fatal(err)
			}
			get("GET", "bytes=2-", tag, 412)
			get("GET", "bytes=2-", "", 412)
			if get("GET", "", "", 200).Body.String() != "new copy" {
				t.Fatal("restart")
			}
			items, err := s.Transfers.History(ctx, "member")
			if err != nil || len(items) != 2 || items[0].State != "completed" || items[1].Covered != 3 {
				t.Fatal(items, err)
			}
		})
	}
}

func TestDisconnectAndRevoke(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), make([]byte, 2<<20), 0600); err != nil {
		t.Fatal(err)
	}
	st := store.NewMemory()
	s := New(st)
	s.Sources = &sources.Config{Roots: []sources.Root{{ID: "demo", Path: root}}}
	src, _ := st.CreateSource(ctx, domain.Source{Name: "Fixture", Kind: "local", RootID: "demo", Enabled: true})
	g, _ := st.CreateGame(ctx, domain.Game{Title: "Sample"})
	d, _ := st.AddDistribution(ctx, domain.Distribution{GameID: g.ID, SourceID: src.ID, Label: "Sample", Kind: "archive", RelPath: "file"})
	s.Access = access.Demo([]domain.Game{g}, domain.Settings{})
	key := demoKey(t, s, "member")
	h := s.Handler()
	s.Transfers.Configure(ctx, downloads.Policy{Global: 1, Slots: 8})
	for _, revoke := range []bool{false, true} {
		c, cancel := context.WithCancel(ctx)
		req := httptest.NewRequestWithContext(c, "GET", "/api/distributions/"+d.ID+"/download", nil)
		req.AddCookie(&http.Cookie{Name: cookieName, Value: key})
		done := make(chan struct{})
		w := httptest.NewRecorder()
		go func() { defer close(done); h.ServeHTTP(w, req) }()
		deadline := time.Now().Add(2 * time.Second)
		for {
			items, _ := s.Transfers.History(ctx, "member")
			if len(items) > 0 && items[0].State == "active" {
				break
			}
			if time.Now().After(deadline) {
				cancel()
				t.Fatal("no active lease")
			}
			time.Sleep(time.Millisecond)
		}
		busy := httptest.NewRecorder()
		h.ServeHTTP(busy, req.Clone(ctx))
		if busy.Code != 429 {
			cancel()
			t.Fatal("duplicate tab", busy.Code)
		}
		if revoke {
			s.Access.Logout(key)
		} else {
			cancel()
		}
		<-done
		cancel()
		if w.Body.Len() != 0 {
			t.Fatal("continued after cancellation")
		}
		items, _ := s.Transfers.History(ctx, "member")
		if items[0].State != "interrupted" {
			t.Fatal(items)
		}
	}
}
