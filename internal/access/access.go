// Package access owns the single-service account directory. PostgreSQL commits
// precede publication of immutable snapshots. Login sessions expire on restart.
package access

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"arcade/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

type Profile struct {
	DisplayName        string   `json:"display_name"`
	Theme              string   `json:"theme"`
	Language           string   `json:"language"`
	PreferredPlatforms []string `json:"preferred_platforms"`
	DefaultPlatform    string   `json:"default_platform"`
	ShowUntestedFirst  bool     `json:"show_untested_first"`
}
type Account struct {
	Revision string  `json:"updated_at"`
	ID       string  `json:"id"`
	Username string  `json:"username"`
	Role     string  `json:"role"`
	Disabled bool    `json:"disabled"`
	Profile  Profile `json:"profile"`
	hash     []byte
}
type Collection struct {
	Revision string            `json:"updated_at"`
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	GameIDs  []string          `json:"game_ids"`
	Grants   map[string]string `json:"grants"`
}
type session struct {
	id      string
	expires time.Time
}
type Directory struct {
	mu          sync.RWMutex
	db          *sql.DB
	accounts    map[string]Account
	collections map[string]Collection
	sessions    map[string]session
	demo        bool
}

func token() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func New() *Directory {
	return &Directory{accounts: map[string]Account{}, collections: map[string]Collection{}, sessions: map[string]session{}}
}
func (d *Directory) Demo() bool { return d.demo }
func DefaultProfile(s domain.Settings) Profile {
	if s.PreferredPlatforms == nil {
		s.PreferredPlatforms = []string{}
	}
	return Profile{Theme: "system", Language: "en", PreferredPlatforms: s.PreferredPlatforms, DefaultPlatform: s.DefaultPlatform, ShowUntestedFirst: s.ShowUntestedFirst}
}
func (p Profile) Validate() error {
	if len(p.DisplayName) > 120 || (p.Language != "en" && p.Language != "de") || (p.Theme != "system" && p.Theme != "dark" && p.Theme != "light") {
		return fmt.Errorf("%w: invalid profile", domain.ErrInvalid)
	}
	return domain.ValidateSettings(&domain.Settings{PreferredPlatforms: p.PreferredPlatforms, DefaultPlatform: p.DefaultPlatform, ShowUntestedFirst: p.ShowUntestedFirst})
}
func (d *Directory) Snapshot() ([]Account, []Collection) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	a := []Account{}
	c := []Collection{}
	for _, v := range d.accounts {
		a = append(a, v)
	}
	for _, v := range d.collections {
		c = append(c, v)
	}
	return a, c
}

type Principal struct {
	Account
	allowed map[string]bool
}

func (p Principal) CanSee(id string) bool { return p.Role == "admin" || p.allowed[id] }
func (d *Directory) Resolve(key string) (Principal, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	s, ok := d.sessions[key]
	if !ok || !s.expires.After(time.Now()) {
		return Principal{}, false
	}
	a, ok := d.accounts[s.id]
	if !ok || a.Disabled {
		return Principal{}, false
	}
	p := Principal{a, map[string]bool{}}
	if a.Role != "admin" {
		for _, c := range d.collections {
			decision := c.Grants[a.ID]
			if decision == "" {
				continue
			}
			for _, id := range c.GameIDs {
				if _, exists := p.allowed[id]; !exists || decision == "deny" {
					p.allowed[id] = decision == "allow"
				}
			}
		}
	}
	return p, true
}

const Lifetime = 12 * time.Hour

func (d *Directory) Login(username, password string) (Account, string, bool) {
	d.mu.RLock()
	var a Account
	for _, u := range d.accounts {
		if u.Username == strings.ToLower(strings.TrimSpace(username)) {
			a = u
			break
		}
	}
	d.mu.RUnlock()
	if a.ID == "" || a.Disabled {
		return Account{}, "", false
	}
	if d.demo && a.hash == nil {
		if password != "" {
			return Account{}, "", false
		}
	} else if len(password) > 72 || bcrypt.CompareHashAndPassword(a.hash, []byte(password)) != nil {
		return Account{}, "", false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	current := d.accounts[a.ID]
	if current.Disabled || string(current.hash) != string(a.hash) {
		return Account{}, "", false
	}
	now := time.Now()
	for k, s := range d.sessions {
		if !s.expires.After(now) {
			delete(d.sessions, k)
		}
	}
	key := token()
	d.sessions[key] = session{a.ID, now.Add(Lifetime)}
	return current, key, true
}
func (d *Directory) Logout(key string) { d.mu.Lock(); defer d.mu.Unlock(); delete(d.sessions, key) }

var ErrConflict = errors.New("Record changed elsewhere. Review your draft.")
var usernamePattern = regexp.MustCompile("^[a-z0-9][a-z0-9_.-]{0,62}$")

func (d *Directory) PutAccount(ctx context.Context, actor string, a Account, password string) (Account, error) {
	a.Username = strings.ToLower(strings.TrimSpace(a.Username))
	if !usernamePattern.MatchString(a.Username) || (a.Role != "admin" && a.Role != "member" && a.Role != "curator") {
		return Account{}, fmt.Errorf("%w: invalid username or role", domain.ErrInvalid)
	}
	if a.Profile.PreferredPlatforms == nil {
		a.Profile.PreferredPlatforms = []string{}
	}
	if err := a.Profile.Validate(); err != nil {
		return Account{}, err
	}
	if password != "" || a.ID == "" {
		if len(password) < 12 || len(password) > 72 {
			return Account{}, fmt.Errorf("%w: password must be 12 to 72 bytes", domain.ErrInvalid)
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return Account{}, err
		}
		a.hash = hash
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, other := range d.accounts {
		if other.Username == a.Username && other.ID != a.ID {
			return Account{}, fmt.Errorf("%w: username already in use", domain.ErrInvalid)
		}
	}
	if a.ID == "" {
		a.ID = token()
	} else {
		old, ok := d.accounts[a.ID]
		if !ok {
			return Account{}, domain.ErrNotFound
		}
		if a.Revision != old.Revision {
			return Account{}, ErrConflict
		}
		if a.ID == actor && (old.Role != a.Role || a.Disabled) {
			return Account{}, fmt.Errorf("%w: cannot disable or change your own role", domain.ErrInvalid)
		}
		if password == "" {
			a.hash = old.hash
		}
	}
	a.Revision = token()
	if d.db != nil {
		profile, err := json.Marshal(a.Profile)
		if err != nil {
			return Account{}, err
		}
		err = d.commit(ctx, actor, "account.update", a.ID, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO accounts(id,username,role,disabled,profile,password_hash,revision) VALUES($1,$2,$3,$4,$5,$6,$7)
   ON CONFLICT(id) DO UPDATE SET username=$2,role=$3,disabled=$4,profile=$5,password_hash=$6,revision=$7`, a.ID, a.Username, a.Role, a.Disabled, profile, a.hash, a.Revision)
			return err
		})
		if err != nil {
			return Account{}, err
		}
	}
	if a.Disabled || password != "" || a.Role != d.accounts[a.ID].Role {
		for k, s := range d.sessions {
			if s.id == a.ID {
				delete(d.sessions, k)
			}
		}
	}
	d.accounts[a.ID] = a
	return a, nil
}
func (d *Directory) PutCollection(ctx context.Context, actor string, c Collection) (Collection, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" || len(c.Name) > 120 {
		return Collection{}, fmt.Errorf("%w: enter a collection name", domain.ErrInvalid)
	}
	if c.ID == "" {
		c.ID = token()
	} else if _, ok := d.collections[c.ID]; !ok {
		return Collection{}, domain.ErrNotFound
	}
	if old, ok := d.collections[c.ID]; ok && c.Revision != old.Revision {
		return Collection{}, ErrConflict
	}
	c.Revision = token()
	if c.GameIDs == nil {
		c.GameIDs = []string{}
	}
	if c.Grants == nil {
		c.Grants = map[string]string{}
	}
	for id, v := range c.Grants {
		if _, ok := d.accounts[id]; !ok || (v != "allow" && v != "deny") {
			return Collection{}, fmt.Errorf("%w: invalid grant", domain.ErrInvalid)
		}
	}
	if d.db != nil {
		err := d.commit(ctx, actor, "collection.update", c.ID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, "INSERT INTO collections(id,name,revision) VALUES($1,$2,$3) ON CONFLICT(id) DO UPDATE SET name=$2,revision=$3", c.ID, c.Name, c.Revision); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM collection_games WHERE collection_id=$1", c.ID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM collection_grants WHERE collection_id=$1", c.ID); err != nil {
				return err
			}
			for _, id := range c.GameIDs {
				if _, err := tx.ExecContext(ctx, "INSERT INTO collection_games VALUES($1,$2)", c.ID, id); err != nil {
					return err
				}
			}
			for id, v := range c.Grants {
				if _, err := tx.ExecContext(ctx, "INSERT INTO collection_grants VALUES($1,$2,$3)", c.ID, id, v); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return Collection{}, err
		}
	}
	d.collections[c.ID] = c
	return c, nil
}
func (d *Directory) commit(ctx context.Context, actor, action, target string, change func(*sql.Tx) error) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := change(tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO access_events(actor,action,target) VALUES($1,$2,$3)", actor, action, target); err != nil {
		return err
	}
	return tx.Commit()
}
func Open(ctx context.Context, db *sql.DB, initial string, settings domain.Settings) (*Directory, error) {
	d := New()
	d.db = db
	rows, err := db.QueryContext(ctx, "SELECT id,username,role,disabled,profile,password_hash,revision FROM accounts")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Account
		var p []byte
		if err := rows.Scan(&a.ID, &a.Username, &a.Role, &a.Disabled, &p, &a.hash, &a.Revision); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(p, &a.Profile); err != nil {
			return nil, err
		}
		d.accounts[a.ID] = a
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(d.accounts) == 0 {
		if initial == "" {
			return nil, errors.New("set ARCADE_INITIAL_PASSWORD for the first admin login")
		}
		if _, err := d.PutAccount(ctx, "bootstrap", Account{Username: "admin", Role: "admin", Profile: DefaultProfile(settings)}, initial); err != nil {
			return nil, err
		}
	}
	rows, err = db.QueryContext(ctx, `SELECT id,name,revision,
 COALESCE((SELECT json_agg(game_id) FROM collection_games WHERE collection_id=c.id),'[]'),
 COALESCE((SELECT json_object_agg(account_id,decision) FROM collection_grants WHERE collection_id=c.id),'{}') FROM collections c`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c Collection
		var games, grants []byte
		if err := rows.Scan(&c.ID, &c.Name, &c.Revision, &games, &grants); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(games, &c.GameIDs); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(grants, &c.Grants); err != nil {
			return nil, err
		}
		d.collections[c.ID] = c
	}
	return d, rows.Err()
}
func Demo(games []domain.Game, settings domain.Settings) *Directory {
	d := New()
	d.demo = true
	for _, name := range []string{"admin", "curator", "member", "guest"} {
		role := name
		if name == "guest" {
			role = "member"
		}
		d.accounts[name] = Account{Revision: token(), ID: name, Username: name, Role: role, Profile: DefaultProfile(settings)}
	}
	for i, name := range []string{"Family", "Friends", "Shared"} {
		grants := map[string]string{"curator": "allow"}
		if i != 1 {
			grants["member"] = "allow"
		}
		if i != 0 {
			grants["guest"] = "allow"
		}
		c := Collection{Revision: token(), ID: name, Name: name, Grants: grants, GameIDs: []string{}}
		for j, g := range games {
			if j%3 == i {
				c.GameIDs = append(c.GameIDs, g.ID)
			}
		}
		d.collections[name] = c
	}
	return d
}

// PostgreSQL handles the corresponding membership deletion via ON DELETE CASCADE.
func (d *Directory) ForgetGame(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for key, c := range d.collections {
		ids := []string{}
		for _, game := range c.GameIDs {
			if game != id {
				ids = append(ids, game)
			}
		}
		c.GameIDs = ids
		d.collections[key] = c
	}
}

// CanPlay checks current collection grants, including denials in overlapping groups.
func (d *Directory) CanPlay(p Principal, ids []string) bool {
	if p.Role == "admin" {
		return true
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	allow := false
	for _, id := range ids {
		switch d.collections[id].Grants[p.ID] {
		case "deny":
			return false
		case "allow":
			allow = true
		}
	}
	return allow
}
