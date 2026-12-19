// Package render parses embedded templates and renders pages.
package render

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"reflect"
	"sort"

	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/web"
)

// Renderer holds the parsed template set and asset version information.
type Renderer struct {
	templates  *template.Template
	hashes     map[string]string
	version    string
	css        *cssAsset
	bootInline template.JS
	bootHash   string
	csp        string
}

// New parses all templates from the embedded filesystem.
func New() (*Renderer, error) {
	hashes := map[string]string{}
	for _, name := range []string{"app.css", "app.js", "extras.js", "ai.js", "offline.js", "offline-site.js", "offline-search.js", "boot.js", "zh-convert.js", "zh-s2t.json", "admin.css", "admin.js", "favicon.svg", "manifest.webmanifest", "icon-192.png", "icon-512.png", "apple-touch-icon.png", "og-image.png", "sw.js"} {
		b, err := web.FS.ReadFile("static/" + name)
		if err != nil {
			return nil, fmt.Errorf("read static %s: %w", name, err)
		}
		sum := sha256.Sum256(b)
		hashes[name] = hex.EncodeToString(sum[:])[:10]
	}
	tmplFiles, err := fs.Glob(web.FS, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("glob templates: %w", err)
	}
	sort.Strings(tmplFiles)
	tmplHash := sha256.New()
	for _, name := range tmplFiles {
		b, err := web.FS.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("read template %s: %w", name, err)
		}
		_, _ = tmplHash.Write([]byte(name))
		_, _ = tmplHash.Write(b)
	}
	templateVersion := hex.EncodeToString(tmplHash.Sum(nil))
	versionSeed := hashes["app.css"] + hashes["app.js"] + hashes["extras.js"] + hashes["ai.js"] + hashes["offline.js"] + hashes["offline-site.js"] + hashes["offline-search.js"] + hashes["boot.js"] + hashes["zh-convert.js"] + hashes["zh-s2t.json"] + hashes["favicon.svg"] + hashes["manifest.webmanifest"] + hashes["icon-192.png"] + hashes["icon-512.png"] + hashes["apple-touch-icon.png"] + hashes["og-image.png"] + hashes["sw.js"] + templateVersion
	versionSum := sha256.Sum256([]byte(versionSeed))
	version := hex.EncodeToString(versionSum[:8])

	cssBytes, err := web.FS.ReadFile("static/app.css")
	if err != nil {
		return nil, fmt.Errorf("read app.css: %w", err)
	}
	bootBytes, err := web.FS.ReadFile("static/boot.js")
	if err != nil {
		return nil, fmt.Errorf("read boot.js: %w", err)
	}
	bootSum := sha256.Sum256(bootBytes)
	bootHash := base64.StdEncoding.EncodeToString(bootSum[:])
	csp := "default-src 'self'; script-src 'self' 'sha256-" + bootHash + "'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'self'; form-action 'self'"

	tmpl, err := template.New("").ParseFS(web.FS, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}
	return &Renderer{
		templates:  tmpl,
		hashes:     hashes,
		version:    version,
		css:        newCSSAsset(cssBytes),
		bootInline: template.JS(bootBytes),
		bootHash:   bootHash,
		csp:        csp,
	}, nil
}

// Site returns the global site metadata for a configuration.
func (r *Renderer) Site(cfg *config.Config) Site {
	siteURL := cfg.SiteURL
	if siteURL == "" {
		siteURL = "https://sigao.app"
	}
	v := r.version
	return Site{
		Title:                "思高小助手",
		Description:          "天主教思高圣经在线阅读、全文搜索与 AI 读经辅助。",
		URL:                  siteURL,
		AssetCSS:             "/assets/app.css?v=" + r.hashes["app.css"],
		AssetJS:              "/assets/app.js?v=" + r.hashes["app.js"],
		AssetAIJS:            "/assets/ai.js?v=" + r.hashes["ai.js"],
		AssetOfflineJS:       "/assets/offline.js?v=" + r.hashes["offline.js"],
		AssetOfflineSiteJS:   "/assets/offline-site.js?v=" + r.hashes["offline-site.js"],
		AssetOfflineSearchJS: "/assets/offline-search.js?v=" + r.hashes["offline-search.js"],
		AssetBootJS:          "/assets/boot.js?v=" + r.hashes["boot.js"],
		AdminCSS:             "/assets/admin.css?v=" + r.hashes["admin.css"],
		AdminJS:              "/assets/admin.js?v=" + r.hashes["admin.js"],
		AssetVersion:         v,
		InlineCSS:            r.css.full,
		BootInline:           r.bootInline,
		BootHash:             r.bootHash,
		CSP:                  r.csp,
	}
}

// withCSSMarker returns a shallow copy of data whose Site.InlineCSS is the
// marker placeholder replaced per rendered page by subsetCSS. It leaves admin
// data untouched when the template does not emit the marker.
func withCSSMarker(data any) (any, bool) {
	v := reflect.ValueOf(data)
	if !v.IsValid() {
		return data, false
	}
	var root reflect.Value
	ptrResult := false
	switch v.Kind() {
	case reflect.Struct:
		copyVal := reflect.New(v.Type()).Elem()
		copyVal.Set(v)
		root = copyVal
	case reflect.Ptr:
		if v.IsNil() || v.Elem().Kind() != reflect.Struct {
			return data, false
		}
		copyPtr := reflect.New(v.Elem().Type())
		copyPtr.Elem().Set(v.Elem())
		root = copyPtr.Elem()
		ptrResult = true
	default:
		return data, false
	}
	site := root.FieldByName("Site")
	if !site.IsValid() || site.Kind() != reflect.Struct {
		return data, false
	}
	inline := site.FieldByName("InlineCSS")
	if !inline.IsValid() || !inline.CanSet() {
		return data, false
	}
	markerVal := reflect.ValueOf(template.CSS(cssMarker))
	if !markerVal.Type().AssignableTo(inline.Type()) {
		return data, false
	}
	inline.Set(markerVal)
	if ptrResult {
		return root.Addr().Interface(), true
	}
	return root.Interface(), true
}

func (r *Renderer) renderBytes(name string, data any) ([]byte, error) {
	prepared, hasMarker := withCSSMarker(data)
	var buf bytes.Buffer
	if err := r.templates.ExecuteTemplate(&buf, name, prepared); err != nil {
		return nil, fmt.Errorf("render %s: %w", name, err)
	}
	if !hasMarker {
		return buf.Bytes(), nil
	}
	html := buf.Bytes()
	needle := []byte("<style>" + cssMarker + "</style>")
	if !bytes.Contains(html, needle) {
		return html, nil
	}
	css := r.css.subsetCSS(name, html)
	return bytes.Replace(html, needle, []byte("<style>"+css+"</style>"), 1), nil
}

// Render writes the named template to w.
func (r *Renderer) Render(w interface{ Write([]byte) (int, error) }, name string, data any) error {
	out, err := r.renderBytes(name, data)
	if err != nil {
		return err
	}
	_, err = w.Write(out)
	return err
}

// RenderBytes renders a template into a byte slice.
func (r *Renderer) RenderBytes(name string, data any) ([]byte, error) {
	return r.renderBytes(name, data)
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
