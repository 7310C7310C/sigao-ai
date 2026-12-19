package search

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/7310C7310C/sigao-ai/internal/model"
)

const (
	gen11Text   = "起初，神创造天地。"
	gen12Text   = "地是空虚混沌，渊面黑暗；神的灵运行在水面上。"
	gen13Text   = "神说：「要有光」，就有了光。"
	gen14Text   = "神爱世人。"
	ps23Text    = "耶和华是我的牧者，我必不至缺乏。"
	john316Text = "神爱世人，甚至将他的独生子赐给他们。"
	john317Text = "因为神差他的儿子降世，不是要定世人的罪，乃是要叫世人因他得救。"
	lat11Text   = `For God so loved the world, that he gave his only Son <John 3:16> & "life".`
	lat12Text   = `GOD is love; godliness & <light> 'quoted'`
)

func fixture() ([]model.Book, []model.SearchVerse) {
	books := []model.Book{
		{ID: 1, Slug: "genesis", Code: "Gen", Name: "创世记", Testament: "旧约", Category: "律法书", OrderIndex: 1},
		{ID: 2, Slug: "psalms", Code: "Ps", Name: "诗篇", Testament: "旧约", Category: "诗歌智慧书", OrderIndex: 19},
		{ID: 3, Slug: "john", Code: "John", Name: "约翰福音", Testament: "新约", Category: "福音书", OrderIndex: 43},
		{ID: 4, Slug: "gospel-john", Code: "GJ", Name: "Gospel of John", Testament: "新约", Category: "Gospel", OrderIndex: 44},
		{ID: 5, Slug: "gospel-mark", Code: "GM", Name: "Gospel of Mark", Testament: "新约", Category: "Gospel", OrderIndex: 45},
		// Duplicate entry to verify dedupe of book hits.
		{ID: 1, Slug: "genesis", Code: "Gen", Name: "创世记", Testament: "旧约", Category: "律法书", OrderIndex: 1},
	}

	genesis := func(id int64, chapter int, ref, text string, line int) model.SearchVerse {
		return model.SearchVerse{
			ID: id, BookID: 1, BookSlug: "genesis", BookName: "创世记", Testament: "旧约",
			BookOrder: 1, Chapter: chapter, VerseRef: ref, LineIndex: line, Text: text,
		}
	}
	// Verses are deliberately out of canonical order to verify that Search
	// sorts results by BookOrder, Chapter, LineIndex.
	verses := []model.SearchVerse{
		{
			ID: 6, BookID: 3, BookSlug: "john", BookName: "约翰福音", Testament: "新约",
			BookOrder: 43, Chapter: 3, VerseRef: "3:16", LineIndex: 1, Text: john316Text,
		},
		genesis(1, 1, "1:1", gen11Text, 1),
		{
			ID: 8, BookID: 4, BookSlug: "gospel-john", BookName: "Gospel of John", Testament: "新约",
			BookOrder: 44, Chapter: 1, VerseRef: "1:2", LineIndex: 2, Text: lat12Text,
		},
		genesis(2, 1, "1:2", gen12Text, 2),
		genesis(10, 1, "1:5", "", 5), // excluded: empty text
		{
			ID: 4, BookID: 2, BookSlug: "psalms", BookName: "诗篇", Testament: "旧约",
			BookOrder: 19, Chapter: 23, VerseRef: "23:1", LineIndex: 1, Text: ps23Text,
		},
		genesis(3, 1, "1:3", gen13Text, 3),
		{
			ID: 5, BookID: 4, BookSlug: "gospel-john", BookName: "Gospel of John", Testament: "新约",
			BookOrder: 44, Chapter: 1, VerseRef: "1:1", LineIndex: 1, Text: lat11Text,
		},
		{
			ID: 7, BookID: 3, BookSlug: "john", BookName: "约翰福音", Testament: "新约",
			BookOrder: 43, Chapter: 3, VerseRef: "3:17", LineIndex: 2, Text: john317Text,
		},
		genesis(9, 1, "1:4", gen14Text, 4),
		genesis(11, 1, "1:6", "   \t ", 6), // excluded: whitespace-only text
	}
	return books, verses
}

func newFixtureIndex(t *testing.T) (*Index, map[string]string) {
	t.Helper()
	books, verses := fixture()
	idx := New(books, verses)
	texts := make(map[string]string, len(verses))
	for _, v := range verses {
		if strings.TrimSpace(v.Text) == "" {
			continue
		}
		texts[v.BookSlug+" "+v.VerseRef] = v.Text
	}
	return idx, texts
}

func joinParts(parts []Part) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

func hitKeys(hits []VerseHit) []string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.BookSlug + " " + h.VerseRef
	}
	return out
}

func assertKeys(t *testing.T, hits []VerseHit, want []string) {
	t.Helper()
	got := hitKeys(hits)
	if len(got) != len(want) {
		t.Fatalf("hit keys = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("hit keys = %v, want %v", got, want)
		}
	}
}

func TestNewAndCounts(t *testing.T) {
	idx, texts := newFixtureIndex(t)
	if got, want := idx.Len(), 9; got != want {
		t.Fatalf("Len() = %d, want %d", got, want)
	}
	if got, want := idx.VerseCount(), 9; got != want {
		t.Fatalf("VerseCount() = %d, want %d", got, want)
	}
	if len(texts) != 9 {
		t.Fatalf("fixture has %d non-empty texts, want 9", len(texts))
	}

	empty := New(nil, nil)
	if empty.Len() != 0 || empty.VerseCount() != 0 {
		t.Fatalf("empty index counts = %d/%d, want 0/0", empty.Len(), empty.VerseCount())
	}
	res := empty.Search("神", 0, 0)
	if res.Total != 0 || res.TotalPages != 0 || res.Page != 1 || res.PerPage != defaultPerPage {
		t.Fatalf("empty index Search = %+v", res)
	}
}

func TestSingleCharAndMultiCharQueries(t *testing.T) {
	idx, _ := newFixtureIndex(t)

	res := idx.Search("神", 1, 50)
	if res.Total != 6 || res.TotalPages != 1 || len(res.Verses) != 6 {
		t.Fatalf("神: total=%d pages=%d hits=%d, want 6/1/6", res.Total, res.TotalPages, len(res.Verses))
	}
	assertKeys(t, res.Verses, []string{
		"genesis 1:1", "genesis 1:2", "genesis 1:3", "genesis 1:4",
		"john 3:16", "john 3:17",
	})

	res = idx.Search("神爱世人", 1, 50)
	if res.Total != 2 {
		t.Fatalf("神爱世人: total=%d, want 2", res.Total)
	}
	assertKeys(t, res.Verses, []string{"genesis 1:4", "john 3:16"})

	res = idx.Search("世人", 1, 50)
	if res.Total != 3 {
		t.Fatalf("世人: total=%d, want 3", res.Total)
	}
	assertKeys(t, res.Verses, []string{"genesis 1:4", "john 3:16", "john 3:17"})

	res = idx.Search("光", 1, 50)
	if res.Total != 1 {
		t.Fatalf("光: total=%d, want 1", res.Total)
	}
	assertKeys(t, res.Verses, []string{"genesis 1:3"})
	matchCount := 0
	for _, p := range res.Verses[0].Parts {
		if p.Match {
			matchCount++
			if p.Text != "光" {
				t.Fatalf("光 match part = %q, want %q", p.Text, "光")
			}
		}
	}
	if matchCount != 2 {
		t.Fatalf("光 match parts = %d, want 2", matchCount)
	}

	res = idx.Search("牧者", 1, 50)
	if res.Total != 1 {
		t.Fatalf("牧者: total=%d, want 1", res.Total)
	}
	assertKeys(t, res.Verses, []string{"psalms 23:1"})

	res = idx.Search("爱", 1, 50)
	if res.Total != 2 {
		t.Fatalf("爱: total=%d, want 2", res.Total)
	}
	assertKeys(t, res.Verses, []string{"genesis 1:4", "john 3:16"})

	// Single-char Latin query is case-insensitive and uses unigram postings.
	res = idx.Search("G", 1, 50)
	if res.Total != 2 {
		t.Fatalf("G: total=%d, want 2", res.Total)
	}
	assertKeys(t, res.Verses, []string{"gospel-john 1:1", "gospel-john 1:2"})
}

func TestMultiTermANDAndCaseInsensitive(t *testing.T) {
	idx, _ := newFixtureIndex(t)

	res := idx.Search("神 世人", 1, 50)
	if res.Total != 3 {
		t.Fatalf("神 世人: total=%d, want 3", res.Total)
	}
	assertKeys(t, res.Verses, []string{"genesis 1:4", "john 3:16", "john 3:17"})

	res = idx.Search("神 世人 不存在", 1, 50)
	if res.Total != 0 || len(res.Verses) != 0 {
		t.Fatalf("神 世人 不存在: total=%d hits=%d, want 0/0", res.Total, len(res.Verses))
	}

	// Outer whitespace is trimmed, internal whitespace splits terms.
	res = idx.Search("  神\t 世人 \n", 1, 50)
	if res.Query != "神\t 世人" {
		t.Fatalf("Query = %q, want %q", res.Query, "神\t 世人")
	}
	if res.Total != 3 {
		t.Fatalf("whitespace query total=%d, want 3", res.Total)
	}

	// Duplicate terms collapse without affecting AND semantics.
	res = idx.Search("神 神 神", 1, 50)
	if res.Total != 6 {
		t.Fatalf("duplicate term total=%d, want 6", res.Total)
	}

	// Case-insensitive Latin; hits sorted by canonical order (lat 1:1 then 1:2
	// even though 1:2 appears earlier in the input slice).
	res = idx.Search("  GOD LOVE  ", 1, 50)
	if res.Query != "GOD LOVE" {
		t.Fatalf("Query = %q, want %q", res.Query, "GOD LOVE")
	}
	if res.Total != 2 {
		t.Fatalf("GOD LOVE: total=%d, want 2", res.Total)
	}
	assertKeys(t, res.Verses, []string{"gospel-john 1:1", "gospel-john 1:2"})

	res = idx.Search("godliness", 1, 50)
	if res.Total != 1 {
		t.Fatalf("godliness: total=%d, want 1", res.Total)
	}
	assertKeys(t, res.Verses, []string{"gospel-john 1:2"})

	res = idx.Search("God world", 1, 50)
	if res.Total != 1 {
		t.Fatalf("God world: total=%d, want 1", res.Total)
	}
	assertKeys(t, res.Verses, []string{"gospel-john 1:1"})

	// No match: Total 0, TotalPages 0, page clamped to 1.
	res = idx.Search("zzz", 5, 10)
	if res.Total != 0 || res.TotalPages != 0 || res.Page != 1 || res.PerPage != 10 {
		t.Fatalf("zzz: %+v", res)
	}
	if len(res.Verses) != 0 || len(res.Books) != 0 {
		t.Fatalf("zzz: got %d verses, %d books, want 0/0", len(res.Verses), len(res.Books))
	}
}

func TestBookHits(t *testing.T) {
	idx, _ := newFixtureIndex(t)

	res := idx.Search("创世", 1, 20)
	if len(res.Books) != 1 {
		t.Fatalf("创世 books = %+v, want 1 hit (deduped)", res.Books)
	}
	b := res.Books[0]
	if b.ID != 1 || b.Slug != "genesis" || b.Name != "创世记" || b.Category != "律法书" || b.Testament != "旧约" {
		t.Fatalf("创世 book hit = %+v", b)
	}
	if res.Total != 0 || len(res.Verses) != 0 {
		t.Fatalf("创世 verses = %d, want 0", res.Total)
	}

	res = idx.Search("GOSPEL", 1, 20)
	if len(res.Books) != 2 {
		t.Fatalf("GOSPEL books = %+v, want 2 hits", res.Books)
	}
	if res.Books[0].ID != 4 || res.Books[1].ID != 5 {
		t.Fatalf("GOSPEL book order = %d,%d, want 4,5", res.Books[0].ID, res.Books[1].ID)
	}
	// Book hits are not paginated away even when verses are empty.
	res = idx.Search("GOSPEL", 99, 20)
	if res.Page != 1 || len(res.Books) != 2 {
		t.Fatalf("GOSPEL page 99: page=%d books=%d, want 1/2", res.Page, len(res.Books))
	}

	res = idx.Search("john", 1, 20)
	if len(res.Books) != 1 || res.Books[0].ID != 4 {
		t.Fatalf("john books = %+v, want ID 4", res.Books)
	}
	if res.Total != 1 {
		t.Fatalf("john verses total=%d, want 1", res.Total)
	}
	assertKeys(t, res.Verses, []string{"gospel-john 1:1"})
	hasJohnPart := false
	for _, p := range res.Verses[0].Parts {
		if p.Match && p.Text == "John" {
			hasJohnPart = true
		}
	}
	if !hasJohnPart {
		t.Fatalf("john highlight parts = %+v, want a match part %q", res.Verses[0].Parts, "John")
	}

	res = idx.Search("福音", 1, 20)
	if len(res.Books) != 1 || res.Books[0].ID != 3 {
		t.Fatalf("福音 books = %+v, want ID 3", res.Books)
	}

	res = idx.Search("Gospel of John", 1, 20)
	if len(res.Books) != 1 || res.Books[0].ID != 4 {
		t.Fatalf("Gospel of John books = %+v, want ID 4", res.Books)
	}
	if res.Total != 0 {
		t.Fatalf("Gospel of John verses total=%d, want 0", res.Total)
	}

	res = idx.Search("不存在", 1, 20)
	if len(res.Books) != 0 || res.Total != 0 {
		t.Fatalf("不存在: books=%d verses=%d, want 0/0", len(res.Books), res.Total)
	}
}

func TestPagination(t *testing.T) {
	idx, _ := newFixtureIndex(t)

	res := idx.Search("神", 1, 2)
	if res.Total != 6 || res.Page != 1 || res.PerPage != 2 || res.TotalPages != 3 {
		t.Fatalf("page1 meta = total:%d page:%d perPage:%d pages:%d", res.Total, res.Page, res.PerPage, res.TotalPages)
	}
	assertKeys(t, res.Verses, []string{"genesis 1:1", "genesis 1:2"})

	res = idx.Search("神", 2, 2)
	if res.Page != 2 {
		t.Fatalf("page2 Page = %d, want 2", res.Page)
	}
	assertKeys(t, res.Verses, []string{"genesis 1:3", "genesis 1:4"})

	res = idx.Search("神", 3, 2)
	if res.Page != 3 {
		t.Fatalf("page3 Page = %d, want 3", res.Page)
	}
	assertKeys(t, res.Verses, []string{"john 3:16", "john 3:17"})

	// Page above range clamps to the last page.
	res = idx.Search("神", 99, 2)
	if res.Page != 3 {
		t.Fatalf("page99 Page = %d, want 3", res.Page)
	}
	assertKeys(t, res.Verses, []string{"john 3:16", "john 3:17"})

	// Page below range clamps to 1.
	res = idx.Search("神", -5, 2)
	if res.Page != 1 {
		t.Fatalf("page-5 Page = %d, want 1", res.Page)
	}
	assertKeys(t, res.Verses, []string{"genesis 1:1", "genesis 1:2"})

	res = idx.Search("神", 0, 2)
	if res.Page != 1 {
		t.Fatalf("page0 Page = %d, want 1", res.Page)
	}

	// perPage normalization.
	for _, tc := range []struct {
		in   int
		want int
	}{
		{0, 50}, {-10, 50}, {1, 1}, {200, 200}, {201, 200}, {9999, 200},
	} {
		r := idx.Search("神", 1, tc.in)
		if r.PerPage != tc.want {
			t.Errorf("perPage %d normalized to %d, want %d", tc.in, r.PerPage, tc.want)
		}
	}

	res = idx.Search("神", 1, 50)
	if res.PerPage != 50 || res.TotalPages != 1 || len(res.Verses) != 6 {
		t.Fatalf("default perPage result = %+v", res)
	}

	// Collect all pages perPage=4 and ensure they cover every hit in order.
	var collected []string
	for page := 1; page <= 2; page++ {
		r := idx.Search("神", page, 4)
		if r.TotalPages != 2 {
			t.Fatalf("perPage 4 TotalPages = %d, want 2", r.TotalPages)
		}
		collected = append(collected, hitKeys(r.Verses)...)
	}
	wantAll := []string{
		"genesis 1:1", "genesis 1:2", "genesis 1:3", "genesis 1:4",
		"john 3:16", "john 3:17",
	}
	if strings.Join(collected, ",") != strings.Join(wantAll, ",") {
		t.Fatalf("paged collection = %v, want %v", collected, wantAll)
	}

	// Empty query: page normalized to 1, perPage default 50.
	res = idx.Search("   ", 4, 0)
	if res.Query != "" || res.Page != 1 || res.PerPage != 50 ||
		res.Total != 0 || res.TotalPages != 0 || len(res.Books) != 0 || len(res.Verses) != 0 {
		t.Fatalf("empty query result = %+v", res)
	}

	// Nil index is safe.
	var nilIdx *Index
	res = nilIdx.Search("神", 3, 500)
	if res.Query != "神" || res.Page != 1 || res.PerPage != 200 || res.Total != 0 {
		t.Fatalf("nil index result = %+v", res)
	}
	if nilIdx.Len() != 0 || nilIdx.VerseCount() != 0 {
		t.Fatalf("nil index counts = %d/%d, want 0/0", nilIdx.Len(), nilIdx.VerseCount())
	}
}

func TestHighlightParts(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		terms []string
		want  []Part
	}{
		{
			name:  "special chars and mixed case",
			text:  `<b>God</b> & "life" 'x'`,
			terms: []string{"GOD", "life"},
			want: []Part{
				{Text: "<b>", Match: false},
				{Text: "God", Match: true},
				{Text: `</b> & "`, Match: false},
				{Text: "life", Match: true},
				{Text: `" 'x'`, Match: false},
			},
		},
		{
			name:  "overlapping matches merge",
			text:  "aaaa",
			terms: []string{"aa"},
			want:  []Part{{Text: "aaaa", Match: true}},
		},
		{
			name:  "adjacent matches merge",
			text:  "abcd",
			terms: []string{"ab", "cd"},
			want:  []Part{{Text: "abcd", Match: true}},
		},
		{
			name:  "repeated Chinese term",
			text:  "要有光，就有了光",
			terms: []string{"光"},
			want: []Part{
				{Text: "要有", Match: false},
				{Text: "光", Match: true},
				{Text: "，就有了", Match: false},
				{Text: "光", Match: true},
			},
		},
		{
			name:  "no match",
			text:  "hello",
			terms: []string{"xyz"},
			want:  []Part{{Text: "hello", Match: false}},
		},
		{
			name:  "no terms",
			text:  "hello",
			terms: nil,
			want:  []Part{{Text: "hello", Match: false}},
		},
		{
			name:  "empty text",
			text:  "",
			terms: []string{"x"},
			want:  nil,
		},
		{
			name:  "mixed case preserved",
			text:  "GoD gOd",
			terms: []string{"god"},
			want: []Part{
				{Text: "GoD", Match: true},
				{Text: " ", Match: false},
				{Text: "gOd", Match: true},
			},
		},
		{
			name:  "case mapping changes byte length",
			text:  "a\u212Ab", // KELVIN SIGN lowercases to ASCII 'k'
			terms: []string{"k"},
			want: []Part{
				{Text: "a", Match: false},
				{Text: "\u212A", Match: true},
				{Text: "b", Match: false},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := highlightParts(tc.text, tc.terms)
			if joinParts(got) != tc.text {
				t.Fatalf("parts reconstruct %q, want %q", joinParts(got), tc.text)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("parts = %+v, want %+v", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("parts = %+v, want %+v", got, tc.want)
				}
			}
			for _, p := range got {
				if p.Text == "" {
					t.Fatalf("empty part in %+v", got)
				}
			}
		})
	}
}

func TestSearchHighlightingIntegrity(t *testing.T) {
	idx, texts := newFixtureIndex(t)

	queries := []struct {
		q     string
		terms []string
	}{
		{"神", []string{"神"}},
		{"神 世人", []string{"神", "世人"}},
		{"GOD LOVE", []string{"god", "love"}},
		{"love", []string{"love"}},
		{"john", []string{"john"}},
		{"光", []string{"光"}},
		{"世人", []string{"世人"}},
		{"life", []string{"life"}},
	}

	for _, tc := range queries {
		res := idx.Search(tc.q, 1, 200)
		if res.Total == 0 {
			t.Fatalf("query %q unexpectedly returned no hits", tc.q)
		}
		for _, h := range res.Verses {
			key := h.BookSlug + " " + h.VerseRef
			orig, ok := texts[key]
			if !ok {
				t.Fatalf("query %q returned unknown verse %q", tc.q, key)
			}
			if got := joinParts(h.Parts); got != orig {
				t.Fatalf("query %q verse %q: reconstructed %q, want %q", tc.q, key, got, orig)
			}
			var matched strings.Builder
			hasMatch := false
			for _, p := range h.Parts {
				if p.Text == "" {
					t.Fatalf("query %q verse %q: empty part", tc.q, key)
				}
				if p.Match {
					hasMatch = true
					matched.WriteString(p.Text)
				}
			}
			if !hasMatch {
				t.Fatalf("query %q verse %q: no highlighted part", tc.q, key)
			}
			matchedLower := strings.ToLower(matched.String())
			for _, term := range tc.terms {
				if !strings.Contains(matchedLower, term) {
					t.Fatalf("query %q verse %q: term %q missing from highlighted text %q", tc.q, key, term, matched.String())
				}
			}
		}
	}

	// Special characters are kept verbatim, not HTML-escaped or wrapped.
	res := idx.Search("john", 1, 20)
	if len(res.Verses) != 1 {
		t.Fatalf("john hits = %d, want 1", len(res.Verses))
	}
	joined := joinParts(res.Verses[0].Parts)
	if joined != lat11Text {
		t.Fatalf("john verse reconstructed %q, want %q", joined, lat11Text)
	}
	if !strings.Contains(joined, `<John 3:16> & "life".`) {
		t.Fatalf("special characters changed: %q", joined)
	}

	res = idx.Search("life", 1, 20)
	if len(res.Verses) != 1 {
		t.Fatalf("life hits = %d, want 1", len(res.Verses))
	}
	for _, p := range res.Verses[0].Parts {
		if p.Match && p.Text != "life" {
			t.Fatalf("life match part = %q, want %q", p.Text, "life")
		}
		if strings.Contains(p.Text, "<") && p.Match {
			t.Fatalf("life match part unexpectedly includes markup: %q", p.Text)
		}
	}
}

func TestQueryLimits(t *testing.T) {
	idx, _ := newFixtureIndex(t)

	// 10 distinct terms (< 100 runes) all present in lat11: matches.
	res := idx.Search("for god so loved the world that he gave his", 1, 20)
	if res.Total != 1 {
		t.Fatalf("10-term query total = %d, want 1", res.Total)
	}
	assertKeys(t, res.Verses, []string{"gospel-john 1:1"})

	// 11 terms exceeds maxTerms: rejected with empty result.
	res = idx.Search("for god so loved the world that he gave his only", 1, 20)
	if res.Total != 0 || len(res.Verses) != 0 || res.Page != 1 {
		t.Fatalf("11-term query result = %+v, want empty", res)
	}

	// Query longer than maxQueryRunes: rejected with empty result.
	longQ := strings.Repeat("神", maxQueryRunes+1)
	res = idx.Search(longQ, 3, 5)
	if res.Query != longQ || res.Total != 0 || res.Page != 1 || res.PerPage != 5 ||
		res.TotalPages != 0 || len(res.Books) != 0 || len(res.Verses) != 0 {
		t.Fatalf("overlong query result = %+v", res)
	}

	// Exactly maxQueryRunes is accepted (no match, but not rejected as overlong).
	edgeQ := strings.Repeat("神", maxQueryRunes)
	res = idx.Search(edgeQ, 2, 5)
	if res.Query != edgeQ || res.Total != 0 || res.Page != 1 || res.PerPage != 5 {
		t.Fatalf("edge-length query result = %+v", res)
	}
}

func TestConcurrentSearch(t *testing.T) {
	idx, _ := newFixtureIndex(t)
	queries := []struct {
		q     string
		total int
	}{
		{"神", 6},
		{"神 世人", 3},
		{"GOD LOVE", 2},
		{"光", 1},
		{"牧者", 1},
		{"zzz", 0},
		{"创世", 0},
	}

	const workers = 8
	const iterations = 25
	var wg sync.WaitGroup
	errCh := make(chan error, workers)

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < iterations; i++ {
				if idx.Len() != 9 || idx.VerseCount() != 9 {
					errCh <- fmt.Errorf("count changed during concurrent reads")
					return
				}
				for _, tc := range queries {
					res := idx.Search(tc.q, 1, 4)
					if res.Query != tc.q {
						errCh <- fmt.Errorf("query %q: got Query %q", tc.q, res.Query)
						return
					}
					if res.Total != tc.total {
						errCh <- fmt.Errorf("query %q: Total = %d, want %d", tc.q, res.Total, tc.total)
						return
					}
					if res.Page != 1 || res.PerPage != 4 {
						errCh <- fmt.Errorf("query %q: Page/PerPage = %d/%d, want 1/4", tc.q, res.Page, res.PerPage)
						return
					}
					if tc.total > 0 && len(res.Verses) == 0 {
						errCh <- fmt.Errorf("query %q: no verses returned", tc.q)
						return
					}
					for _, h := range res.Verses {
						if len(h.Parts) == 0 || joinParts(h.Parts) == "" {
							errCh <- fmt.Errorf("query %q: empty highlight parts", tc.q)
							return
						}
					}
				}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
}

func TestSearchFilteredByTestamentAndBook(t *testing.T) {
	idx, _ := newFixtureIndex(t)

	res := idx.SearchFiltered("神爱世人", 1, 50, Filter{Testament: "新约"})
	assertKeys(t, res.Verses, []string{"john 3:16"})
	if res.Total != 1 {
		t.Fatalf("NT filter total = %d, want 1", res.Total)
	}

	res = idx.SearchFiltered("神爱世人", 1, 50, Filter{BookSlug: "genesis"})
	assertKeys(t, res.Verses, []string{"genesis 1:4"})

	res = idx.SearchFiltered("牧者", 1, 50, Filter{Testament: "旧约", BookSlug: "psalms"})
	assertKeys(t, res.Verses, []string{"psalms 23:1"})

	res = idx.SearchFiltered("神爱世人", 1, 50, Filter{Testament: "旧约", BookSlug: "john"})
	if res.Total != 0 || len(res.Verses) != 0 {
		t.Fatalf("mismatched testament/book should be empty, got total=%d hits=%v", res.Total, hitKeys(res.Verses))
	}

	// Book-name search also respects the filters.
	res = idx.SearchFiltered("Gospel", 1, 50, Filter{Testament: "新约"})
	if len(res.Books) != 2 {
		t.Fatalf("book hits under NT filter = %+v, want 2", res.Books)
	}
	for _, b := range res.Books {
		if b.Testament != "新约" {
			t.Errorf("book hit testament = %q, want 新约", b.Testament)
		}
	}
}

func TestExactPhraseBoostAndLongSnippet(t *testing.T) {
	long := strings.Repeat("前文", 40) + "宽恕" + strings.Repeat("后文", 40)
	books := []model.Book{{ID: 1, Slug: "g", Name: "书", Testament: "新约", OrderIndex: 1}}
	vs := []model.SearchVerse{
		{ID: 1, BookID: 1, BookSlug: "g", BookName: "书", Testament: "新约", BookOrder: 1, Chapter: 1, VerseRef: "1", LineIndex: 1, Text: "宽……恕"},
		{ID: 2, BookID: 1, BookSlug: "g", BookName: "书", Testament: "新约", BookOrder: 1, Chapter: 1, VerseRef: "2", LineIndex: 2, Text: long},
	}
	idx := New(books, vs)
	res := idx.Search("宽 恕", 1, 10)
	if res.Total != 2 || res.Verses[0].VerseRef != "2" {
		t.Fatalf("exact phrase should rank first: %+v", hitKeys(res.Verses))
	}
	parts := res.Verses[0].Parts
	joined := joinParts(parts)
	if !strings.Contains(joined, "…") || len([]rune(joined)) > 100 {
		t.Errorf("long verse not snipped: len=%d %q", len([]rune(joined)), joined)
	}
	matched := false
	for _, p := range parts {
		if p.Match && p.Text == "宽恕" {
			matched = true
		}
	}
	if !matched {
		t.Errorf("snippet lost highlight: %+v", parts)
	}
}
