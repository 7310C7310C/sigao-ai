package site_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/internal/db"
	"github.com/7310C7310C/sigao-ai/internal/render"
	"github.com/7310C7310C/sigao-ai/internal/site"
	"github.com/7310C7310C/sigao-ai/internal/store"
)

// TestCIReleaseFixture builds a full-size synthetic release (73 books, 1328
// chapters, 1407 pages, ~35k verses) for the CI performance gate. It mirrors
// the production page count and the long Psalms 119 page so the HTML gzip
// budgets in perf_gate.py catch shared-template regressions in CI. It only
// runs when SIGAO_CI_DIR ends in "sigao-ci" and also leaves the SQLite DB
// there for the locally started server.
func TestCIReleaseFixture(t *testing.T) {
	dir := os.Getenv("SIGAO_CI_DIR")
	if dir == "" {
		t.Skip("SIGAO_CI_DIR not set")
	}
	clean := filepath.Clean(dir)
	if !filepath.IsAbs(clean) || filepath.Base(clean) != "sigao-ci" {
		t.Fatalf("SIGAO_CI_DIR must be an absolute path ending in sigao-ci, got %q", dir)
	}
	if err := os.RemoveAll(clean); err != nil {
		t.Fatalf("clean fixture dir: %v", err)
	}
	if err := os.MkdirAll(clean, 0o755); err != nil {
		t.Fatalf("create fixture dir: %v", err)
	}
	dbPath := filepath.Join(clean, "ci.db")
	sqlDB, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open fixture db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()
	ctx := context.Background()
	if err := db.Migrate(ctx, sqlDB); err != nil {
		t.Fatalf("migrate fixture db: %v", err)
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin fixture tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `INSERT INTO translations (code, name, lang) VALUES ('sigao_cn', '思高(简体)', 'zh')`)
	if err != nil {
		t.Fatalf("insert translation: %v", err)
	}
	translationID, _ := res.LastInsertId()

	type bookSeed struct {
		slug, code, name, testament, category string
		chapters                              int
	}
	books := []bookSeed{
		{"genesis", "genesis", "创世纪", "旧约", "梅瑟五书", 50},
		{"psalms", "psalms", "圣咏集", "旧约", "智慧书", 150},
	}
	// 1328 chapters + 73 book pages + 6 fixed pages = 1407 HTML pages, matching
	// the production release size. 63 books get 16 chapters, 8 get 15.
	for i := 0; i < 71; i++ {
		chapters := 15
		if i < 63 {
			chapters = 16
		}
		books = append(books, bookSeed{
			slug: "fixture-book-" + strconv.Itoa(i+1), code: "fixture-book-" + strconv.Itoa(i+1),
			name:      fmt.Sprintf("测试书%d", i+1),
			testament: "新约", category: "测试", chapters: chapters,
		})
	}
	const charset = "天地玄黄宇宙洪荒日月盈昃辰宿列张寒来暑往秋收冬藏闰余成岁律吕调阳云腾致雨露结为霜金生丽水玉出昆冈剑号巨阙珠称夜光果珍李柰菜重芥姜海咸河淡鳞潜羽翔龙师火帝鸟官人皇始制文字乃服衣裳推位让国有虞陶唐吊民伐罪周发殷汤坐朝问道垂拱平章爱育黎首臣伏戎羌遐迩一体率宾归王鸣凤在竹白驹食场化被草木赖及万方盖此身发四大五常恭惟鞠养岂敢毁伤女慕贞洁男效才良知过必改得能莫忘罔谈彼短靡恃己长信使可覆器欲难量墨悲丝染诗赞羔羊"
	chars := []rune(charset)
	seed := uint32(20261219)
	nextRune := func(pool []rune) rune {
		seed = seed*1664525 + 1013904223
		return pool[int(seed>>8)%len(pool)]
	}
	verseSeq := 0
	for bi, bk := range books {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO books (slug, code, name, testament, category, order_index, chapter_count) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			bk.slug, bk.code, bk.name, bk.testament, bk.category, bi+1, bk.chapters)
		if err != nil {
			t.Fatalf("insert book %s: %v", bk.slug, err)
		}
		bookID, _ := res.LastInsertId()
		stmt, err := tx.PrepareContext(ctx,
			`INSERT INTO verses (translation_id, book_id, chapter, verse_ref, line_index, type, text, content_hash)
			 VALUES (?, ?, ?, ?, ?, 'verse', ?, '')`)
		if err != nil {
			t.Fatalf("prepare verse insert: %v", err)
		}
		for ch := 1; ch <= bk.chapters; ch++ {
			count := 26
			if bk.slug == "psalms" && ch == 119 {
				count = 176
			}
			for v := 1; v <= count; v++ {
				verseSeq++
				n := 21 + int(seed%7)
				pool := chars
				if bk.slug == "psalms" && ch == 119 {
					n = 16 + int(seed%7)
					pool = chars[:60]
				}
				var b strings.Builder
				if verseSeq%20 == 0 {
					b.WriteString("天主")
				}
				for i := 0; i < n; i++ {
					b.WriteRune(nextRune(pool))
				}
				if _, err := stmt.ExecContext(ctx, translationID, bookID, ch, strconv.Itoa(v), v, b.String()); err != nil {
					_ = stmt.Close()
					t.Fatalf("insert verse %s %d:%d: %v", bk.slug, ch, v, err)
				}
			}
		}
		if err := stmt.Close(); err != nil {
			t.Fatalf("close verse stmt: %v", err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit fixture tx: %v", err)
	}
	cfg := &config.Config{StaticRoot: filepath.Join(clean, "static"), SiteURL: "http://127.0.0.1:18080"}
	renderer, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	buildRes, err := site.NewBuilder(store.New(sqlDB), cfg, renderer).Build(ctx)
	if err != nil {
		t.Fatalf("fixture build: %v", err)
	}
	if buildRes.Pages != 1407 {
		t.Fatalf("fixture pages = %d, want 1407", buildRes.Pages)
	}
	t.Logf("ci fixture release=%s pages=%d verses=%d", buildRes.Release, buildRes.Pages, verseSeq)
}
