// Package site generates the static reading site and publishes it atomically.
package site

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/internal/model"
	"github.com/7310C7310C/sigao-ai/internal/render"
	"github.com/7310C7310C/sigao-ai/internal/store"
)

// Builder renders the static site into releases and flips the current symlink.
type Builder struct {
	st  *store.Store
	cfg *config.Config
	r   *render.Renderer
	mu  sync.Mutex
}

// NewBuilder creates a Builder.
func NewBuilder(st *store.Store, cfg *config.Config, r *render.Renderer) *Builder {
	return &Builder{st: st, cfg: cfg, r: r}
}

// BuildResult describes a completed build.
type BuildResult struct {
	Release string
	Dir     string
	Pages   int
}

// Build generates all static pages into a new release directory and atomically
// switches STATIC_ROOT/current to it.
func (b *Builder) Build(ctx context.Context) (BuildResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	releasesRoot := filepath.Join(b.cfg.StaticRoot, "releases")
	if err := os.MkdirAll(releasesRoot, 0o755); err != nil {
		return BuildResult{}, fmt.Errorf("mkdir releases: %w", err)
	}
	// MkdirAll is still subject to the process umask (systemd uses 0027).
	// nginx/workers must be able to traverse these parents, so force modes.
	for _, dir := range []string{b.cfg.StaticRoot, releasesRoot} {
		if err := os.Chmod(dir, 0o755); err != nil {
			return BuildResult{}, fmt.Errorf("chmod static parent %s: %w", dir, err)
		}
	}
	lock, err := os.OpenFile(filepath.Join(b.cfg.StaticRoot, ".build.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return BuildResult{}, fmt.Errorf("open build lock: %w", err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return BuildResult{}, fmt.Errorf("flock build: %w", err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	name := time.Now().Format("20060102-150405")
	releasesDir := filepath.Join(b.cfg.StaticRoot, "releases")
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(releasesDir, name)); errors.Is(err, os.ErrNotExist) {
			break
		}
		name = fmt.Sprintf("%s-%d", time.Now().Format("20060102-150405"), i)
	}
	tmpDir := filepath.Join(releasesDir, ".tmp-"+name)
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return BuildResult{}, fmt.Errorf("mkdir tmp release: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	site := b.r.Site(b.cfg)
	out := &writer{root: tmpDir}
	pages := 0

	writePage := func(rel string, templateName string, data any) error {
		html, err := b.r.RenderBytes(templateName, data)
		if err != nil {
			return err
		}
		if err := out.write(rel, minifyHTML(html), true); err != nil {
			return err
		}
		pages++
		return nil
	}

	// Static assets.
	assets, err := b.r.StaticFiles()
	if err != nil {
		return BuildResult{}, fmt.Errorf("load static assets: %w", err)
	}
	for name, content := range assets {
		if name == "sw.js" {
			// The service worker must live at the site root to control all pages.
			if err := out.write("sw.js", content, true); err != nil {
				return BuildResult{}, err
			}
			continue
		}
		compress := strings.HasSuffix(name, ".css") || strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".svg") || strings.HasSuffix(name, ".json")
		if err := out.write(filepath.Join("assets", name), content, compress); err != nil {
			return BuildResult{}, err
		}
	}
	siteBase := strings.TrimRight(site.URL, "/")
	robots := "User-agent: *\nAllow: /\nSitemap: " + siteBase + "/sitemap.xml\n"
	if err := out.write("robots.txt", []byte(robots), false); err != nil {
		return BuildResult{}, err
	}
	var sitemapPaths []string

	books, err := b.st.Books(ctx)
	if err != nil {
		return BuildResult{}, fmt.Errorf("load books: %w", err)
	}
	activeBooks := make([]model.Book, 0, len(books))
	for _, bk := range books {
		if bk.ChapterCount > 0 {
			activeBooks = append(activeBooks, bk)
		}
	}

	// Home page.
	home := render.HomePage{
		Site:       site,
		Title:      "思高小助手",
		Canonical:  site.URL + "/",
		Testaments: groupTestaments(books),
	}
	if len(activeBooks) > 0 {
		fb := activeBooks[0]
		home.FirstBook = &fb
	}
	if err := writePage("index.html", "home.html", home); err != nil {
		return BuildResult{}, err
	}
	sitemapPaths = append(sitemapPaths, "/")

	// Recent reading shell.
	if err := writePage("recent/index.html", "recent.html", render.RecentPage{
		Site:      site,
		Title:     "最近阅读 · 思高小助手",
		Canonical: site.URL + "/recent/",
	}); err != nil {
		return BuildResult{}, err
	}
	sitemapPaths = append(sitemapPaths, "/recent/")

	// Local bookmarks shell.
	if err := writePage("bookmarks/index.html", "bookmarks.html", render.BookmarksPage{
		Site:      site,
		Title:     "我的收藏 · 思高小助手",
		Canonical: site.URL + "/bookmarks/",
	}); err != nil {
		return BuildResult{}, err
	}
	sitemapPaths = append(sitemapPaths, "/bookmarks/")

	// Book pages and chapter pages. Public button names are fixed so prompt
	// management variants never change the four visible labels.
	aiFunctions := defaultAIFunctions()
	bookVersions := make(map[string]string, len(activeBooks))
	bookNames := make(map[string]string, len(activeBooks))
	bookPagePaths := make(map[string][]string, len(activeBooks))
	for i, bk := range books {
		chapters, err := b.st.Chapters(ctx, bk.ID)
		if err != nil {
			return BuildResult{}, fmt.Errorf("chapters %s: %w", bk.Slug, err)
		}
		links := make([]render.ChapterLink, 0, len(chapters))
		for _, ch := range chapters {
			links = append(links, render.ChapterLink{
				Number: ch,
				URL:    fmt.Sprintf("/book/%s/%d/", bk.Slug, ch),
			})
		}
		intro := render.BookIntroFor(bk.Slug)
		contentHash := startBookContentHash(bk, intro)
		bookPath := fmt.Sprintf("/book/%s/", bk.Slug)
		sitemapPaths = append(sitemapPaths, bookPath)
		bookPaths := []string{bookPath}

		for _, ch := range chapters {
			if err := ctx.Err(); err != nil {
				return BuildResult{}, err
			}
			verses, err := b.st.Verses(ctx, bk.ID, ch)
			if err != nil {
				return BuildResult{}, fmt.Errorf("verses %s %d: %w", bk.Slug, ch, err)
			}
			hashBookChapter(contentHash, ch, verses)
			prev, next, err := b.st.Navigation(ctx, bk.ID, ch)
			if err != nil {
				return BuildResult{}, fmt.Errorf("nav %s %d: %w", bk.Slug, ch, err)
			}
			cp := render.ChapterPage{
				Site:        site,
				Title:       fmt.Sprintf("%s 第 %d 章 · 思高小助手", bk.Name, ch),
				Canonical:   fmt.Sprintf("%s/book/%s/%d/", site.URL, bk.Slug, ch),
				Book:        &books[i],
				Chapter:     ch,
				Verses:      verses,
				Prev:        prev,
				Next:        next,
				AIFunctions: aiFunctions,
			}
			if prev != nil {
				cp.PrevURL = fmt.Sprintf("/book/%s/%d/", prev.BookSlug, prev.Chapter)
				cp.PrevLabel = "上一章"
			}
			if next != nil {
				cp.NextURL = fmt.Sprintf("/book/%s/%d/", next.BookSlug, next.Chapter)
				cp.NextLabel = "下一章"
			}
			if err := writePage(filepath.Join("book", bk.Slug, fmt.Sprintf("%d", ch), "index.html"), "chapter.html", cp); err != nil {
				return BuildResult{}, err
			}
			chapterPath := fmt.Sprintf("/book/%s/%d/", bk.Slug, ch)
			sitemapPaths = append(sitemapPaths, chapterPath)
			bookPaths = append(bookPaths, chapterPath)
		}
		bookPagePaths[bk.Slug] = bookPaths
		offlineVersion := bookContentHash(contentHash)
		bookVersions[bk.Slug] = offlineVersion
		bookNames[bk.Slug] = bk.Name
		bp := render.BookPage{
			Site:           site,
			Title:          fmt.Sprintf("%s · 思高小助手", bk.Name),
			Canonical:      fmt.Sprintf("%s/book/%s/", site.URL, bk.Slug),
			Book:           &books[i],
			Intro:          intro,
			Chapters:       links,
			OfflineVersion: offlineVersion,
		}
		if p := prevActiveBook(activeBooks, bk.ID); p != nil {
			bp.PrevBook = p
		}
		if n := nextActiveBook(activeBooks, bk.ID); n != nil {
			bp.NextBook = n
		}
		if err := writePage(filepath.Join("book", bk.Slug, "index.html"), "book.html", bp); err != nil {
			return BuildResult{}, err
		}
	}

	// Offline full-site and per-book bundles: one compressed request per
	// package, so both full-site and single-book downloads fetch whole pages
	// in bulk and unpack locally instead of requesting pages one by one.
	bookBundles := make(map[string]offlineBookBundle, len(bookPagePaths))
	for _, bk := range books {
		paths := bookPagePaths[bk.Slug]
		if len(paths) == 0 {
			continue
		}
		bookBytes, err := buildOfflineBundle(tmpDir, paths)
		if err != nil {
			return BuildResult{}, fmt.Errorf("offline book bundle %s: %w", bk.Slug, err)
		}
		bookURL := "/assets/offline-book-" + shortContentHash(bookBytes) + ".json"
		if err := out.write(strings.TrimPrefix(bookURL, "/"), bookBytes, true); err != nil {
			return BuildResult{}, fmt.Errorf("write offline book bundle %s: %w", bk.Slug, err)
		}
		bookBundles[bk.Slug] = offlineBookBundle{URL: bookURL, Size: int64(len(bookBytes))}
	}
	bundleBytes, err := buildOfflineBundle(tmpDir, sitemapPaths)
	if err != nil {
		return BuildResult{}, fmt.Errorf("offline bundle: %w", err)
	}
	bundleURL := "/assets/offline-bundle-" + shortContentHash(bundleBytes) + ".json"
	if err := out.write(strings.TrimPrefix(bundleURL, "/"), bundleBytes, true); err != nil {
		return BuildResult{}, err
	}
	_, searchVerses, err := b.st.SearchData(ctx)
	if err != nil {
		return BuildResult{}, fmt.Errorf("offline search data: %w", err)
	}
	indexBytes, err := buildOfflineSearchIndex(activeBooks, searchVerses)
	if err != nil {
		return BuildResult{}, fmt.Errorf("offline search index: %w", err)
	}
	searchIndexURL := "/assets/offline-search-" + shortContentHash(indexBytes) + ".json"
	if err := out.write(strings.TrimPrefix(searchIndexURL, "/"), indexBytes, true); err != nil {
		return BuildResult{}, err
	}
	manifestPages := make([]string, 0, len(sitemapPaths)+2)
	manifestPages = append(manifestPages, sitemapPaths...)
	manifestPages = append(manifestPages, "/offline/", "/offline-search/")
	manifestAssets := []string{
		site.AssetJS,
		"/assets/extras.js?v=" + site.AssetVersion,
		site.AssetOfflineJS,
		site.AssetOfflineSiteJS,
		site.AssetOfflineSearchJS,
		"/assets/zh-convert.js?v=" + site.AssetVersion,
		"/assets/zh-s2t.json?v=" + site.AssetVersion,
		"/assets/favicon.svg?v=" + site.AssetVersion,
		"/assets/apple-touch-icon.png?v=" + site.AssetVersion,
		"/assets/manifest.webmanifest?v=" + site.AssetVersion,
		"/assets/icon-192.png?v=1",
		"/assets/icon-512.png?v=1",
	}
	siteVersion := siteContentVersion(bookVersions, indexBytes)
	manifestBytes, err := buildOfflineManifest(name, siteVersion, "site-content-v1", searchIndexURL, bundleURL, int64(len(bundleBytes)), site.CSP, manifestAssets, manifestPages, bookVersions, bookNames, bookBundles)
	if err != nil {
		return BuildResult{}, fmt.Errorf("offline manifest: %w", err)
	}
	manifestURL := "/assets/offline-manifest-" + shortContentHash(manifestBytes) + ".json"
	if err := out.write(strings.TrimPrefix(manifestURL, "/"), manifestBytes, true); err != nil {
		return BuildResult{}, err
	}
	if err := writePage("offline/index.html", "offline.html", render.OfflinePage{
		Site:        site,
		Title:       "离线管理 · 思高小助手",
		Canonical:   siteBase + "/offline/",
		ManifestURL: manifestURL,
	}); err != nil {
		return BuildResult{}, err
	}
	if err := writePage("offline-search/index.html", "offline_search.html", render.OfflineSearchPage{
		Site:           site,
		Title:          "离线搜索 · 思高小助手",
		Canonical:      siteBase + "/offline-search/",
		SearchIndexURL: searchIndexURL,
	}); err != nil {
		return BuildResult{}, err
	}

	// 404 page for static hosting fallbacks.
	if err := writePage("404.html", "notfound.html", render.NotFoundPage{
		Site:    site,
		Title:   "页面不存在 · 思高小助手",
		Message: "抱歉，您访问的页面不存在。",
	}); err != nil {
		return BuildResult{}, err
	}

	// Sitemap for public pages.
	var sm strings.Builder
	sm.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	sm.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, u := range sitemapPaths {
		sm.WriteString("<url><loc>")
		sm.WriteString(html.EscapeString(siteBase + u))
		sm.WriteString("</loc></url>\n")
	}
	sm.WriteString("</urlset>\n")
	if err := out.write("sitemap.xml", []byte(sm.String()), false); err != nil {
		return BuildResult{}, err
	}

	// Static files are public; force world-readable modes even when the
	// service unit uses UMask=0027.
	if err := chmodPublicTree(tmpDir); err != nil {
		return BuildResult{}, fmt.Errorf("chmod release: %w", err)
	}

	// Publish: rename tmp dir to final release, then atomically swap symlink.
	finalDir := filepath.Join(releasesDir, name)
	if err := os.Rename(tmpDir, finalDir); err != nil {
		return BuildResult{}, fmt.Errorf("rename release: %w", err)
	}
	cleanup = false
	if err := syncDir(releasesDir); err != nil {
		return BuildResult{}, err
	}
	linkTmp := filepath.Join(b.cfg.StaticRoot, ".current.tmp")
	_ = os.Remove(linkTmp)
	if err := os.Symlink(filepath.Join("releases", name), linkTmp); err != nil {
		return BuildResult{}, fmt.Errorf("create current symlink: %w", err)
	}
	current := filepath.Join(b.cfg.StaticRoot, "current")
	if err := os.Rename(linkTmp, current); err != nil {
		return BuildResult{}, fmt.Errorf("swap current symlink: %w", err)
	}
	_ = syncDir(b.cfg.StaticRoot)

	b.prune(releasesDir, name)
	return BuildResult{Release: name, Dir: finalDir, Pages: pages}, nil
}

func defaultAIFunctions() []render.AIFunction {
	keys := []string{"summary", "history", "saints", "prayer"}
	out := make([]render.AIFunction, 0, len(keys))
	for i, key := range keys {
		out = append(out, render.AIFunction{Key: key, Name: model.FunctionName(key), Order: i + 1})
	}
	return out
}

func groupTestaments(books []model.Book) []render.TestamentGroup {
	var out []render.TestamentGroup
	for _, testName := range []string{"旧约", "新约"} {
		var groups []render.BookGroup
		idx := map[string]int{}
		for _, bk := range books {
			if bk.Testament != testName {
				continue
			}
			cat := bk.Category
			if cat == "" {
				cat = "其他"
			}
			i, ok := idx[cat]
			if !ok {
				idx[cat] = len(groups)
				groups = append(groups, render.BookGroup{Category: cat})
				i = len(groups) - 1
			}
			groups[i].Books = append(groups[i].Books, bk)
		}
		if len(groups) > 0 {
			out = append(out, render.TestamentGroup{Name: testName, Groups: groups})
		}
	}
	return out
}

func prevActiveBook(books []model.Book, id int64) *model.Book {
	for i := range books {
		if books[i].ID == id && i > 0 {
			b := books[i-1]
			return &b
		}
	}
	return nil
}

func nextActiveBook(books []model.Book, id int64) *model.Book {
	for i := range books {
		if books[i].ID == id && i < len(books)-1 {
			b := books[i+1]
			return &b
		}
	}
	return nil
}

func (b *Builder) prune(releasesDir, current string) {
	entries, err := os.ReadDir(releasesDir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	// Keep only the current and previous release: each release now stores the
	// full-site and per-book offline bundles, so retaining five multiplies disk
	// usage without providing extra rollback value.
	keep := 2
	for len(names) > keep {
		old := names[0]
		names = names[1:]
		if old == current {
			continue
		}
		_ = os.RemoveAll(filepath.Join(releasesDir, old))
	}
}

func chmodPublicTree(root string) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return os.Chmod(path, 0o755)
		}
		return os.Chmod(path, 0o644)
	})
}

func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	_ = f.Sync()
	return nil
}

type writer struct {
	root string
}

func (w *writer) write(rel string, content []byte, compress bool) error {
	dest := filepath.Join(w.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(dest, content, 0o644); err != nil {
		return err
	}
	if compress {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		if _, err := zw.Write(content); err != nil {
			return err
		}
		if err := zw.Close(); err != nil {
			return err
		}
		if err := os.WriteFile(dest+".gz", buf.Bytes(), 0o644); err != nil {
			return err
		}
	}
	return nil
}
