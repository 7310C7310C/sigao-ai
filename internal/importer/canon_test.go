package importer

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/7310C7310C/sigao-ai/internal/db"
)

func canonSortedBookNames() []string {
	names := make([]string, 0, len(bookSlugs))
	for name := range bookSlugs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func canonTestamentFor(index int) string {
	// The Catholic canon used by this site has 46 Old Testament books and 27 New Testament books.
	if index < 46 {
		return "旧约"
	}
	return "新约"
}

func canonValidRow(name, testament string, rowNumber, chapter int, verseRef, text string) ValidRow {
	return ValidRow{
		RowNumber: rowNumber,
		Testament: testament,
		Category:  "其他",
		BookName:  name,
		Chapter:   chapter,
		VerseRef:  verseRef,
		Text:      text,
	}
}

func canonHasError(errs []string, substrings ...string) bool {
	for _, msg := range errs {
		matched := true
		for _, part := range substrings {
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

func TestValidateCanonPartialRows(t *testing.T) {
	names := canonSortedBookNames()
	if len(names) != CanonFullBooks {
		t.Fatalf("bookSlugs has %d entries, want %d", len(names), CanonFullBooks)
	}
	valid := make([]ValidRow, 0, len(names))
	for i, name := range names {
		valid = append(valid, canonValidRow(name, canonTestamentFor(i), i+2, 1, "1", "x"))
	}

	errs := ValidateCanon(valid)
	if !canonHasError(errs, "经文行数") {
		t.Fatalf("ValidateCanon(73 rows) = %v, want error containing 经文行数", errs)
	}
	if canonHasError(errs, "缺少书卷") {
		t.Errorf("ValidateCanon(73 rows) = %v, must not report missing books", errs)
	}
}

func TestValidateCanonMissingBook(t *testing.T) {
	names := canonSortedBookNames()
	if len(names) != CanonFullBooks {
		t.Fatalf("bookSlugs has %d entries, want %d", len(names), CanonFullBooks)
	}
	removed := names[0]
	valid := make([]ValidRow, 0, len(names)-1)
	rowNumber := 2
	for i, name := range names {
		if name == removed {
			continue
		}
		valid = append(valid, canonValidRow(name, canonTestamentFor(i), rowNumber, 1, "1", "x"))
		rowNumber++
	}

	errs := ValidateCanon(valid)
	if !canonHasError(errs, "缺少书卷") {
		t.Errorf("ValidateCanon(missing %s) = %v, want error containing 缺少书卷", removed, errs)
	}
	if !canonHasError(errs, "书卷数量为 72") {
		t.Errorf("ValidateCanon(missing %s) = %v, want error containing 书卷数量为 72", removed, errs)
	}
	if !canonHasError(errs, "经文行数") {
		t.Errorf("ValidateCanon(missing %s) = %v, want error containing 经文行数", removed, errs)
	}
}

func TestValidateCanonFullRows(t *testing.T) {
	names := canonSortedBookNames()
	if len(names) != CanonFullBooks {
		t.Fatalf("bookSlugs has %d entries, want %d", len(names), CanonFullBooks)
	}
	// Build a synthetic full canon with exactly CanonChapters distinct chapters
	// and at least CanonMinRows rows.
	type pair struct {
		idx     int
		chapter int
	}
	pairs := make([]pair, 0, CanonChapters)
	for i := 0; i < CanonChapters; i++ {
		idx := i % len(names)
		chapter := i/len(names) + 1
		pairs = append(pairs, pair{idx: idx, chapter: chapter})
	}
	// Chapters are unique per (book, chapter) only if chapter assignment is
	// unique per book; distribute chapters sequentially per book instead.
	pairs = pairs[:0]
	chaptersPerBook := CanonChapters / len(names)
	extra := CanonChapters % len(names)
	for idx := range names {
		n := chaptersPerBook
		if idx < extra {
			n++
		}
		for ch := 1; ch <= n; ch++ {
			pairs = append(pairs, pair{idx: idx, chapter: ch})
		}
	}
	if len(pairs) != CanonChapters {
		t.Fatalf("pairs = %d, want %d", len(pairs), CanonChapters)
	}
	valid := make([]ValidRow, 0, CanonMinRows+len(pairs))
	for i := 0; i < CanonMinRows; i++ {
		p := pairs[i%len(pairs)]
		valid = append(valid, canonValidRow(names[p.idx], canonTestamentFor(p.idx), i+2, p.chapter, "1", "x"))
	}

	if errs := ValidateCanon(valid); len(errs) != 0 {
		t.Fatalf("ValidateCanon(%d rows across %d books, %d chapters) = %v, want no errors", len(valid), len(names), len(pairs), errs)
	}
}

func TestValidateCanonRejectsTooFewChapters(t *testing.T) {
	names := canonSortedBookNames()
	valid := make([]ValidRow, 0, CanonMinRows)
	for i := 0; i < CanonMinRows; i++ {
		idx := i % len(names)
		valid = append(valid, canonValidRow(names[idx], canonTestamentFor(idx), i+2, 1, "1", "x"))
	}
	errs := ValidateCanon(valid)
	if !canonHasError(errs, "章节数量") {
		t.Fatalf("ValidateCanon(only 73 chapters) = %v, want error containing 章节数量", errs)
	}
}

func TestImportFileCanonRejectsPartialCSV(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "canon.db"))
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Migrate(ctx, sqlDB); err != nil {
		t.Fatalf("migrate test db: %v", err)
	}

	csvPath := filepath.Join(t.TempDir(), "partial.csv")
	const csvBody = "约别,经卷类别,卷名,章,节,经文内容\n旧约,律法,创世纪,1,1,起初\n"
	if err := os.WriteFile(csvPath, []byte(csvBody), 0o644); err != nil {
		t.Fatalf("write partial csv: %v", err)
	}

	rep, err := ImportFileCanon(ctx, sqlDB, csvPath)
	if err != nil {
		t.Fatalf("ImportFileCanon returned system error for canon rejection: %v", err)
	}
	if len(rep.Errors) == 0 {
		t.Fatalf("report.Errors is empty, want canon guard errors; report=%+v", rep)
	}
	if !canonHasError(rep.Errors, "缺少书卷") {
		t.Errorf("report.Errors = %v, want error containing 缺少书卷", rep.Errors)
	}
	if !canonHasError(rep.Errors, "经文行数") {
		t.Errorf("report.Errors = %v, want error containing 经文行数", rep.Errors)
	}
	if rep.Rows != 1 || rep.Books != 0 || rep.Chapters != 0 || rep.Verses != 0 || rep.Notes != 0 {
		t.Errorf("report = %+v, want Rows=1 and zero imported counts", rep)
	}
	for _, table := range []string{"translations", "books", "verses"} {
		var count int
		if err := sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if count != 0 {
			t.Errorf("%s count = %d after rejected import, want 0", table, count)
		}
	}
}
