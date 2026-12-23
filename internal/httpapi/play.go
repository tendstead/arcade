package httpapi

import (
	"crypto/rand"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Catalog cookies are never used on the game origin. Only the server retains
// the link from a per-build grant to the login that issued it.
type playGrant struct {
	origin                string
	manage                bool
	session, entry, build string
	version, expires      time.Time
	ticket                bool
}
type playSessions struct {
	mu     sync.Mutex
	grants map[string]playGrant
}

func (p *playSessions) clear() { p.mu.Lock(); defer p.mu.Unlock(); p.grants = nil }
func (p *playSessions) issue(g playGrant, ticket bool) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.grants == nil {
		p.grants = map[string]playGrant{}
	}
	now := time.Now()
	for k, v := range p.grants {
		if !v.expires.After(now) {
			delete(p.grants, k)
		}
	}
	g.ticket = ticket
	g.expires = now.Add(8 * time.Hour)
	if ticket {
		g.expires = now.Add(time.Minute)
	}
	key := rand.Text()
	p.grants[key] = g
	return key
}
func (p *playSessions) find(key, build string, ticket bool) (playGrant, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	g, ok := p.grants[key]
	if !ok || g.build != build || g.ticket != ticket || !time.Now().Before(g.expires) {
		return playGrant{}, false
	}
	if ticket {
		delete(p.grants, key)
	}
	return g, true
}

const bootstrap = `<!doctype html><meta charset="utf-8"><title>Opening game</title><p>Opening game…</p><script src="/_arcade/start.js"></script>`
const exchange = `const ticket=location.hash.slice(1);history.replaceState(null,"","/_arcade/start");
fetch("/_arcade/exchange",{method:"POST",headers:{"X-Arcade-Launch":"1"},body:ticket})
.then(r=>{if(!r.ok)throw Error();location.replace(r.headers.get("X-Arcade-Saves")==="1"?"/#manage-saves":"/")})
.catch(()=>{document.querySelector("p").textContent="Launch expired. Open this game again from Arcade."})`

// PlayHandler runs only on the dedicated builds listener. Host selection
// fixes the source, so a URL can never select another build or the catalog.
func (s *Server) PlayHandler() http.Handler {
	static := s.WebBuilds.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "private, no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		deny := func() { http.NotFound(w, r) }
		if s.WebBuilds == nil || !s.webEnabled(r) {
			deny()
			return
		}
		var build, origin string
		for _, b := range s.WebBuilds.Builds {
			u, err := url.Parse(b.Origin)
			if err == nil && u.Host != "" && b.MatchesHost(r.Host) {
				build = b.ID
				origin = u.Scheme + "://" + strings.ToLower(r.Host)
				break
			}
		}
		if build == "" || strings.HasPrefix(r.URL.Path, "/api/") {
			deny()
			return
		}
		if r.Method == "GET" && r.URL.Path == "/_arcade/start" {
			h.Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, bootstrap)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/_arcade/start.js" {
			h.Set("Content-Type", "text/javascript")
			io.WriteString(w, exchange)
			return
		}
		redeem := r.Method == "POST" && r.URL.Path == "/_arcade/exchange"
		var key string
		if redeem {
			if r.Header.Get("Origin") != origin || r.Header.Get("X-Arcade-Launch") != "1" {
				deny()
				return
			}
			raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128))
			if err != nil {
				deny()
				return
			}
			key = string(raw)
		} else {
			if r.Method != "GET" && r.Method != "HEAD" || strings.HasPrefix(r.URL.Path, "/_arcade/") {
				deny()
				return
			}
			c, err := r.Cookie("arcade_play")
			if err != nil {
				deny()
				return
			}
			key = c.Value
		}
		grant, ok := s.play.find(key, build, redeem)
		if !ok || !strings.EqualFold(grant.origin, origin) {
			deny()
			return
		}
		p, ok := s.Access.Resolve(grant.session)
		if !ok {
			deny()
			return
		}
		games, err := s.Store.WebGames(r.Context(), grant.entry)
		if err != nil || len(games) != 1 || !games[0].Updated.Equal(grant.version) || games[0].BuildID != build || !s.canPlay(p, games[0]) {
			deny()
			return
		}
		if redeem {
			if grant.manage {
				h.Set("X-Arcade-Saves", "1")
			}
			http.SetCookie(w, &http.Cookie{Name: "arcade_play", Value: s.play.issue(grant, false), Path: "/", HttpOnly: true, Secure: strings.HasPrefix(origin, "https://"), SameSite: http.SameSiteStrictMode})
			w.WriteHeader(204)
			return
		}
		if r.Header.Get("Service-Worker") != "" || r.Header.Get("Sec-Fetch-Dest") == "serviceworker" {
			deny()
			return
		}
		r.URL.Path = "/" + build + r.URL.Path
		r.URL.RawPath = ""
		static.ServeHTTP(w, r)
	})
}
