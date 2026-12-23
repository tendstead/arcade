package domain

import "time"

// WebGame is independent of downloadable distributions and their storage.
type WebGame struct {
	LegacyRuntime      string          `json:"legacy_runtime"`
	CompatibilityNotes string          `json:"compatibility_notes"`
	SaveLimitations    string          `json:"save_limitations"`
	ServerBackups      bool            `json:"server_backups"`
	ManualSaves        bool            `json:"manual_saves"`
	AccountOrigins     bool            `json:"account_origins"`
	ID                 string          `json:"id"`
	Title              string          `json:"title"`
	Description        string          `json:"description"`
	Controls           string          `json:"controls"`
	Saves              string          `json:"saves"`
	Checks             map[string]bool `json:"checks"`
	BuildID            string          `json:"build_id"`
	URL                string          `json:"url"`
	Collections        []string        `json:"collections"`
	Published          bool            `json:"published"`
	Updated            time.Time       `json:"updated_at"`
}
