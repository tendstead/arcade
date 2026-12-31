// Command arcade serves the Tendstead Arcade catalog API and, when built,
// the static web frontend from web/dist. Demo mode uses an in-memory store
// seeded with synthetic examples only; only temporary example files are served.
package main

import (
	"github.com/tendstead/backend/metrics"

	"archive/zip"
	"bytes"
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"arcade/internal/access"
	"arcade/internal/domain"
	"arcade/internal/httpapi"
	"arcade/internal/metadata"
	"arcade/internal/sources"
	"arcade/internal/store"
	"arcade/internal/webbuilds"
	"net"
)

var syntheticMetadata string // set only by the isolated Docker test build
func main() {
	addr := flag.String("addr", envOr("ADDR", "127.0.0.1:8080"), "listen address")
	demo := flag.Bool("demo", false, "in-memory store with synthetic seed data")
	flag.Parse()

	ctx := context.Background()
	var st store.Store
	var directory *access.Directory
	switch {
	case *demo:
		host, _, err := net.SplitHostPort(*addr)
		if err != nil || !net.ParseIP(host).IsLoopback() {
			log.Fatal("demo requires a loopback address")
		}
		st = store.NewMemory()
		if err := seed(ctx, st); err != nil {
			log.Fatal(err)
		}
		games, _ := st.ListGames(ctx, "")
		settings, _ := st.GetSettings(ctx)
		directory = access.Demo(games, settings)
		log.Print("demo mode: in-memory store, synthetic data only")
	case os.Getenv("DATABASE_URL") != "":
		ps, err := store.OpenPostgres(ctx, os.Getenv("DATABASE_URL"))
		if err != nil {
			log.Fatalf("postgres: %v", err)
		}
		defer ps.Close()
		directory, err = ps.OpenDirectory(ctx, os.Getenv("ARCADE_INITIAL_PASSWORD"))
		if err != nil {
			log.Fatal(err)
		}
		st = ps
	default:
		log.Fatal("set -demo for the local prototype, or DATABASE_URL for PostgreSQL")
	}

	// Operator storage configuration (Pass 2). Default-deny when unset.
	cfg := &sources.Config{}
	if raw := os.Getenv("ARCADE_ALLOWED_ROOTS"); !*demo && raw != "" {
		roots, err := sources.ParseRoots(raw)
		if err != nil {
			log.Fatalf("ARCADE_ALLOWED_ROOTS: %v", err)
		}
		cfg.Roots = roots
		log.Printf("allowlisted roots: %d", len(roots))
	}
	if p := os.Getenv("ARCADE_SSH_PROFILES"); !*demo && p != "" {
		profiles, err := sources.LoadProfiles(p)
		if err != nil {
			log.Fatalf("ARCADE_SSH_PROFILES: %v", err)
		}
		cfg.Profiles = profiles
		log.Printf("ssh profiles: %d", len(profiles))
	}

	// Pass 3: operator-configured local web builds on a separate origin.
	var builds *webbuilds.Config
	webAddr := envOr("ARCADE_WEB_ADDR", "127.0.0.1:8081")
	if p := os.Getenv("ARCADE_WEB_BUILDS"); !*demo && p != "" {
		b, err := webbuilds.Load(p)
		if err != nil {
			log.Fatalf("ARCADE_WEB_BUILDS: %v", err)
		}
		builds = b
		log.Printf("web builds: %d", len(b.Builds))
	}

	if !*demo {
		exposed := []string{"web/dist"}
		for _, root := range cfg.Roots {
			exposed = append(exposed, root.Path)
		}
		if err := builds.SeparateRoots(exposed); err != nil {
			log.Fatal(err)
		}
		if builds != nil {
			for _, build := range builds.Builds {
				exposed = append(exposed, build.Dir)
			}
		}
		if file := os.Getenv("ARCADE_IGDB_TOKEN_FILE"); file != "" && syntheticMetadata != "yes" {
			if err := sources.CheckSecretLocation(file, exposed...); err != nil {
				log.Fatal("ARCADE_IGDB_TOKEN_FILE must be an existing private file outside served roots")
			}
		}
		if dir := os.Getenv("ARCADE_SSH_DIR"); dir != "" {
			vault, err := sources.OpenVault(dir, exposed...)
			if err != nil {
				log.Fatalf("ARCADE_SSH_DIR: %v", err)
			}
			cfg.Managed = vault
		}
	}
	if *demo {
		dir, err := os.MkdirTemp("", "arcade-example-*")
		if err != nil {
			log.Fatal(err)
		}
		defer os.RemoveAll(dir)
		if err = os.Mkdir(filepath.Join(dir, "Library"), 0700); err != nil {
			log.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "Library", "Example.txt"), []byte("Synthetic Arcade fixture"), 0600); err != nil {
			log.Fatal(err)
		}
		if err = demoCopies(filepath.Join(dir, "Library")); err != nil {
			log.Fatal(err)
		}
		cfg.Roots = []sources.Root{{ID: "demo", Path: dir}}
		webDir, err := os.MkdirTemp("", "arcade-build-*")
		if err != nil {
			log.Fatal(err)
		}
		defer os.RemoveAll(webDir)
		host, port, err := net.SplitHostPort(webAddr)
		if err != nil || !net.ParseIP(host).IsLoopback() {
			log.Fatal("Demo games require loopback")
		}
		builds, err = webbuilds.Demo(webDir, port)
		if err != nil {
			log.Fatal(err)
		}
		if err = st.PutWebGame(ctx, domain.WebGame{ID: "signal", Title: "Signal Catch", BuildID: "signal", Description: "Catch the pulse and build a streak in this offline timing game.", Controls: "Tap or press Space", Saves: "localStorage", Checks: map[string]bool{}, Collections: []string{"Family"}, Updated: time.Now().UTC()}, false); err != nil {
			log.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "Library", "Second copy.txt"), []byte("Synthetic Arcade fixture"), 0600); err != nil {
			log.Fatal(err)
		}
		example, err := st.CreateSource(ctx, domain.Source{Name: "Example library", Kind: domain.SourceLocal, RootID: "demo", Subpath: "Library", Enabled: true})
		if err != nil {
			log.Fatal(err)
		}
		// Sparse synthetic payload for trying native downloads at a visible speed.
		file, err := os.Create(filepath.Join(dir, "Library", "Signal demo.bin"))
		if err != nil {
			log.Fatal(err)
		}
		if err = file.Truncate(32 << 20); err != nil {
			log.Fatal(err)
		}
		if err = file.Close(); err != nil {
			log.Fatal(err)
		}
		games, err := st.ListGames(ctx, "Alpine Signal")
		if err != nil || len(games) != 1 {
			log.Fatal("Missing synthetic game")
		}
		if _, err = st.AddDistribution(ctx, domain.Distribution{GameID: games[0].ID, SourceID: example.ID, Label: "Transfer demo", Kind: domain.KindUnknown, RelPath: "Signal demo.bin", SizeBytes: int64Ptr(32 << 20)}); err != nil {
			log.Fatal(err)
		}

	}
	mux := http.NewServeMux()
	api := httpapi.New(st)
	api.Access = directory
	api.Sources = cfg
	api.SyntheticMetadata = *demo || syntheticMetadata == "yes"
	api.Metadata = metadata.NewQueue(st, metadata.Providers(api.SyntheticMetadata))
	if err := api.Metadata.Start(ctx); err != nil {
		log.Fatal(err)
	}
	api.WebBuilds = builds
	mux.Handle("/api/", api.Handler())
	// Support opening navigation links in a new tab as well as hash navigation.
	for _, path := range []string{"/inventory", "/settings", "/downloads", "/statistics", "/web-games"} {
		mux.Handle("GET "+path, http.RedirectHandler("/#"+path, http.StatusFound))
	}
	if dir := filepath.Join("web", "dist"); dirExists(dir) {
		mux.Handle("/", api.Frontend(http.FileServer(http.Dir(dir))))
		log.Print("serving web/dist")
	}
	if builds != nil {

		go func() {
			log.Printf("web builds listening on %s (isolated origin, no catalog API)", webAddr)
			if err := http.ListenAndServe(webAddr, api.PlayHandler()); err != nil {
				log.Printf("web builds server stopped: %v", err)
			}
		}()
	}
	log.Printf("listening on %s", *addr)
	srv := &http.Server{Addr: *addr, Handler: mux}
	stopMetrics := metrics.Attach(srv, os.Getenv("TENDSTEAD_METRICS_ADDR"))
	errServe := srv.ListenAndServe()
	stopMetrics()
	log.Fatal(errServe)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
func dirExists(p string) bool { info, err := os.Stat(p); return err == nil && info.IsDir() }

func seed(ctx context.Context, st store.Store) error {
	type seedGame struct {
		title, dev, genre, desc, cover string
		year                           int
		rating                         *float64
		votes                          *int
	}
	f := func(v float64) *float64 { return &v }
	vi := func(v int) *int { return &v }
	games := []seedGame{
		{"Empire Earth", "Stainless Steel Studios", "Strategy", "Synthetic demo entry. Real-time strategy classic.", "/art/empire.svg", 2000, nil, nil},
		{"Civilization II", "MicroProse", "Strategy", "Synthetic demo entry. Turn-based strategy classic.", "/art/civ.svg", 1996, nil, nil},
		{"Alpine Signal", "Synthetic Studio", "Adventure", "Trace a faint radio signal through the mountain passes before a storm cuts off the valley.", "/art/alpine.svg", 2021, f(8.4), vi(128)},
		{"Orbital Drift", "Synthetic Studio", "Space", "Chart a route between scattered space stations on a dwindling fuel supply.", "/art/orbit.svg", 2022, f(7.9), vi(96)},
		{"Neon Circuit", "Synthetic Studio", "Racing", "Race the night circuit through a city lit by neon.", "/art/neon.svg", 2020, f(8.1), vi(210)},
		{"Tidal Depths", "Synthetic Studio", "Ocean", "Follow the tide into submerged caverns and map the ocean floor.", "/art/ocean.svg", 2019, f(7.2), vi(54)},
		{"Pine Hollow", "Synthetic Studio", "Forest", "Follow a trail of lanterns to an abandoned lookout in the pines.", "/art/pine.svg", 2023, f(8.8), vi(173)},
		{"Dune Relay", "Synthetic Studio", "Desert", "Carry a fragile transmitter across the desert before sunset.", "/art/dune.svg", 2018, f(6.9), vi(41)},
	}
	ids := map[string]string{}
	for _, g := range games {
		created, err := st.CreateGame(ctx, domain.Game{Title: g.title, Year: intPtr(g.year), Developer: g.dev, Genre: g.genre, Description: g.desc, CoverURL: g.cover, Rating: g.rating, VoteCount: g.votes, Tags: []string{"demo"}})
		if err != nil {
			return err
		}
		ids[g.title] = created.ID
	}
	add := func(title, label, kind, rel string, size *int64, checklist []string) (domain.Distribution, error) {
		return st.AddDistribution(ctx, domain.Distribution{GameID: ids[title], Label: label, Kind: kind, RelPath: rel, SizeBytes: size, Checklist: checklist})
	}
	d1, err := add("Empire Earth", "Original installer", domain.KindInstaller, "Library/Empire Earth/empire-earth-setup.exe", int64Ptr(450_000_000), []string{"Run installer", "Apply patch", "Test launch"})
	if err != nil {
		return err
	}
	if _, err := add("Empire Earth", "Disc image", domain.KindImage, "Preservation/Empire Earth/disc1.iso", nil, nil); err != nil {
		return err
	}
	d2, err := add("Civilization II", "Archive", domain.KindArchive, "Library/Civilization II/civ2.zip", int64Ptr(120_000_000), []string{"Extract", "Run civ2.exe"})
	if err != nil {
		return err
	}
	fictional := []struct{ title, label, kind, rel string }{
		{"Alpine Signal", "Portable archive", domain.KindArchive, "Library/Alpine Signal/alpine-signal.zip"},
		{"Orbital Drift", "Installer", domain.KindInstaller, "Library/Orbital Drift/orbital-drift-setup.exe"},
		{"Neon Circuit", "Installed copy", domain.KindInstalled, "Library/Neon Circuit/game"},
		{"Tidal Depths", "Disc image", domain.KindImage, "Preservation/Tidal Depths/disc1.iso"},
		{"Pine Hollow", "Standalone executable", domain.KindExecutable, "Library/Pine Hollow/pine-hollow.exe"},
		{"Dune Relay", "Directory", domain.KindDirectory, "Library/Dune Relay/game"},
	}
	for i, fd := range fictional {
		if fd.title == "Alpine Signal" {
			d, err := st.AddDistribution(ctx, domain.Distribution{GameID: ids[fd.title], Label: fd.label, Kind: fd.kind, RelPath: fd.rel, SizeBytes: int64Ptr(80000000), Version: "1.2", Runtime: "Windows", Checklist: []string{"Extract the archive into a writable folder", "Keep the Data folder beside Signal.exe"}, KnownIssues: "Switch to windowed mode if the screen stays black.", Guide: domain.Guide{MethodName: "Portable", RunSteps: []string{"Open Signal.exe", "Select a new profile"}, Methods: []domain.GuideMethod{{ID: "wine", Name: "Wine", Runtime: "Wine 9", Checklist: []string{"Extract the archive", "Create a separate Wine prefix"}, RunSteps: []string{"Open Signal.exe with Wine"}}}}})
			if err != nil {
				return err
			}
			for _, r := range []domain.Report{
				{Platform: "linux", Runner: "wine", Runtime: "Wine 9", MethodID: "wine", MethodName: "Wine", Result: domain.ResultPlayable, Notes: "Windowed mode works."},
				{Platform: "windows", Runner: "native", MethodID: "default", MethodName: "Portable", Result: domain.ResultFailed, Notes: "Black screen in fullscreen mode."},
			} {
				r.DistributionID = d.ID
				r.TestedOn = time.Now().UTC()
				r.Version = d.Version
				if _, err := st.AddReport(ctx, r); err != nil {
					return err
				}
			}
			if _, err := st.AddDistribution(ctx, domain.Distribution{GameID: ids[fd.title], Label: "Summit expansion", Kind: domain.KindInstaller, RelPath: "Library/Alpine Signal/summit.exe", Checklist: []string{"Install the base game first", "Choose the same installation folder"}, Guide: domain.Guide{Role: "expansion"}}); err != nil {
				return err
			}
			continue
		}
		if _, err := add(fd.title, fd.label, fd.kind, fd.rel, int64Ptr(int64(80_000_000+i*10_000_000)), []string{"Extract or run", "Test launch"}); err != nil {
			return err
		}
	}
	if _, err := st.AddReport(ctx, domain.Report{DistributionID: d1.ID, Platform: domain.PlatformLutris, Runtime: "Wine 9.0", Result: domain.ResultPlayable, TestedOn: time.Now().UTC().AddDate(0, -1, 0), Notes: "Launches and plays; patch applied."}); err != nil {
		return err
	}
	_, err = st.AddReport(ctx, domain.Report{DistributionID: d2.ID, Platform: domain.PlatformWindows, Result: domain.ResultUntested, TestedOn: time.Now().UTC(), Notes: "Not yet tested."})
	return err
}

func intPtr(v int) *int       { return &v }
func int64Ptr(v int64) *int64 { return &v }

// demoCopies shows one installed folder and one independently downloadable archive.
func demoCopies(root string) error {
	folder := filepath.Join(root, "Example installation")
	if err := os.Mkdir(folder, 0700); err != nil {
		return err
	}
	contents := []byte("Synthetic installation fixture")
	if err := os.WriteFile(filepath.Join(folder, "content.dat"), contents, 0600); err != nil {
		return err
	}
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	file, err := writer.Create("content.dat")
	if err != nil {
		return err
	}
	if _, err = file.Write(contents); err != nil {
		return err
	}
	if err = writer.Close(); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "Example archive.zip"), buf.Bytes(), 0600)
}
