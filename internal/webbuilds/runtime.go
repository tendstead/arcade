package webbuilds

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"
)

// Unity decompression fallback uses .unityweb with a JS decoder. Only
// explicitly precompressed URLs carry an HTTP content encoding.
func assetFormat(name string) (string, string) {
	enc := ""
	switch path.Ext(name) {
	case ".gz":
		enc = "gzip"
		name = strings.TrimSuffix(name, ".gz")
	case ".br":
		enc = "br"
		name = strings.TrimSuffix(name, ".br")
	}
	return path.Ext(name), enc
}

func (b Build) headers(h http.Header, name string) {
	ext, encoding := assetFormat(name)
	switch ext {
	case ".wasm":
		h.Set("Content-Type", "application/wasm")
	case ".js", ".mjs":
		h.Set("Content-Type", "application/javascript")
	case ".unityweb", ".data", ".pck", ".mem", ".bin":
		h.Set("Content-Type", "application/octet-stream")
	default:
		if t := mime.TypeByExtension(ext); t != "" {
			h.Set("Content-Type", t)
		}
	}
	if encoding != "" {
		h.Set("Content-Encoding", encoding)
	}
	scripts := "'self' 'unsafe-inline'"
	workers := "'none'"
	if b.Runtime == "unity" || b.Runtime == "godot" || b.Runtime == "wasm" || b.Threads {
		scripts += " 'wasm-unsafe-eval'"
	}
	if b.Threads {
		workers = "'self' blob:"
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Embedder-Policy", "require-corp")
	}
	h.Set("Content-Security-Policy", "default-src 'self'; script-src "+scripts+"; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; frame-src 'none'; form-action 'none'; object-src 'none'; worker-src "+workers+"; base-uri 'none'")
}

// Examine only names inside the configured web build. Bound both the number
// of entries and depth, never open game assets to identify a runtime.
func (b Build) inspect() Public {
	p := Public{ManualSaves: b.ManualSaves, AccountOrigins: b.AccountOrigins, ID: b.ID, Name: b.Name, Runtime: b.Runtime, Threads: b.Threads, Compression: []string{}, Warnings: []string{}}
	if p.Runtime == "" {
		p.Runtime = "html"
	}
	if b.Origin == "" {
		p.Warnings = append(p.Warnings, "Configure a dedicated origin before publishing.")
	}
	root, err := os.OpenRoot(b.Dir)
	if err != nil {
		p.Warnings = append(p.Warnings, "Build directory unavailable.")
		return p
	}
	defer root.Close()
	var index, gzip, br, pack, data, incomplete bool
	type dir struct {
		name  string
		depth int
	}
	queue := []dir{{".", 0}}
	remaining := 512
	for len(queue) > 0 && remaining > 0 {
		current := queue[0]
		queue = queue[1:]
		f, err := root.Open(current.name)
		if err != nil {
			incomplete = true
			continue
		}
		entries, err := f.ReadDir(remaining)
		f.Close()
		if err != nil && err != io.EOF {
			incomplete = true
		}
		remaining -= len(entries)
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".") || entry.Type()&fs.ModeSymlink != 0 {
				continue
			}
			if entry.IsDir() {
				if current.depth < 4 {
					queue = append(queue, dir{path.Join(current.name, entry.Name()), current.depth + 1})
				} else {
					incomplete = true
				}
				continue
			}
			if !entry.Type().IsRegular() {
				continue
			}
			if current.depth == 0 && entry.Name() == "index.html" {
				index = true
			}
			ext, enc := assetFormat(entry.Name())
			gzip = gzip || enc == "gzip"
			br = br || enc == "br"
			p.Wasm = p.Wasm || ext == ".wasm" || strings.HasSuffix(entry.Name(), ".wasm.unityweb")
			pack = pack || ext == ".pck"
			data = data || ext == ".data" || strings.HasSuffix(entry.Name(), ".data.unityweb")
		}
	}
	if gzip {
		p.Compression = append(p.Compression, "gzip")
	}
	if br {
		p.Compression = append(p.Compression, "br")
	}
	if incomplete || remaining == 0 {
		p.Warnings = append(p.Warnings, "Partial check. Some directories or files were not inspected.")
	}
	if !index {
		p.Warnings = append(p.Warnings, "No index.html detected at the build root.")
	}
	if p.Wasm && p.Runtime == "html" && !b.Threads {
		p.Warnings = append(p.Warnings, "Select a WebAssembly runtime to allow module compilation.")
	}
	if !p.Wasm && (p.Runtime == "unity" || p.Runtime == "godot" || p.Runtime == "wasm") {
		p.Warnings = append(p.Warnings, "No WebAssembly module detected.")
	}
	if p.Runtime == "unity" && !data {
		p.Warnings = append(p.Warnings, "No Unity data file detected.")
	}
	if p.Runtime == "godot" && !pack {
		p.Warnings = append(p.Warnings, "No Godot pack detected.")
	}
	return p
}
