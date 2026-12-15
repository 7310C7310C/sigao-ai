package importer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/7310C7310C/sigao-ai/internal/db"
	"github.com/xuri/excelize/v2"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Migrate(context.Background(), sqlDB); err != nil {
		t.Fatalf("migrate test db: %v", err)
	}
	return sqlDB
}

func writeTestXLSX(t *testing.T, rows [][]any) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bible.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	for r, row := range rows {
		for c, val := range row {
			cell, err := excelize.CoordinatesToCellName(c+1, r+1)
			if err != nil {
				t.Fatalf("cell name: %v", err)
			}
			if err := f.SetCellValue(sheet, cell, val); err != nil {
				t.Fatalf("set cell: %v", err)
			}
		}
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("save xlsx: %v", err)
	}
	return path
}

func writeTestCSV(t *testing.T, name string, records [][]string, bom bool) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	var buf bytes.Buffer
	if bom {
		buf.WriteString("\ufeff")
	}
	w := csv.NewWriter(&buf)
	if err := w.WriteAll(records); err != nil {
		t.Fatalf("write csv: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write csv file: %v", err)
	}
	return path
}

func hasErr(messages []string, parts ...string) bool {
	for _, msg := range messages {
		matched := true
		for _, part := range parts {
			if !strings.Contains(msg, part) {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

func queryCount(t *testing.T, sqlDB *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := sqlDB.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("query count %q: %v", query, err)
	}
	return n
}

type bookRow struct {
	id           int64
	slug         string
	code         string
	name         string
	testament    string
	category     string
	orderIndex   int
	chapterCount int
}

func queryBooks(t *testing.T, sqlDB *sql.DB) []bookRow {
	t.Helper()
	rows, err := sqlDB.QueryContext(context.Background(),
		`SELECT id, slug, code, name, testament, category, order_index, chapter_count FROM books ORDER BY order_index`)
	if err != nil {
		t.Fatalf("query books: %v", err)
	}
	defer rows.Close()
	var out []bookRow
	for rows.Next() {
		var b bookRow
		if err := rows.Scan(&b.id, &b.slug, &b.code, &b.name, &b.testament, &b.category, &b.orderIndex, &b.chapterCount); err != nil {
			t.Fatalf("scan book: %v", err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("books rows: %v", err)
	}
	return out
}

type verseRow struct {
	bookSlug  string
	chapter   int
	verseRef  string
	lineIndex int
	kind      string
	text      string
	hash      string
}

func queryVerses(t *testing.T, sqlDB *sql.DB) []verseRow {
	t.Helper()
	rows, err := sqlDB.QueryContext(context.Background(),
		`SELECT b.slug, v.chapter, v.verse_ref, v.line_index, v.type, v.text, v.content_hash
		 FROM verses v JOIN books b ON b.id = v.book_id
		 ORDER BY b.order_index, v.chapter, v.line_index`)
	if err != nil {
		t.Fatalf("query verses: %v", err)
	}
	defer rows.Close()
	var out []verseRow
	for rows.Next() {
		var v verseRow
		if err := rows.Scan(&v.bookSlug, &v.chapter, &v.verseRef, &v.lineIndex, &v.kind, &v.text, &v.hash); err != nil {
			t.Fatalf("scan verse: %v", err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("verses rows: %v", err)
	}
	return out
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return fmt.Sprintf("%x", sum[:])
}

func TestParseFileXLSX(t *testing.T) {
	path := writeTestXLSX(t, [][]any{
		{"约别", "经卷类别", "卷名", "章", "节", "经文内容", "备注"},
		{" 旧约 ", " 律法 ", " 创世纪 ", float64(1), "1", " 起初 ", "忽略"},
		{"旧约", "律法", "创世纪", "1.0", "", " 注一 ", ""},
		{"旧约", "律法", "创世纪", "2", "1", "第二章", ""},
		{"新约", "福音", "玛窦福音", "1", "1", "亚巴郎", ""},
	})
	rows, err := ParseFile(path)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("len(rows) = %d, want 4", len(rows))
	}
	want := []Row{
		{RowNumber: 2, Testament: "旧约", Category: "律法", BookName: "创世纪", ChapterRaw: "1", VerseRef: "1", Text: "起初"},
		{RowNumber: 3, Testament: "旧约", Category: "律法", BookName: "创世纪", ChapterRaw: "1", VerseRef: "", Text: "注一"},
		{RowNumber: 4, Testament: "旧约", Category: "律法", BookName: "创世纪", ChapterRaw: "2", VerseRef: "1", Text: "第二章"},
		{RowNumber: 5, Testament: "新约", Category: "福音", BookName: "玛窦福音", ChapterRaw: "1", VerseRef: "1", Text: "亚巴郎"},
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("rows[%d] = %+v, want %+v", i, rows[i], want[i])
		}
	}
}

func TestParseFileCSVHeaderAliasBOM(t *testing.T) {
	path := writeTestCSV(t, "bible.CSV", [][]string{
		{"约别", " 经卷类别 ", "书卷", "章", "节", "经文内容", "额外"},
		{"新约", "福音", "玛窦福音", "1", "1", "亚巴郎之子"},
		{"新约", "福音", "玛窦福音", "1.0", "", " 注一 "},
	}, true)
	rows, err := ParseFile(path)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2", len(rows))
	}
	want := []Row{
		{RowNumber: 2, Testament: "新约", Category: "福音", BookName: "玛窦福音", ChapterRaw: "1", VerseRef: "1", Text: "亚巴郎之子"},
		{RowNumber: 3, Testament: "新约", Category: "福音", BookName: "玛窦福音", ChapterRaw: "1", VerseRef: "", Text: "注一"},
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("rows[%d] = %+v, want %+v", i, rows[i], want[i])
		}
	}
}

func TestParseFileErrors(t *testing.T) {
	t.Run("missing required header", func(t *testing.T) {
		path := writeTestCSV(t, "missing.csv", [][]string{
			{"约别", "经卷类别", "卷名", "章", "节"},
			{"旧约", "律法", "创世纪", "1", "1"},
		}, false)
		_, err := ParseFile(path)
		if err == nil || !strings.Contains(err.Error(), "经文内容") {
			t.Fatalf("err = %v, want missing 经文内容", err)
		}
	})
	t.Run("missing book header alias", func(t *testing.T) {
		path := writeTestCSV(t, "missing-book.csv", [][]string{
			{"约别", "经卷类别", "章", "节", "经文内容"},
			{"旧约", "律法", "1", "1", "x"},
		}, false)
		_, err := ParseFile(path)
		if err == nil || !strings.Contains(err.Error(), "卷名") {
			t.Fatalf("err = %v, want missing 卷名", err)
		}
	})
	t.Run("no data rows", func(t *testing.T) {
		path := writeTestCSV(t, "header-only.csv", [][]string{
			{"约别", "经卷类别", "卷名", "章", "节", "经文内容"},
		}, false)
		if _, err := ParseFile(path); err == nil {
			t.Fatal("expected error for header-only csv")
		}
	})
	t.Run("empty file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "empty.csv")
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ParseFile(path); err == nil {
			t.Fatal("expected error for empty csv")
		}
	})
	t.Run("unsupported extension", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "bible.xls")
		if err := os.WriteFile(path, []byte("dummy"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := ParseFile(path)
		if err == nil || !strings.Contains(err.Error(), "不支持") {
			t.Fatalf("err = %v, want unsupported type", err)
		}
	})
	t.Run("missing file", func(t *testing.T) {
		if _, err := ParseFile(filepath.Join(t.TempDir(), "nope.xlsx")); err == nil {
			t.Fatal("expected error for missing xlsx")
		}
	})
}

func TestBookSlugMap(t *testing.T) {
	if len(bookSlugs) != 73 {
		t.Fatalf("len(bookSlugs) = %d, want 73", len(bookSlugs))
	}
	seen := make(map[string]string, len(bookSlugs))
	for name, slug := range bookSlugs {
		if slug == "" {
			t.Errorf("empty slug for %s", name)
		}
		if prev, dup := seen[slug]; dup {
			t.Errorf("duplicate slug %q for %s and %s", slug, prev, name)
		}
		seen[slug] = name
	}
}

func TestValidate(t *testing.T) {
	rows := []Row{
		{RowNumber: 2, Testament: " 旧约 ", Category: "律法", BookName: "创世纪", ChapterRaw: "1", VerseRef: "1", Text: " 起初 "},
		{RowNumber: 3, Testament: "旧约", Category: "律法", BookName: "创世纪", ChapterRaw: "1.0", VerseRef: "", Text: "注"},
		{RowNumber: 4, Testament: "旧约", Category: "律法", BookName: "创世纪", ChapterRaw: "2", VerseRef: "1", Text: "重复节号"},
		{RowNumber: 5, Testament: "旧约", Category: "律法", BookName: "创世纪", ChapterRaw: "2", VerseRef: "1", Text: "重复节号"},
		{RowNumber: 6, Testament: "新约", Category: "律法", BookName: "创世纪", ChapterRaw: "1", VerseRef: "1", Text: "约别不一致"},
		{RowNumber: 7, Testament: "旧约", Category: "先知", BookName: "创世纪", ChapterRaw: "1", VerseRef: "1", Text: "类别不一致"},
		{RowNumber: 8, Testament: "旧约", Category: "", BookName: "出谷纪", ChapterRaw: "0", VerseRef: "1", Text: "章无效"},
		{RowNumber: 9, Testament: "旧约", Category: "", BookName: "出谷纪", ChapterRaw: "abc", VerseRef: "1", Text: "章无效"},
		{RowNumber: 10, Testament: "旧约", Category: "", BookName: "出谷纪", ChapterRaw: "1", VerseRef: "1", Text: "   "},
		{RowNumber: 11, Testament: "", Category: "", BookName: "出谷纪", ChapterRaw: "1", VerseRef: "1", Text: "约别为空"},
		{RowNumber: 12, Testament: "旧约", Category: "", BookName: "", ChapterRaw: "1", VerseRef: "1", Text: "卷名为空"},
		{RowNumber: 13, Testament: "旧约", Category: "", BookName: "出谷纪", ChapterRaw: "1", VerseRef: "", Text: " 合法内容 "},
	}
	valid, warnings, errs := Validate(rows)
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
	if len(valid) != 5 {
		t.Fatalf("len(valid) = %d, want 5: %+v", len(valid), valid)
	}
	wantValid := []ValidRow{
		{RowNumber: 2, Testament: "旧约", Category: "律法", BookName: "创世纪", Chapter: 1, VerseRef: "1", Text: "起初"},
		{RowNumber: 3, Testament: "旧约", Category: "律法", BookName: "创世纪", Chapter: 1, VerseRef: "", Text: "注"},
		{RowNumber: 4, Testament: "旧约", Category: "律法", BookName: "创世纪", Chapter: 2, VerseRef: "1", Text: "重复节号"},
		{RowNumber: 5, Testament: "旧约", Category: "律法", BookName: "创世纪", Chapter: 2, VerseRef: "1", Text: "重复节号"},
		{RowNumber: 13, Testament: "旧约", Category: "其他", BookName: "出谷纪", Chapter: 1, VerseRef: "", Text: "合法内容"},
	}
	for i := range wantValid {
		if valid[i] != wantValid[i] {
			t.Errorf("valid[%d] = %+v, want %+v", i, valid[i], wantValid[i])
		}
	}
	if len(errs) != 7 {
		t.Fatalf("len(errs) = %d, want 7: %v", len(errs), errs)
	}
	checks := []struct {
		parts []string
	}{
		{[]string{"第 6 行", "约别", "不一致"}},
		{[]string{"第 7 行", "经卷类别", "不一致"}},
		{[]string{"第 8 行", "章", "0"}},
		{[]string{"第 9 行", "章", "abc"}},
		{[]string{"第 10 行", "经文内容"}},
		{[]string{"第 11 行", "约别"}},
		{[]string{"第 12 行", "卷名"}},
	}
	for _, c := range checks {
		if !hasErr(errs, c.parts...) {
			t.Errorf("errs = %v, missing error containing %v", errs, c.parts)
		}
	}
}

func TestValidateUnknownBookAndErrorCap(t *testing.T) {
	t.Run("unknown book warning", func(t *testing.T) {
		rows := []Row{
			{RowNumber: 2, Testament: "新约", Category: "", BookName: "多默福音", ChapterRaw: "1", VerseRef: "1", Text: "x"},
			{RowNumber: 3, Testament: "新约", Category: "其他", BookName: "多默福音", ChapterRaw: "1", VerseRef: "2", Text: "y"},
		}
		valid, warnings, errs := Validate(rows)
		if len(errs) != 0 {
			t.Fatalf("errs = %v, want none", errs)
		}
		if len(valid) != 2 {
			t.Fatalf("len(valid) = %d, want 2", len(valid))
		}
		if valid[0].Category != "其他" || valid[1].Category != "其他" {
			t.Errorf("categories = %q, %q, want 其他", valid[0].Category, valid[1].Category)
		}
		if len(warnings) != 1 || !hasErr(warnings, "多默福音") {
			t.Errorf("warnings = %v, want one unknown-book warning", warnings)
		}
	})

	t.Run("error cap", func(t *testing.T) {
		rows := make([]Row, 0, 205)
		for i := 0; i < 205; i++ {
			rows = append(rows, Row{
				RowNumber: i + 2, Testament: "旧约", Category: "律法", BookName: "创世纪",
				ChapterRaw: "1", VerseRef: "1", Text: "",
			})
		}
		valid, _, errs := Validate(rows)
		if len(valid) != 0 {
			t.Errorf("len(valid) = %d, want 0", len(valid))
		}
		if len(errs) != 201 {
			t.Fatalf("len(errs) = %d, want 201 (200 capped + summary)", len(errs))
		}
		if !strings.HasPrefix(errs[0], "第 2 行：") {
			t.Errorf("errs[0] = %q, want row prefix", errs[0])
		}
		if !strings.Contains(errs[len(errs)-1], "另有 5 个错误") {
			t.Errorf("last err = %q, want suppressed summary", errs[len(errs)-1])
		}
	})
}

func TestImportFileXLSX(t *testing.T) {
	ctx := context.Background()
	sqlDB := openTestDB(t)
	promptsBefore := queryCount(t, sqlDB, `SELECT COUNT(*) FROM ai_prompts`)

	// Pre-existing data that the import must replace.
	if _, err := sqlDB.ExecContext(ctx, `INSERT INTO translations (code, name, lang) VALUES ('old', '旧译本', 'zh')`); err != nil {
		t.Fatalf("seed translation: %v", err)
	}
	res, err := sqlDB.ExecContext(ctx,
		`INSERT INTO books (slug, code, name, testament, category, order_index, chapter_count) VALUES ('old-book', 'old-book', '旧卷', '新约', '其他', 1, 1)`)
	if err != nil {
		t.Fatalf("seed book: %v", err)
	}
	oldBookID, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("seed book id: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO verses (translation_id, book_id, chapter, verse_ref, line_index, type, text, content_hash)
		 VALUES ((SELECT id FROM translations WHERE code='old'), ?, 1, '1', 1, 'verse', '旧经文', '')`, oldBookID); err != nil {
		t.Fatalf("seed verse: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO ai_responses (book_id, chapter, function_type, lang, input_hash, prompt_hash, model, content_md, content_html)
		 VALUES (?, 1, 'summary', 'zh', 'ih', 'ph', 'model-x', 'md', 'html')`, oldBookID); err != nil {
		t.Fatalf("seed ai_response: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx, `INSERT INTO ai_usage (day, calls, tokens) VALUES ('2026-12-15', 3, 120)`); err != nil {
		t.Fatalf("seed ai_usage: %v", err)
	}

	path := writeTestXLSX(t, [][]any{
		{"约别", "经卷类别", "卷名", "章", "节", "经文内容", "备注"},
		{"新约", "福音", "玛窦福音", 1, "1", "亚巴郎之子", ""},
		{"新约", "福音", "玛窦福音", 1, "2", "亚巴郎生依撒格", ""},
		{"新约", "福音", "玛窦福音", 1, "", "注：族谱", ""},
		{"旧约", "律法", "创世纪", 1, "1", "起初", ""},
		{"旧约", "律法", "创世纪", 1, "", " 注一 ", ""},
		{"旧约", "律法", "创世纪", 2, "1", "第二章", ""},
		{"新约", "历史", "宗徒大事录", 1, "1", "第一条", ""},
	})

	rep, err := ImportFile(ctx, sqlDB, path)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("unexpected validation errors: %v", rep.Errors)
	}
	if len(rep.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", rep.Warnings)
	}
	if rep.Rows != 7 || rep.Books != 3 || rep.Chapters != 4 || rep.Verses != 5 || rep.Notes != 2 {
		t.Fatalf("rep = %+v, want Rows=7 Books=3 Chapters=4 Verses=5 Notes=2", rep)
	}

	// Translation (autoincrement reset by sqlite_sequence cleanup).
	if got := queryCount(t, sqlDB, `SELECT COUNT(*) FROM translations`); got != 1 {
		t.Fatalf("translations count = %d, want 1", got)
	}
	var transID int64
	var transCode, transName, transLang string
	if err := sqlDB.QueryRowContext(ctx, `SELECT id, code, name, lang FROM translations`).Scan(&transID, &transCode, &transName, &transLang); err != nil {
		t.Fatalf("query translation: %v", err)
	}
	if transID != 1 || transCode != "sigao_cn" || transName != "思高(简体)" || transLang != "zh" {
		t.Fatalf("translation = (%d, %q, %q, %q)", transID, transCode, transName, transLang)
	}

	// Books in canonical order with slugs/categories/chapter counts.
	books := queryBooks(t, sqlDB)
	wantBooks := []bookRow{
		{id: 1, slug: "genesis", code: "genesis", name: "创世纪", testament: "旧约", category: "律法", orderIndex: 1, chapterCount: 2},
		{id: 2, slug: "matthew", code: "matthew", name: "玛窦福音", testament: "新约", category: "福音", orderIndex: 2, chapterCount: 1},
		{id: 3, slug: "acts", code: "acts", name: "宗徒大事录", testament: "新约", category: "历史", orderIndex: 3, chapterCount: 1},
	}
	if len(books) != len(wantBooks) {
		t.Fatalf("len(books) = %d, want %d: %+v", len(books), len(wantBooks), books)
	}
	for i := range wantBooks {
		if books[i] != wantBooks[i] {
			t.Errorf("books[%d] = %+v, want %+v", i, books[i], wantBooks[i])
		}
	}

	// Verses: line_index per book/chapter, note rows, hashes.
	verses := queryVerses(t, sqlDB)
	if len(verses) != 7 {
		t.Fatalf("len(verses) = %d, want 7: %+v", len(verses), verses)
	}
	type vkey struct {
		book    string
		chapter int
		line    int
	}
	byKey := make(map[vkey]verseRow, len(verses))
	for _, v := range verses {
		byKey[vkey{v.bookSlug, v.chapter, v.lineIndex}] = v
		if v.hash != sha256Hex(v.text) {
			t.Errorf("verse %+v hash mismatch, want %s", v, sha256Hex(v.text))
		}
	}
	checkVerse := func(book string, chapter, line int, verseRef, kind, text string) {
		t.Helper()
		v, ok := byKey[vkey{book, chapter, line}]
		if !ok {
			t.Errorf("missing verse %s %d:%d", book, chapter, line)
			return
		}
		if v.verseRef != verseRef || v.kind != kind || v.text != text {
			t.Errorf("verse %s %d:%d = (ref=%q type=%q text=%q), want (ref=%q type=%q text=%q)",
				book, chapter, line, v.verseRef, v.kind, v.text, verseRef, kind, text)
		}
	}
	checkVerse("genesis", 1, 1, "1", "verse", "起初")
	checkVerse("genesis", 1, 2, "", "note", "注一")
	checkVerse("genesis", 2, 1, "1", "verse", "第二章")
	checkVerse("matthew", 1, 1, "1", "verse", "亚巴郎之子")
	checkVerse("matthew", 1, 2, "2", "verse", "亚巴郎生依撒格")
	checkVerse("matthew", 1, 3, "", "note", "注：族谱")
	checkVerse("acts", 1, 1, "1", "verse", "第一条")

	// ai_responses is cleared; ai_usage and ai_prompts are untouched.
	if got := queryCount(t, sqlDB, `SELECT COUNT(*) FROM ai_responses`); got != 0 {
		t.Errorf("ai_responses count = %d, want 0", got)
	}
	var calls, tokens int
	if err := sqlDB.QueryRowContext(ctx, `SELECT calls, tokens FROM ai_usage WHERE day = '2026-12-15'`).Scan(&calls, &tokens); err != nil {
		t.Fatalf("query ai_usage: %v", err)
	}
	if calls != 3 || tokens != 120 {
		t.Errorf("ai_usage = (%d, %d), want (3, 120)", calls, tokens)
	}
	if got := queryCount(t, sqlDB, `SELECT COUNT(*) FROM ai_prompts`); got != promptsBefore {
		t.Errorf("ai_prompts count = %d, want %d", got, promptsBefore)
	}
}

func TestImportFileCSVUnknownBookSlugs(t *testing.T) {
	ctx := context.Background()
	sqlDB := openTestDB(t)
	path := writeTestCSV(t, "bible.csv", [][]string{
		{"约别", "经卷类别", "书卷", "章", "节", "经文内容"},
		{"新约", "福音", "玛窦福音", "1", "1", "亚巴郎"},
		{"旧约", "律法", "创世纪", "1", "1", "起初"},
		{"新约", "", "多默福音", "1", "1", "多默一"},
		{"新约", "其他", "某书", "1", "1", "某书一"},
	}, true)
	rep, err := ImportFile(ctx, sqlDB, path)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", rep.Errors)
	}
	if rep.Rows != 4 || rep.Books != 4 || rep.Chapters != 4 || rep.Verses != 4 || rep.Notes != 0 {
		t.Fatalf("rep = %+v", rep)
	}
	if len(rep.Warnings) != 2 {
		t.Fatalf("warnings = %v, want 2 unknown-book warnings", rep.Warnings)
	}
	if !hasErr(rep.Warnings, "多默福音") || !hasErr(rep.Warnings, "某书") {
		t.Errorf("warnings = %v, want names of unknown books", rep.Warnings)
	}
	books := queryBooks(t, sqlDB)
	want := []bookRow{
		{id: 1, slug: "genesis", code: "genesis", name: "创世纪", testament: "旧约", category: "律法", orderIndex: 1, chapterCount: 1},
		{id: 2, slug: "matthew", code: "matthew", name: "玛窦福音", testament: "新约", category: "福音", orderIndex: 2, chapterCount: 1},
		{id: 3, slug: "book-1", code: "book-1", name: "多默福音", testament: "新约", category: "其他", orderIndex: 3, chapterCount: 1},
		{id: 4, slug: "book-2", code: "book-2", name: "某书", testament: "新约", category: "其他", orderIndex: 4, chapterCount: 1},
	}
	if len(books) != len(want) {
		t.Fatalf("len(books) = %d, want %d", len(books), len(want))
	}
	for i := range want {
		if books[i] != want[i] {
			t.Errorf("books[%d] = %+v, want %+v", i, books[i], want[i])
		}
	}
}

func TestImportFileValidationErrorLeavesDBUntouched(t *testing.T) {
	ctx := context.Background()
	sqlDB := openTestDB(t)
	promptsBefore := queryCount(t, sqlDB, `SELECT COUNT(*) FROM ai_prompts`)

	good := writeTestCSV(t, "good.csv", [][]string{
		{"约别", "经卷类别", "卷名", "章", "节", "经文内容"},
		{"旧约", "律法", "创世纪", "1", "1", "起初"},
	}, false)
	rep, err := ImportFile(ctx, sqlDB, good)
	if err != nil || len(rep.Errors) != 0 {
		t.Fatalf("initial import failed: rep=%+v err=%v", rep, err)
	}
	var bookID int64
	if err := sqlDB.QueryRowContext(ctx, `SELECT id FROM books LIMIT 1`).Scan(&bookID); err != nil {
		t.Fatalf("query book id: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO ai_responses (book_id, chapter, function_type, lang, input_hash, prompt_hash, model, content_md, content_html)
		 VALUES (?, 1, 'summary', 'zh', 'ih', 'ph', 'm', 'md', 'html')`, bookID); err != nil {
		t.Fatalf("seed ai_response: %v", err)
	}

	bad := writeTestCSV(t, "bad.csv", [][]string{
		{"约别", "经卷类别", "书卷", "章", "节", "经文内容"},
		{"新约", "其他", "多默福音", "abc", "1", "无效章节"},
	}, false)
	rep, err = ImportFile(ctx, sqlDB, bad)
	if err != nil {
		t.Fatalf("ImportFile returned system error for validation failure: %v", err)
	}
	if rep.Rows != 1 || rep.Books != 0 || rep.Chapters != 0 || rep.Verses != 0 || rep.Notes != 0 {
		t.Errorf("rep = %+v, want Rows=1 with zero counts", rep)
	}
	if !hasErr(rep.Errors, "第 2 行", "章") {
		t.Errorf("errors = %v, want row 2 chapter error", rep.Errors)
	}
	if len(rep.Warnings) != 1 || !hasErr(rep.Warnings, "多默福音") {
		t.Errorf("warnings = %v, want unknown-book warning", rep.Warnings)
	}

	// Structure error must also leave the DB untouched.
	missingHeader := writeTestCSV(t, "missing-header.csv", [][]string{
		{"约别", "经卷类别"},
		{"旧约", "律法"},
	}, false)
	if _, err := ImportFile(ctx, sqlDB, missingHeader); err == nil {
		t.Fatal("expected error for missing header file")
	}

	// Old rows are all intact, including ai_responses.
	if got := queryCount(t, sqlDB, `SELECT COUNT(*) FROM translations`); got != 1 {
		t.Errorf("translations count = %d, want 1", got)
	}
	if got := queryCount(t, sqlDB, `SELECT COUNT(*) FROM books`); got != 1 {
		t.Errorf("books count = %d, want 1", got)
	}
	if got := queryCount(t, sqlDB, `SELECT COUNT(*) FROM verses`); got != 1 {
		t.Errorf("verses count = %d, want 1", got)
	}
	if got := queryCount(t, sqlDB, `SELECT COUNT(*) FROM ai_responses`); got != 1 {
		t.Errorf("ai_responses count = %d, want 1", got)
	}
	books := queryBooks(t, sqlDB)
	if len(books) != 1 || books[0].slug != "genesis" || books[0].name != "创世纪" {
		t.Errorf("books changed after failed import: %+v", books)
	}
	verses := queryVerses(t, sqlDB)
	if len(verses) != 1 || verses[0].text != "起初" {
		t.Errorf("verses changed after failed import: %+v", verses)
	}
	if got := queryCount(t, sqlDB, `SELECT COUNT(*) FROM ai_prompts`); got != promptsBefore {
		t.Errorf("ai_prompts count = %d, want %d", got, promptsBefore)
	}
}

func TestImportFileRollbackOnDBError(t *testing.T) {
	ctx := context.Background()
	sqlDB := openTestDB(t)
	promptsBefore := queryCount(t, sqlDB, `SELECT COUNT(*) FROM ai_prompts`)

	fileA := writeTestCSV(t, "a.csv", [][]string{
		{"约别", "经卷类别", "卷名", "章", "节", "经文内容"},
		{"旧约", "律法", "创世纪", "1", "1", "起初"},
	}, false)
	if rep, err := ImportFile(ctx, sqlDB, fileA); err != nil || len(rep.Errors) != 0 {
		t.Fatalf("initial import failed: rep=%+v err=%v", rep, err)
	}
	var bookID int64
	if err := sqlDB.QueryRowContext(ctx, `SELECT id FROM books LIMIT 1`).Scan(&bookID); err != nil {
		t.Fatalf("query book id: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO ai_responses (book_id, chapter, function_type, lang, input_hash, prompt_hash, model, content_md, content_html)
		 VALUES (?, 1, 'summary', 'zh', 'ih', 'ph', 'm', 'md', 'html')`, bookID); err != nil {
		t.Fatalf("seed ai_response: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx,
		`CREATE TRIGGER fail_verse_insert BEFORE INSERT ON verses BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	fileB := writeTestCSV(t, "b.csv", [][]string{
		{"约别", "经卷类别", "卷名", "章", "节", "经文内容"},
		{"新约", "福音", "玛窦福音", "1", "1", "亚巴郎"},
	}, false)
	if _, err := ImportFile(ctx, sqlDB, fileB); err == nil {
		t.Fatal("expected error when verse insert fails")
	}

	if got := queryCount(t, sqlDB, `SELECT COUNT(*) FROM translations`); got != 1 {
		t.Errorf("translations count = %d, want 1", got)
	}
	if got := queryCount(t, sqlDB, `SELECT COUNT(*) FROM books`); got != 1 {
		t.Errorf("books count = %d, want 1", got)
	}
	if got := queryCount(t, sqlDB, `SELECT COUNT(*) FROM verses`); got != 1 {
		t.Errorf("verses count = %d, want 1", got)
	}
	if got := queryCount(t, sqlDB, `SELECT COUNT(*) FROM ai_responses`); got != 1 {
		t.Errorf("ai_responses count = %d, want 1 (delete must roll back)", got)
	}
	books := queryBooks(t, sqlDB)
	if len(books) != 1 || books[0].slug != "genesis" {
		t.Errorf("books after rollback = %+v, want genesis only", books)
	}
	verses := queryVerses(t, sqlDB)
	if len(verses) != 1 || verses[0].text != "起初" {
		t.Errorf("verses after rollback = %+v, want original verse", verses)
	}
	if got := queryCount(t, sqlDB, `SELECT COUNT(*) FROM ai_prompts`); got != promptsBefore {
		t.Errorf("ai_prompts count = %d, want %d", got, promptsBefore)
	}
}
