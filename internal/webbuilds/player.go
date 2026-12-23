package webbuilds

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
)

// A stable label for a browser storage partition, never used for authorization.
// The build ID and account ID survive renames and source folder moves.
func (b Build) PlayerOrigin(account string) string {
	if !b.AccountOrigins {
		return b.Origin
	}
	u, err := url.Parse(b.Origin)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte("arcade-player-v1\x00" + b.ID + "\x00" + account))
	u.Host = "p-" + hex.EncodeToString(sum[:16]) + "." + u.Host
	return u.String()
}
func (b Build) MatchesHost(host string) bool {
	u, err := url.Parse(b.Origin)
	if err != nil || u.Host == "" {
		return false
	}
	if !b.AccountOrigins {
		return strings.EqualFold(host, u.Host)
	}
	label, base, found := strings.Cut(host, ".")
	if !found || !strings.EqualFold(base, u.Host) || len(label) != 34 || !strings.HasPrefix(label, "p-") {
		return false
	}
	_, err = hex.DecodeString(label[2:])
	return err == nil
}
