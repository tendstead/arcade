package webbuilds

import (
	"embed"
	"os"
	"path/filepath"
)

//go:embed demo/*
var assets embed.FS

// Demo is an original offline Canvas game with explicit save controls.
func Demo(dir, port string) (*Config, error) {
	for _, name := range []string{"index.html", "signal.js"} {
		body, err := assets.ReadFile("demo/" + name)
		if err != nil {
			return nil, err
		}
		if err = os.WriteFile(filepath.Join(dir, name), body, 0600); err != nil {
			return nil, err
		}
	}
	return &Config{Builds: []Build{{ID: "signal", Name: "Signal Catch", Dir: dir, Origin: "http://signal.localhost:" + port, SaveAdapter: "signal-v1", ManualSaves: true, AccountOrigins: true}}}, nil
}
