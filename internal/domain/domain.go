// Package domain holds the catalog model and pure validation rules.
// It has no I/O: stores and HTTP handlers depend on it, never the reverse.
package domain

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Kinds of distribution a game may have. A distribution is one preserved
// copy / source; a game may have many, and none implies another is playable.
const (
	KindInstaller  = "installer"  // run the installer
	KindArchive    = "archive"    // extract and play
	KindImage      = "image"      // mount the disc image
	KindInstalled  = "installed"  // existing installation, may lack dependencies
	KindExecutable = "executable" // standalone executable
	KindDirectory  = "directory"  // a folder of files
	KindUnknown    = "unknown"
)

const (
	PlatformWine    = "wine"
	PlatformProton  = "proton"
	PlatformLutris  = "lutris"
	PlatformWindows = "windows"
)

// OSPlatforms are target operating systems / devices. They are distinct
// from runners (wine/proton/lutris) used in compatibility reports.
const (
	OSLinux   = "linux"
	OSWindows = "windows"
	OSAndroid = "android"
	OSWeb     = "web"
	OSMacOS   = "macos"
)

var OSPlatforms = []string{OSLinux, OSWindows, OSAndroid, OSWeb, OSMacOS}

const (
	ResultUntested = "untested"
	ResultFailed   = "failed"
	ResultLaunches = "launches"
	ResultPlayable = "playable"
	ResultVerified = "verified"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid input")
)

type Personal struct {
	Favourite bool   `json:"favourite"`
	Rating    int    `json:"rating"`
	Acquired  string `json:"acquired"`
}
type Game struct {
	Personal        *Personal         `json:"personal,omitempty"`
	Completed       int               `json:"completed,omitempty"`
	Artwork         map[string]string `json:"artwork,omitempty"`
	MetadataCleared int               `json:"-"`
	// Compatibility summarizes recorded results across copies for list cards only.
	Compatibility string   `json:"compatibility,omitempty"`
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Year          *int     `json:"year,omitempty"`
	Developer     string   `json:"developer,omitempty"`
	Publisher     string   `json:"publisher,omitempty"`
	Genre         string   `json:"genre,omitempty"`
	Description   string   `json:"description,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	// Demo-only optional display fields. CoverURL must be internal /art/*.svg
	// artwork; Rating/VoteCount are only shown when present (never inferred).
	CoverURL  string    `json:"cover_url,omitempty"`
	Rating    *float64  `json:"rating,omitempty"`
	VoteCount *int      `json:"vote_count,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// GuideLink is a safe http(s) reference for a distribution guide.
type GuideLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type Distribution struct {
	Guide
	GuideRevision string            `json:"guide_revision,omitempty"`
	Progress      map[string][]bool `json:"progress,omitempty"`
	Availability  string            `json:"availability,omitempty"`
	PartialBytes  *int64            `json:"partial_bytes,omitempty"`
	Sample        string            `json:"-"`
	ObservedMtime int64             `json:"-"`

	ID                 string      `json:"id"`
	GameID             string      `json:"game_id"`
	Label              string      `json:"label"`
	Kind               string      `json:"kind"`
	RelPath            string      `json:"rel_path"`
	SizeBytes          *int64      `json:"size_bytes,omitempty"` // nil = unknown, shown honestly
	Version            string      `json:"version,omitempty"`
	PatchNotes         string      `json:"patch_notes,omitempty"`
	ModNotes           string      `json:"mod_notes,omitempty"`
	Checklist          []string    `json:"checklist,omitempty"`      // install/run steps
	ChecklistDone      []bool      `json:"checklist_done,omitempty"` // parallel to Checklist
	Runtime            string      `json:"runtime,omitempty"`        // e.g. "Wine 9.0", "Proton 9.0-4"
	KnownIssues        string      `json:"known_issues,omitempty"`
	CompatibilityNotes string      `json:"compatibility_notes,omitempty"`
	Links              []GuideLink `json:"links,omitempty"`
	Notes              string      `json:"notes,omitempty"`
	SourceID           string      `json:"source_id,omitempty"`    // Pass 2: source this distribution was discovered in; empty = manual
	WebURL             string      `json:"web_url,omitempty"`      // Pass 3: explicit external HTTPS game link (never local/offline)
	WebBuildID         string      `json:"web_build_id,omitempty"` // Pass 3: operator-configured local web build id; empty = none
	CreatedAt          time.Time   `json:"created_at"`
	UpdatedAt          time.Time   `json:"updated_at"`
}

// Source kinds.
const (
	SourceLocal = "local"
	SourceSFTP  = "sftp"
)

// Source is a named, user-selected location inside an operator-allowlisted
// root (local) or SSH profile base path (sftp). Subpath is relative to that
// root/base; the root/profile itself is never user-supplied.
type Source struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"` // local | sftp
	RootID    string    `json:"root_id,omitempty"`
	ProfileID string    `json:"profile_id,omitempty"`
	Subpath   string    `json:"subpath,omitempty"` // safe relative path, "" = root/base itself
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func ValidateSource(s *Source) error {
	s.Name = CleanTitle(s.Name)
	if s.Name == "" {
		return fmt.Errorf("%w: source name is required", ErrInvalid)
	}
	if s.Kind != SourceLocal && s.Kind != SourceSFTP {
		return fmt.Errorf("%w: unknown source kind %q", ErrInvalid, s.Kind)
	}
	if s.Kind == SourceLocal && s.RootID == "" {
		return fmt.Errorf("%w: local source needs a root", ErrInvalid)
	}
	if s.Kind == SourceSFTP && s.ProfileID == "" {
		return fmt.Errorf("%w: sftp source needs a profile", ErrInvalid)
	}
	if s.Subpath != "" {
		if err := ValidateRelPath(s.Subpath); err != nil {
			return err
		}
	}
	return nil
}

// Settings holds visible, non-secret platform preferences.
type Settings struct {
	PreferredPlatforms []string `json:"preferred_platforms"`
	DefaultPlatform    string   `json:"default_platform,omitempty"`
	ShowUntestedFirst  bool     `json:"show_untested_first"`
	// Pass 3: metadata lookup is opt-in and offline by default.
	MetadataAuto     bool   `json:"metadata_auto"`
	MetadataEnabled  bool   `json:"metadata_enabled"`
	MetadataProvider string `json:"metadata_provider,omitempty"`
	// WebGamesEnabled is a default-off operator opt-in. When false, Web Games
	// navigation/actions/inputs are hidden; existing web data is preserved.
	WebGamesEnabled bool `json:"web_games_enabled"`
}

// InventoryRow is one distribution joined with its game, for the Inventory view.
type InventoryRow struct {
	HasPlayable bool   `json:"-"`
	SourceName  string `json:"source_name,omitempty"`
	Distribution
	GameTitle   string `json:"game_title"`
	Status      string `json:"status"` // untested | failed | launches | playable | verified | mixed
	ReportCount int    `json:"report_count"`
}

type Report struct {
	MethodID       string    `json:"method_id"`
	MethodName     string    `json:"method_name"`
	Version        string    `json:"version,omitempty"`
	Runner         string    `json:"runner"`
	AuthorID       string    `json:"author_id,omitempty"`
	ID             string    `json:"id"`
	DistributionID string    `json:"distribution_id"`
	Platform       string    `json:"platform"`
	Runtime        string    `json:"runtime,omitempty"` // e.g. "Wine 9.0", "Proton 9.0-4"
	Result         string    `json:"result"`
	TestedOn       time.Time `json:"tested_on"`
	Notes          string    `json:"notes,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

type GameDetail struct {
	Game          Game           `json:"game"`
	Distributions []Distribution `json:"distributions"`
	Reports       []Report       `json:"reports"` // all reports for this game's distributions
}

type Summary struct {
	Games            int   `json:"games"`
	Distributions    int   `json:"distributions"`
	KnownSizeBytes   int64 `json:"known_size_bytes"`
	UnknownSizeCount int   `json:"unknown_size_count"`
	UntestedCount    int   `json:"untested_count"` // distributions with no reports
	ReportCount      int   `json:"report_count"`
	PlayableCount    int   `json:"playable_count"` // distributions with >=1 playable/verified report
}

// CleanTitle trims and collapses whitespace; titles are displayed as entered.
func CleanTitle(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// ValidateRelPath accepts only safe, relative, slash-separated paths.
// Rejects absolute paths, "..", backslashes, NUL, empty segments and drive letters.
// It never touches the filesystem.
func ValidateRelPath(p string) error {
	if p == "" {
		return fmt.Errorf("%w: path is required", ErrInvalid)
	}
	if strings.ContainsAny(p, "\\\x00") {
		return fmt.Errorf("%w: path must use forward slashes only", ErrInvalid)
	}
	if strings.HasPrefix(p, "/") || len(p) >= 2 && p[1] == ':' {
		return fmt.Errorf("%w: path must be relative", ErrInvalid)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("%w: path contains unsafe segment %q", ErrInvalid, seg)
		}
	}
	return nil
}

func validKind(k string) bool {
	switch k {
	case KindInstaller, KindArchive, KindImage, KindInstalled, KindExecutable, KindDirectory, KindUnknown:
		return true
	}
	return false
}
func validPlatform(p string) bool {
	switch p {
	case PlatformWine, PlatformProton, PlatformLutris, PlatformWindows:
		return true
	}
	return false
}
func validResult(r string) bool {
	switch r {
	case ResultUntested, ResultFailed, ResultLaunches, ResultPlayable, ResultVerified:
		return true
	}
	return false
}

func ValidateGame(g *Game) error {
	g.Personal = nil
	g.Completed = 0
	g.Compatibility = ""
	g.Artwork = nil
	g.Title = CleanTitle(g.Title)
	if g.Title == "" {
		return fmt.Errorf("%w: title is required", ErrInvalid)
	}
	if g.Year != nil && (*g.Year < 1950 || *g.Year > 2100) {
		return fmt.Errorf("%w: year out of range", ErrInvalid)
	}
	if g.CoverURL != "" {
		if err := ValidateCoverURL(g.CoverURL); err != nil {
			return err
		}
	}
	if g.Rating != nil && (*g.Rating < 0 || *g.Rating > 10) {
		return fmt.Errorf("%w: rating must be between 0 and 10", ErrInvalid)
	}
	if g.VoteCount != nil && *g.VoteCount < 0 {
		return fmt.Errorf("%w: vote count must not be negative", ErrInvalid)
	}
	g.Tags = dedupeClean(g.Tags)
	return nil
}

// ValidateCoverURL accepts only internal, same-origin artwork under /art/
// ending in .svg. Remote URLs, traversal and other paths are rejected.
func ValidateCoverURL(raw string) error {
	if !strings.HasPrefix(raw, "/art/") || !strings.HasSuffix(raw, ".svg") ||
		strings.ContainsAny(raw, "\\\x00") || strings.Contains(raw, "..") ||
		strings.Contains(raw, "//") {
		return fmt.Errorf("%w: cover artwork must be an internal /art/*.svg path", ErrInvalid)
	}
	name := strings.TrimSuffix(strings.TrimPrefix(raw, "/art/"), ".svg")
	if name == "" || strings.Contains(name, "/") {
		return fmt.Errorf("%w: cover artwork must be a single /art/*.svg file", ErrInvalid)
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return fmt.Errorf("%w: invalid cover artwork name", ErrInvalid)
		}
	}
	return nil
}

func ValidateDistribution(d *Distribution) error {
	d.Label = CleanTitle(d.Label)
	if d.Label == "" {
		return fmt.Errorf("%w: distribution label is required", ErrInvalid)
	}
	if !validKind(d.Kind) {
		return fmt.Errorf("%w: unknown distribution kind %q", ErrInvalid, d.Kind)
	}
	if err := ValidateRelPath(d.RelPath); err != nil {
		return err
	}
	if d.SizeBytes != nil && *d.SizeBytes < 0 {
		return fmt.Errorf("%w: size must not be negative", ErrInvalid)
	}
	if err := d.validateGuide(); err != nil {
		return err
	}
	if d.WebURL != "" {
		if err := ValidateWebURL(d.WebURL); err != nil {
			return err
		}
	}
	if d.WebBuildID != "" && !validWebBuildID(d.WebBuildID) {
		return fmt.Errorf("%w: invalid web build id %q", ErrInvalid, d.WebBuildID)
	}
	for i := range d.Links {
		d.Links[i].Label = CleanTitle(d.Links[i].Label)
		d.Links[i].URL = strings.TrimSpace(d.Links[i].URL)
		if d.Links[i].Label == "" || d.Links[i].URL == "" {
			return fmt.Errorf("%w: guide links need a label and URL", ErrInvalid)
		}
		if err := ValidateGuideURL(d.Links[i].URL); err != nil {
			return err
		}
	}
	return nil
}

// ValidateWebURL allows only https URLs without embedded credentials.
// External game links are never treated as local/offline builds.
func ValidateWebURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return fmt.Errorf("%w: web links must be https URLs without credentials", ErrInvalid)
	}
	return nil
}

func validWebBuildID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// ValidateGuideURL allows only http(s) URLs without embedded credentials.
func ValidateGuideURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return fmt.Errorf("%w: guide links must be http(s) URLs without credentials", ErrInvalid)
	}
	return nil
}

func validOSPlatform(p string) bool {
	for _, v := range OSPlatforms {
		if v == p {
			return true
		}
	}
	return false
}

func ValidateSettings(s *Settings) error {
	seen := map[string]bool{}
	var out []string
	for _, p := range s.PreferredPlatforms {
		if !validOSPlatform(p) {
			return fmt.Errorf("%w: unknown platform %q", ErrInvalid, p)
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	s.PreferredPlatforms = out
	if s.DefaultPlatform != "" && !validOSPlatform(s.DefaultPlatform) {
		return fmt.Errorf("%w: unknown default platform %q", ErrInvalid, s.DefaultPlatform)
	}
	if !s.MetadataEnabled {
		s.MetadataAuto = false
	}
	switch s.MetadataProvider {
	case "", "wikidata", "igdb", "combined":
	default:
		return fmt.Errorf("%w: unknown metadata provider %q", ErrInvalid, s.MetadataProvider)
	}
	if s.MetadataEnabled && s.MetadataProvider == "" {
		return fmt.Errorf("%w: enabling metadata lookup needs a provider", ErrInvalid)
	}
	return nil
}

// BestStatus returns the best (highest-ranked) report result, or untested.
func BestStatus(results []string) string {
	rank := map[string]int{ResultUntested: 0, ResultFailed: 1, ResultLaunches: 2, ResultPlayable: 3, ResultVerified: 4}
	best, bestRank := ResultUntested, -1
	for _, r := range results {
		if rank[r] > bestRank {
			best, bestRank = r, rank[r]
		}
	}
	return best
}

func ValidateReport(r *Report) error {
	if r.Runner == "" && validPlatform(r.Platform) && r.Platform != "windows" {
		r.Runner = r.Platform
		r.Platform = "unknown"
	}
	if r.Runner == "" {
		r.Runner = "native"
	}
	if !validOSPlatform(r.Platform) && r.Platform != "unknown" {
		return fmt.Errorf("%w: unknown OS", ErrInvalid)
	}
	switch r.Runner {
	case "native", "wine", "proton", "lutris", "dosbox", "other":
	default:
		return fmt.Errorf("%w: unknown runner", ErrInvalid)
	}
	if r.MethodID == "" {
		r.MethodID = "default"
	}
	if r.MethodName == "" {
		r.MethodName = "Default method"
	}
	if !validResult(r.Result) {
		return fmt.Errorf("%w: unknown result %q", ErrInvalid, r.Result)
	}
	if r.TestedOn.IsZero() {
		r.TestedOn = time.Now().UTC()
	}
	return nil
}

// dedupePreserve cleans and dedupes without reordering (for ordered steps).
func dedupePreserve(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		s = strings.Join(strings.Fields(s), " ")
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func dedupeClean(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		s = strings.Join(strings.Fields(s), " ")
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// SortKey orders titles alphabetically, ignoring leading articles.
func SortKey(title string) string {
	t := strings.ToLower(CleanTitle(title))
	for _, art := range []string{"the ", "a ", "an "} {
		if strings.HasPrefix(t, art) {
			t = strings.TrimPrefix(t, art)
			break
		}
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' {
			return r
		}
		return ' '
	}, t)
}

// KindLabel is a human label for a distribution kind.
func KindLabel(k string) string {
	switch k {
	case KindInstaller:
		return "Run installer"
	case KindArchive:
		return "Extract and play"
	case KindImage:
		return "Mount image"
	case KindInstalled:
		return "Existing installation"
	case KindExecutable:
		return "Standalone executable"
	case KindDirectory:
		return "Directory"
	default:
		return "Unknown"
	}
}

// PathBase returns the final segment of a safe relative path (display only).
func PathBase(p string) string { return path.Base(p) }
