package site_test

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"

	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/internal/db"
	"github.com/7310C7310C/sigao-ai/internal/render"
	"github.com/7310C7310C/sigao-ai/internal/site"
	"github.com/7310C7310C/sigao-ai/internal/store"
)

func seedSiteTestStore(t *testing.T) *store.Store {
	t.Helper()
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "site-test.db"))
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, sqlDB); err != nil {
		t.Fatalf("migrate test db: %v", err)
	}

	res, err := sqlDB.ExecContext(ctx,
		`INSERT INTO translations (code, name, lang) VALUES ('sigao_cn', '思高(简体)', 'zh')`)
	if err != nil {
		t.Fatalf("insert translation: %v", err)
	}
	translationID, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("translation id: %v", err)
	}

	bookIDs := make(map[string]int64, 2)
	books := []struct {
		slug, code, name, testament, category string
		orderIndex, chapterCount              int
	}{
		{"genesis", "genesis", "创世纪", "旧约", "律法", 1, 1},
		{"matthew", "matthew", "玛窦福音", "新约", "福音", 2, 1},
	}
	for _, bk := range books {
		res, err := sqlDB.ExecContext(ctx,
			`INSERT INTO books (slug, code, name, testament, category, order_index, chapter_count)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			bk.slug, bk.code, bk.name, bk.testament, bk.category, bk.orderIndex, bk.chapterCount)
		if err != nil {
			t.Fatalf("insert book %s: %v", bk.slug, err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			t.Fatalf("book id %s: %v", bk.slug, err)
		}
		bookIDs[bk.slug] = id
	}

	verses := []struct {
		bookSlug  string
		chapter   int
		verseRef  string
		lineIndex int
		kind      string
		text      string
	}{
		{"genesis", 1, "1", 1, "verse", "起初，天主创造天地。"},
		{"genesis", 1, "2", 2, "verse", "<script>alert(1)</script> & 经文"},
		{"genesis", 1, "", 3, "note", "注释：第一节说明"},
		{"matthew", 1, "1", 1, "verse", "亚巴郎之子，达味之子的族谱。"},
	}
	for _, v := range verses {
		if _, err := sqlDB.ExecContext(ctx,
			`INSERT INTO verses (translation_id, book_id, chapter, verse_ref, line_index, type, text, content_hash)
			 VALUES (?, ?, ?, ?, ?, ?, ?, '')`,
			translationID, bookIDs[v.bookSlug], v.chapter, v.verseRef, v.lineIndex, v.kind, v.text); err != nil {
			t.Fatalf("insert verse %s %d:%d: %v", v.bookSlug, v.chapter, v.lineIndex, err)
		}
	}
	return store.New(sqlDB)
}

func mustExistBuildFile(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Errorf("expected file %s: %v", path, err)
		return
	}
	if info.IsDir() {
		t.Errorf("%s is a directory, want file", path)
	}
}

func readBuildTestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func assertCurrentPointsToRelease(t *testing.T, staticRoot, release string) {
	t.Helper()
	current := filepath.Join(staticRoot, "current")
	info, err := os.Lstat(current)
	if err != nil {
		t.Fatalf("lstat current: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("current is not a symlink (mode=%v)", info.Mode())
	}
	target, err := os.Readlink(current)
	if err != nil {
		t.Fatalf("readlink current: %v", err)
	}
	if !strings.Contains(target, release) {
		t.Fatalf("current -> %q, want target containing release %q", target, release)
	}
}

func TestBuilderBuildAndRepublish(t *testing.T) {
	oldUmask := syscall.Umask(0o027)
	defer syscall.Umask(oldUmask)

	ctx := context.Background()
	st := seedSiteTestStore(t)
	renderer, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	staticRoot := t.TempDir()
	cfg := &config.Config{
		StaticRoot: staticRoot,
		SiteURL:    "https://sigao.app",
	}
	builder := site.NewBuilder(st, cfg, renderer)

	res, err := builder.Build(ctx)
	if err != nil {
		t.Fatalf("first Build: %v", err)
	}
	if res.Pages <= 0 {
		t.Fatalf("first Build pages = %d, want > 0", res.Pages)
	}
	assertCurrentPointsToRelease(t, staticRoot, res.Release)

	currentDir := filepath.Join(staticRoot, "current")
	for _, rel := range []string{
		"index.html",
		"index.html.gz",
		"404.html",
		"book/genesis/index.html",
		"book/genesis/1/index.html",
		"book/genesis/1/index.html.gz",
		"book/matthew/1/index.html",
		"assets/app.css",
		"assets/app.css.gz",
		"assets/boot.js",
		"assets/apple-touch-icon.png",
		"assets/og-image.png",
		"assets/manifest.webmanifest",
		"robots.txt",
		"sitemap.xml",
		"sw.js",
		"bookmarks/index.html",
		"offline/index.html",
		"offline/index.html.gz",
		"offline-search/index.html",
		"offline-search/index.html.gz",
	} {
		mustExistBuildFile(t, filepath.Join(currentDir, filepath.FromSlash(rel)))
	}

	// Static content and its parents must be world-readable even if the
	// builder runs with a restrictive UMask (e.g. systemd UMask=0027).
	if fi, err := os.Stat(staticRoot); err != nil {
		t.Fatalf("stat static root mode: %v", err)
	} else if fi.Mode().Perm() != 0o755 {
		t.Errorf("static root mode = %o, want 755", fi.Mode().Perm())
	}
	if fi, err := os.Stat(filepath.Join(staticRoot, "releases")); err != nil {
		t.Fatalf("stat releases root mode: %v", err)
	} else if fi.Mode().Perm() != 0o755 {
		t.Errorf("releases root mode = %o, want 755", fi.Mode().Perm())
	}
	if fi, err := os.Stat(filepath.Join(currentDir, "index.html")); err != nil {
		t.Fatalf("stat index mode: %v", err)
	} else if fi.Mode().Perm() != 0o644 {
		t.Errorf("index.html mode = %o, want 644", fi.Mode().Perm())
	}
	if fi, err := os.Stat(filepath.Join(currentDir, "book", "genesis", "1")); err != nil {
		t.Fatalf("stat chapter dir mode: %v", err)
	} else if fi.Mode().Perm() != 0o755 {
		t.Errorf("chapter dir mode = %o, want 755", fi.Mode().Perm())
	}
	// Offline manifest and local search index are content-addressed, compressed,
	// and include the public pages plus the two offline utility pages.
	indexNames, err := filepath.Glob(filepath.Join(currentDir, "assets", "offline-search-*.json"))
	if err != nil || len(indexNames) != 1 {
		t.Fatalf("offline search index files = %v, err=%v", indexNames, err)
	}
	mustExistBuildFile(t, indexNames[0]+".gz")
	indexBytes, err := os.ReadFile(indexNames[0])
	if err != nil {
		t.Fatalf("read offline search index: %v", err)
	}
	var searchIdx struct {
		Version    int               `json:"v"`
		Books      [][4]string       `json:"books"`
		Verses     [][5]any          `json:"verses"`
		T2SChars   map[string]string `json:"t2sC"`
		T2SPhrases map[string]string `json:"t2sP"`
	}
	if err := json.Unmarshal(indexBytes, &searchIdx); err != nil {
		t.Fatalf("decode offline search index: %v", err)
	}
	if searchIdx.Version != 1 || len(searchIdx.Books) != 2 || len(searchIdx.Verses) != 3 {
		t.Errorf("offline search index shape: v=%d books=%d verses=%d", searchIdx.Version, len(searchIdx.Books), len(searchIdx.Verses))
	}
	if len(searchIdx.T2SChars) == 0 || len(searchIdx.T2SPhrases) == 0 {
		t.Error("offline search index missing t2s dictionaries")
	}
	if !strings.Contains(string(indexBytes), "alert(1)") {
		t.Error("offline search index missing fixture verse text")
	}
	manifestNames, err := filepath.Glob(filepath.Join(currentDir, "assets", "offline-manifest-*.json"))
	if err != nil || len(manifestNames) != 1 {
		t.Fatalf("offline manifest files = %v, err=%v", manifestNames, err)
	}
	mustExistBuildFile(t, manifestNames[0]+".gz")
	var manifest struct {
		Release       string            `json:"release"`
		Version       string            `json:"version"`
		VersionScheme string            `json:"versionScheme"`
		SearchIndex   string            `json:"searchIndex"`
		Bundle        string            `json:"bundle"`
		BundleSize    int64             `json:"bundleSize"`
		CSP           string            `json:"csp"`
		Assets        []string          `json:"assets"`
		Pages         []string          `json:"pages"`
		BookVersions  map[string]string `json:"bookVersions"`
		BookBundles   map[string]struct {
			URL  string `json:"url"`
			Size int64  `json:"size"`
		} `json:"bookBundles"`
	}
	manifestBytes, err := os.ReadFile(manifestNames[0])
	if err != nil {
		t.Fatalf("read offline manifest: %v", err)
	}
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatalf("decode offline manifest: %v", err)
	}
	wantIndexURL := "/assets/" + filepath.Base(indexNames[0])
	if manifest.SearchIndex != wantIndexURL || manifest.Release != res.Release {
		t.Errorf("manifest index/release = %q/%q, want %q/%q", manifest.SearchIndex, manifest.Release, wantIndexURL, res.Release)
	}
	hex12 := regexp.MustCompile(`^[0-9a-f]{12}$`)
	if len(manifest.BookVersions) != 2 || !hex12.MatchString(manifest.BookVersions["genesis"]) || !hex12.MatchString(manifest.BookVersions["matthew"]) {
		t.Errorf("manifest bookVersions unexpected: %#v", manifest.BookVersions)
	}
	if manifest.VersionScheme != "site-content-v1" || !hex12.MatchString(manifest.Version) {
		t.Errorf("manifest site content version unexpected: scheme=%q version=%q", manifest.VersionScheme, manifest.Version)
	}
	var names struct {
		BookNames map[string]string `json:"bookNames"`
	}
	if err := json.Unmarshal(manifestBytes, &names); err != nil || names.BookNames["genesis"] != "创世纪" {
		t.Errorf("manifest bookNames unexpected: %v err=%v", names.BookNames, err)
	}
	firstSiteVersion := manifest.Version
	if manifest.Bundle == "" || !strings.HasPrefix(manifest.Bundle, "/assets/offline-bundle-") || !strings.Contains(manifest.CSP, "default-src 'self'") {
		t.Errorf("manifest bundle/csp unexpected: %q / %q", manifest.Bundle, manifest.CSP)
	}
	if len(manifest.BookBundles) != 2 {
		t.Errorf("manifest bookBundles = %d, want 2", len(manifest.BookBundles))
	}
	for _, slug := range []string{"genesis", "matthew"} {
		bb, ok := manifest.BookBundles[slug]
		if !ok || !strings.HasPrefix(bb.URL, "/assets/offline-book-") || !strings.HasSuffix(bb.URL, ".json") || bb.Size <= 0 {
			t.Errorf("manifest bookBundles[%s] unexpected: %+v", slug, bb)
			continue
		}
		bookBundlePath := filepath.Join(currentDir, filepath.FromSlash(strings.TrimPrefix(bb.URL, "/")))
		mustExistBuildFile(t, bookBundlePath)
		mustExistBuildFile(t, bookBundlePath+".gz")
		bookBundleRaw, err := os.ReadFile(bookBundlePath)
		if err != nil || int64(len(bookBundleRaw)) != bb.Size || len(bookBundleRaw) < 5 {
			t.Errorf("book bundle %s size/content mismatch: err=%v len=%d manifest=%d", slug, err, len(bookBundleRaw), bb.Size)
			continue
		}
		bookHeaderLen := int(binary.BigEndian.Uint32(bookBundleRaw[:4]))
		if bookHeaderLen <= 0 || 4+bookHeaderLen > len(bookBundleRaw) {
			t.Errorf("book bundle %s header length %d out of range %d", slug, bookHeaderLen, len(bookBundleRaw))
			continue
		}
		var bookEntries []struct {
			Path   string `json:"p"`
			Offset int64  `json:"o"`
			Length int    `json:"l"`
		}
		if err := json.Unmarshal(bookBundleRaw[4:4+bookHeaderLen], &bookEntries); err != nil {
			t.Errorf("decode book bundle %s header: %v", slug, err)
			continue
		}
		if len(bookEntries) != 2 {
			t.Errorf("book bundle %s entries = %d, want 2", slug, len(bookEntries))
		}
		bookPaths := map[string]bool{}
		bookBodyStart := int64(4 + bookHeaderLen)
		var bookMaxEnd int64
		for _, e := range bookEntries {
			bookPaths[e.Path] = true
			if e.Offset < 0 || e.Length <= 0 || bookBodyStart+e.Offset+int64(e.Length) > int64(len(bookBundleRaw)) {
				t.Errorf("book bundle %s entry out of range: %+v", slug, e)
			}
			if end := e.Offset + int64(e.Length); end > bookMaxEnd {
				bookMaxEnd = end
			}
		}
		for _, want := range []string{"/book/" + slug + "/", "/book/" + slug + "/1/"} {
			if !bookPaths[want] {
				t.Errorf("book bundle %s missing %q", slug, want)
			}
		}
		if bookBodyStart+bookMaxEnd != int64(len(bookBundleRaw)) {
			t.Errorf("book bundle %s body size = %d, entries end = %d", slug, int64(len(bookBundleRaw))-bookBodyStart, bookMaxEnd)
		}
	}
	bundlePath := filepath.Join(currentDir, filepath.FromSlash(strings.TrimPrefix(manifest.Bundle, "/")))
	mustExistBuildFile(t, bundlePath)
	mustExistBuildFile(t, bundlePath+".gz")
	bundleRaw, err := os.ReadFile(bundlePath)
	if err != nil || len(bundleRaw) < 5 {
		t.Fatalf("read offline bundle: %v (len=%d)", err, len(bundleRaw))
	}
	if manifest.BundleSize != int64(len(bundleRaw)) {
		t.Errorf("manifest bundleSize = %d, want %d", manifest.BundleSize, len(bundleRaw))
	}
	headerLen := int(binary.BigEndian.Uint32(bundleRaw[:4]))
	if headerLen <= 0 || 4+headerLen > len(bundleRaw) {
		t.Fatalf("offline bundle header length %d out of range %d", headerLen, len(bundleRaw))
	}
	var bundleEntries []struct {
		Path   string `json:"p"`
		Offset int64  `json:"o"`
		Length int    `json:"l"`
	}
	if err := json.Unmarshal(bundleRaw[4:4+headerLen], &bundleEntries); err != nil {
		t.Fatalf("decode offline bundle header: %v", err)
	}
	if len(bundleEntries) != 7 {
		t.Errorf("offline bundle entries = %d, want 7", len(bundleEntries))
	}
	bundlePaths := map[string]bool{}
	var maxEnd int64
	bodyStart := int64(4 + headerLen)
	for _, e := range bundleEntries {
		bundlePaths[e.Path] = true
		if e.Offset < 0 || e.Length <= 0 || bodyStart+e.Offset+int64(e.Length) > int64(len(bundleRaw)) {
			t.Errorf("offline bundle entry out of range: %+v (bodyStart=%d, total=%d)", e, bodyStart, len(bundleRaw))
		}
		if end := e.Offset + int64(e.Length); end > maxEnd {
			maxEnd = end
		}
	}
	for _, want := range []string{"/", "/recent/", "/bookmarks/", "/book/genesis/", "/book/genesis/1/", "/book/matthew/", "/book/matthew/1/"} {
		if !bundlePaths[want] {
			t.Errorf("offline bundle missing %q", want)
		}
	}
	if bodyStart+maxEnd != int64(len(bundleRaw)) {
		t.Errorf("offline bundle body size = %d, entries end = %d", int64(len(bundleRaw))-bodyStart, maxEnd)
	}
	pageSet := map[string]bool{}
	for _, p := range manifest.Pages {
		pageSet[p] = true
	}
	for _, want := range []string{"/", "/recent/", "/bookmarks/", "/book/genesis/", "/book/genesis/1/", "/book/matthew/", "/book/matthew/1/", "/offline/", "/offline-search/"} {
		if !pageSet[want] {
			t.Errorf("offline manifest pages missing %q", want)
		}
	}
	if len(manifest.Pages) != 9 {
		t.Errorf("offline manifest pages = %d, want 9", len(manifest.Pages))
	}
	assetSet := map[string]bool{}
	for _, a := range manifest.Assets {
		assetSet[a] = true
	}
	for _, suffix := range []string{"/assets/app.js?", "/assets/offline.js?", "/assets/offline-site.js?", "/assets/offline-search.js?", "/assets/favicon.svg?", "/assets/manifest.webmanifest?"} {
		found := false
		for a := range assetSet {
			if strings.HasPrefix(a, suffix) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("offline manifest assets missing prefix %q", suffix)
		}
	}
	offlineHTML := readBuildTestFile(t, filepath.Join(currentDir, "offline", "index.html"))
	if !strings.Contains(offlineHTML, "/assets/offline-manifest-") || !strings.Contains(offlineHTML, "offline-site.js") {
		t.Error("offline page missing manifest URL or offline-site.js")
	}
	if strings.Contains(offlineHTML, "{{") {
		t.Error("offline page contains unrendered template action")
	}
	offlineSearchHTML := readBuildTestFile(t, filepath.Join(currentDir, "offline-search", "index.html"))
	if !strings.Contains(offlineSearchHTML, "/assets/offline-search-") || !strings.Contains(offlineSearchHTML, "offline-search.js") {
		t.Error("offline search page missing index URL or offline-search.js")
	}
	if strings.Contains(readBuildTestFile(t, filepath.Join(currentDir, "sitemap.xml")), "/offline") {
		t.Error("sitemap should not include offline utility pages")
	}
	chapterHTML := readBuildTestFile(t, filepath.Join(currentDir, "book", "genesis", "1", "index.html"))
	if strings.Contains(chapterHTML, "<script>alert(1)</script>") {
		t.Error("chapter HTML contains raw script payload; verse text must be escaped")
	}
	if !strings.Contains(chapterHTML, "&lt;script&gt;") {
		t.Error("chapter HTML missing escaped &lt;script&gt; text")
	}
	if !strings.Contains(chapterHTML, `id="v-1"`) {
		t.Error(`chapter HTML missing id="v-1"`)
	}
	if !strings.Contains(chapterHTML, "注释：第一节说明") {
		t.Error("chapter HTML missing note text")
	}

	homeHTML := readBuildTestFile(t, filepath.Join(currentDir, "index.html"))
	if !strings.Contains(homeHTML, "/book/genesis/") {
		t.Error("home HTML missing /book/genesis/ link")
	}
	if strings.Contains(homeHTML, `name="robots" content="noindex`) {
		t.Error("public home HTML should be indexable")
	}
	robots := readBuildTestFile(t, filepath.Join(currentDir, "robots.txt"))
	if !strings.Contains(robots, "Allow: /") || !strings.Contains(robots, "Sitemap: https://sigao.app/sitemap.xml") {
		t.Errorf("robots.txt unexpected: %q", robots)
	}
	sitemap := readBuildTestFile(t, filepath.Join(currentDir, "sitemap.xml"))
	for _, want := range []string{"<urlset", "https://sigao.app/", "https://sigao.app/book/genesis/1/", "https://sigao.app/bookmarks/"} {
		if !strings.Contains(sitemap, want) {
			t.Errorf("sitemap missing %q", want)
		}
	}
	if strings.Contains(sitemap, "404") {
		t.Error("sitemap should not include 404 page")
	}
	bookHTML := readBuildTestFile(t, filepath.Join(currentDir, "book", "genesis", "index.html"))
	if !strings.Contains(bookHTML, "本卷导读") || !strings.Contains(bookHTML, "创造并珍爱世界") {
		t.Error("book page missing curated intro")
	}
	offlineVersionRe := regexp.MustCompile(`data-offline-version="([0-9a-f]{12})"`)
	versionMatch := offlineVersionRe.FindStringSubmatch(bookHTML)
	if len(versionMatch) != 2 {
		t.Fatal("book page missing content-based offline version")
	}
	if strings.Contains(bookHTML, "offline-site-link") || !strings.Contains(bookHTML, `<a class="btn btn-ghost btn-sm" href="/offline/">离线管理</a>`) {
		t.Error("book offline card should put 离线管理 first in the action row without the old text link")
	}
	downloadPos := strings.Index(bookHTML, `id="offline-download"`)
	removePos := strings.Index(bookHTML, `id="offline-remove"`)
	managePos := strings.LastIndex(bookHTML, `href="/offline/">离线管理</a>`)
	if downloadPos < 0 || removePos <= downloadPos || managePos <= removePos {
		t.Error("离线管理 link should appear after download and remove buttons (rightmost) in the action row")
	}
	firstOfflineVersion := versionMatch[1]
	if manifest.BookVersions["genesis"] != firstOfflineVersion {
		t.Errorf("manifest genesis version = %q, book page version = %q", manifest.BookVersions["genesis"], firstOfflineVersion)
	}
	navPos := strings.Index(bookHTML, `class="book-nav"`)
	offlinePos := strings.Index(bookHTML, `id="offline-book"`)
	if navPos < 0 || offlinePos < 0 || offlinePos < navPos {
		t.Errorf("offline reading section should be at page bottom after book-nav: nav=%d offline=%d", navPos, offlinePos)
	}
	if strings.Contains(homeHTML, "{{") {
		t.Error("home HTML contains unrendered template action {{")
	}

	firstReleaseDir := res.Dir
	res2, err := builder.Build(ctx)
	if err != nil {
		t.Fatalf("second Build: %v", err)
	}
	if res2.Release == "" {
		t.Fatal("second Build returned empty release name")
	}
	if res2.Release == res.Release {
		t.Fatalf("second Build reused release name %q", res2.Release)
	}
	assertCurrentPointsToRelease(t, staticRoot, res2.Release)
	secondBookHTML := readBuildTestFile(t, filepath.Join(res2.Dir, "book", "genesis", "index.html"))
	secondMatch := offlineVersionRe.FindStringSubmatch(secondBookHTML)
	if len(secondMatch) != 2 || secondMatch[1] != firstOfflineVersion {
		t.Errorf("book offline content version changed across identical builds: first=%q second=%v", firstOfflineVersion, secondMatch)
	}
	secondManifestNames, err := filepath.Glob(filepath.Join(res2.Dir, "assets", "offline-manifest-*.json"))
	if err != nil || len(secondManifestNames) != 1 {
		t.Fatalf("second offline manifest files = %v, err=%v", secondManifestNames, err)
	}
	secondManifestRaw, err := os.ReadFile(secondManifestNames[0])
	if err != nil {
		t.Fatalf("read second offline manifest: %v", err)
	}
	var secondManifest struct {
		Version       string `json:"version"`
		VersionScheme string `json:"versionScheme"`
	}
	if err := json.Unmarshal(secondManifestRaw, &secondManifest); err != nil {
		t.Fatalf("decode second offline manifest: %v", err)
	}
	if secondManifest.VersionScheme != "site-content-v1" || secondManifest.Version != firstSiteVersion {
		t.Errorf("site offline content version changed across identical builds: first=%q second=%+v", firstSiteVersion, secondManifest)
	}

	if info, err := os.Stat(firstReleaseDir); err != nil || !info.IsDir() {
		t.Fatalf("previous release dir %s not preserved: err=%v", firstReleaseDir, err)
	}
	entries, err := os.ReadDir(filepath.Join(staticRoot, "releases"))
	if err != nil {
		t.Fatalf("read releases dir: %v", err)
	}
	releaseCount := 0
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".tmp-") {
			t.Errorf("leftover temporary release directory %q", name)
		}
		if e.IsDir() && !strings.HasPrefix(name, ".") {
			releaseCount++
		}
	}
	if releaseCount != 2 {
		t.Fatalf("release dir count = %d, want 2 (current + previous)", releaseCount)
	}
}
