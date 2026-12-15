// Package render parses embedded templates and renders pages.
package render

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"

	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/web"
)

// Renderer holds the parsed template set and asset version information.
type Renderer struct {
	templates *template.Template
	hashes    map[string]string
	version   string
}

// New parses all templates from the embedded filesystem.
func New() (*Renderer, error) {
	hashes := map[string]string{}
	for _, name := range []string{"app.css", "app.js", "boot.js", "admin.css", "admin.js", "favicon.svg"} {
		b, err := web.FS.ReadFile("static/" + name)
		if err != nil {
			return nil, fmt.Errorf("read static %s: %w", name, err)
		}
		sum := sha256.Sum256(b)
		hashes[name] = hex.EncodeToString(sum[:])[:10]
	}
	version := hashes["app.css"] + hashes["app.js"] + hashes["favicon.svg"]
	tmpl, err := template.New("").ParseFS(web.FS, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}
	return &Renderer{templates: tmpl, hashes: hashes, version: version}, nil
}

// Site returns the global site metadata for a configuration.
func (r *Renderer) Site(cfg *config.Config) Site {
	siteURL := cfg.SiteURL
	if siteURL == "" {
		siteURL = "https://sigao.app"
	}
	v := r.version
	return Site{
		Title:        "思高小助手",
		Description:  "天主教思高圣经在线阅读、全文搜索与 AI 读经辅助。",
		URL:          siteURL,
		AssetCSS:     "/assets/app.css?v=" + r.hashes["app.css"],
		AssetJS:      "/assets/app.js?v=" + r.hashes["app.js"],
		AssetBootJS:  "/assets/boot.js?v=" + r.hashes["boot.js"],
		AdminCSS:     "/assets/admin.css?v=" + r.hashes["admin.css"],
		AdminJS:      "/assets/admin.js?v=" + r.hashes["admin.js"],
		AssetVersion: v,
	}
}

// Render writes the named template to w.
func (r *Renderer) Render(w interface{ Write([]byte) (int, error) }, name string, data any) error {
	return r.templates.ExecuteTemplate(w, name, data)
}

// RenderBytes renders a template into a byte slice.
func (r *Renderer) RenderBytes(name string, data any) ([]byte, error) {
	var buf bytes.Buffer
	if err := r.templates.ExecuteTemplate(&buf, name, data); err != nil {
		return nil, fmt.Errorf("render %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

// StaticFiles returns all embedded static files keyed by base name.
func (r *Renderer) StaticFiles() (map[string][]byte, error) {
	out := map[string][]byte{}
	entries, err := fs.ReadDir(web.FS, "static")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := web.FS.ReadFile("static/" + e.Name())
		if err != nil {
			return nil, err
		}
		out[e.Name()] = b
	}
	return out, nil
}
