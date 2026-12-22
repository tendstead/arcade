package sources

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"arcade/internal/domain"
	"golang.org/x/crypto/ssh"
)

// Vault is owned by a single Arcade process. Each atomic record holds a
// dedicated key and its binding. Only public metadata crosses the API.
type Vault struct {
	mu      sync.RWMutex
	dir     string
	records map[string]record
}
type record struct {
	Profile Profile
	Key     []byte
}

func (v *Vault) get(id string) (Profile, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	r, ok := v.records[id]
	return r.Profile, ok
}
func (c *Config) AllProfiles() []Profile {
	out := []Profile{}
	if c == nil {
		return out
	}
	out = append(out, c.Profiles...)
	if v := c.Managed; v != nil {
		v.mu.RLock()
		defer v.mu.RUnlock()
		for _, r := range v.records {
			out = append(out, r.Profile)
		}
	}
	return out
}
func OpenVault(dir string, exposed ...string) (*Vault, error) {
	info, err := os.Lstat(dir)
	if !filepath.IsAbs(dir) || err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, errors.New("expected an existing private absolute directory (0700)")
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	if err = CheckSecretLocation(real, exposed...); err != nil {
		return nil, err
	}
	v := &Vault{dir: real, records: make(map[string]record)}
	entries, err := os.ReadDir(real)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
			return nil, errors.New("expected private records (0600)")
		}
		data, err := os.ReadFile(filepath.Join(real, e.Name()))
		if err != nil {
			return nil, err
		}
		var r record
		if json.Unmarshal(data, &r) != nil || r.Profile.ID+".json" != e.Name() || !r.Profile.Managed || r.prepare() != nil {
			return nil, errors.New("invalid managed profile")
		}
		v.records[r.Profile.ID] = r
	}
	return v, nil
}
func (r *record) prepare() error {
	p := &r.Profile
	p.Name = strings.TrimSpace(p.Name)
	_, err := base64.RawStdEncoding.Strict().DecodeString(strings.TrimPrefix(p.Fingerprint, "SHA256:"))
	if !strings.HasPrefix(p.Fingerprint, "SHA256:") || len(p.Fingerprint) != 50 || err != nil {
		return fmt.Errorf("%w: enter the verified SHA256 host fingerprint", domain.ErrInvalid)
	}
	if p.Name == "" || p.User == "" || p.Host == "" || p.Port < 1 || p.Port > 65535 || strings.ContainsAny(p.Host+p.User, " /@\t\r\n\x00") || strings.Contains(p.Host, ":") && net.ParseIP(p.Host) == nil || !path.IsAbs(p.BasePath) || strings.ContainsAny(p.BasePath, "\\\x00\r\n") || len(r.Key) != ed25519.SeedSize {
		return fmt.Errorf("%w: check name, host, port, user and absolute SFTP directory", domain.ErrInvalid)
	}
	p.BasePath = path.Clean(p.BasePath)
	p.signer, err = ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(r.Key))
	if err != nil {
		return err
	}
	p.PublicKey = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(p.signer.PublicKey())))
	return nil
}
func (v *Vault) Create(p Profile) (Profile, error) {
	p.ID = "ssh-" + rand.Text()
	p.Managed = true
	seed := make([]byte, ed25519.SeedSize)
	rand.Read(seed)
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.put(record{Profile: p, Key: seed})
}
func (v *Vault) Update(id, name, pin string) (Profile, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	r, ok := v.records[id]
	if !ok {
		return Profile{}, domain.ErrNotFound
	}
	r.Profile.Name = name
	r.Profile.Fingerprint = pin
	return v.put(r)
}
func (v *Vault) put(r record) (Profile, error) {
	if err := r.prepare(); err != nil {
		return Profile{}, err
	}
	f, err := os.CreateTemp(v.dir, ".profile-*")
	if err != nil {
		return Profile{}, err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(r)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(v.dir, r.Profile.ID+".json"))
	}
	if err != nil {
		return Profile{}, err
	}
	v.records[r.Profile.ID] = r
	return r.Profile, nil
}
func (v *Vault) Delete(id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, ok := v.records[id]; !ok {
		return domain.ErrNotFound
	}
	if err := os.Remove(filepath.Join(v.dir, id+".json")); err != nil {
		return err
	}
	delete(v.records, id)
	return nil
}

// CheckSecretLocation prevents operator secrets from becoming downloadable.
func CheckSecretLocation(location string, exposed ...string) error {
	real, err := filepath.EvalSymlinks(location)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(real) {
		return errors.New("expected an absolute secret location")
	}
	for _, root := range exposed {
		abs, err := filepath.Abs(root)
		if err != nil {
			return err
		}
		if resolved, e := filepath.EvalSymlinks(abs); e == nil {
			abs = resolved
		} else if !os.IsNotExist(e) {
			return e
		}
		rel, err := filepath.Rel(abs, real)
		if err != nil || rel == "." || filepath.IsLocal(rel) {
			return errors.New("secret location inside a served root")
		}
	}

	return nil
}
