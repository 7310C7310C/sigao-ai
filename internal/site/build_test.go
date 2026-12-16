package site_test

import (
	"context"
	"os"
	"path/filepath"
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
	if !strings.Contains(bookHTML, "本卷导读") || !strings.Contains(bookHTML, "创造、原罪、应许与盟约") {
		t.Error("book page missing curated intro")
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
	if releaseCount < 2 {
		t.Fatalf("release dir count = %d, want >= 2", releaseCount)
	}
}
