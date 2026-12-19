package site_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/internal/db"
	"github.com/7310C7310C/sigao-ai/internal/render"
	"github.com/7310C7310C/sigao-ai/internal/site"
	"github.com/7310C7310C/sigao-ai/internal/store"
)

// TestCIReleaseFixture builds a full-size synthetic release (73 books, 1407
// chapters) for the CI performance gate. It only runs when SIGAO_CI_DIR is set
// by the CI workflow and also leaves the SQLite DB there for the local server.
func TestCIReleaseFixture(t *testing.T) {
	dir := os.Getenv("SIGAO_CI_DIR")
	if dir == "" {
		t.Skip("SIGAO_CI_DIR not set")
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("clean fixture dir: %v", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create fixture dir: %v", err)
	}
	dbPath := filepath.Join(dir, "ci.db")
	sqlDB, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open fixture db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()
	ctx := context.Background()
	if err := db.Migrate(ctx, sqlDB); err != nil {
		t.Fatalf("migrate fixture db: %v", err)
	}
	res, err := sqlDB.ExecContext(ctx, `INSERT INTO translations (code, name, lang) VALUES ('sigao_cn', '思高(简体)', 'zh')`)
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
	// 71 additional books x 17 chapters keeps the fixture at 1407 chapters.
	for i := 0; i < 71; i++ {
		name := "测试书" + string(rune('A'+i%26)) + string(rune('0'+i/26))
		books = append(books, bookSeed{
			slug: "fixture-book-" + itoa(i+1), code: "fixture-book-" + itoa(i+1),
			name: name, testament: "新约", category: "测试", chapters: 17,
		})
	}
	verseSeq := 0
	for bi, bk := range books {
		res, err := sqlDB.ExecContext(ctx,
			`INSERT INTO books (slug, code, name, testament, category, order_index, chapter_count) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			bk.slug, bk.code, bk.name, bk.testament, bk.category, bi+1, bk.chapters)
		if err != nil {
			t.Fatalf("insert book %s: %v", bk.slug, err)
		}
		bookID, _ := res.LastInsertId()
		for ch := 1; ch <= bk.chapters; ch++ {
			verseSeq++
			text := "起初，天主创造天地。"
			if verseSeq%2 == 0 {
				text = "上主是我的牧者，我实在一无所缺。"
			}
			if _, err := sqlDB.ExecContext(ctx,
				`INSERT INTO verses (translation_id, book_id, chapter, verse_ref, line_index, type, text, content_hash)
				 VALUES (?, ?, ?, '1', 1, 'verse', ?, '')`,
				translationID, bookID, ch, text); err != nil {
				t.Fatalf("insert verse %s %d: %v", bk.slug, ch, err)
			}
		}
	}
	cfg := &config.Config{StaticRoot: filepath.Join(dir, "static"), SiteURL: "http://127.0.0.1:18080"}
	renderer, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	buildRes, err := site.NewBuilder(store.New(sqlDB), cfg, renderer).Build(ctx)
	if err != nil {
		t.Fatalf("fixture build: %v", err)
	}
	t.Logf("ci fixture release=%s pages=%d", buildRes.Release, buildRes.Pages)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
