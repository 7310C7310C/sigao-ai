// Package search implements an in-memory full-text index over Bible verses.
//
// The index is built once by New and is immutable afterwards, so a single
// *Index can be shared by concurrent Search calls without locking.
package search

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/7310C7310C/sigao-ai/internal/model"
	"github.com/7310C7310C/sigao-ai/internal/t2s"
)

// Part is a fragment of the original verse text. Match reports whether the
// fragment is part of a highlighted query term. Parts never contain HTML.
type Part struct {
	Text  string
	Match bool
}

// BookHit is a book whose name matched the query.
type BookHit struct {
	ID        int64
	Slug      string
	Name      string
	Category  string
	Testament string
}

// VerseHit is one matching verse together with its highlighted text parts.
type VerseHit struct {
	BookID    int64
	BookSlug  string
	BookName  string
	Chapter   int
	VerseRef  string
	LineIndex int
	Parts     []Part
}

// Result is the outcome of one Search call.
type Result struct {
	Query      string
	Books      []BookHit
	Verses     []VerseHit
	Total      int
	Page       int
	PerPage    int
	TotalPages int
}

// Filter narrows search results by testament and/or book slug.
type Filter struct {
	Testament string
	BookSlug  string
}

const (
	defaultPerPage = 50
	maxPerPage     = 200
	maxQueryRunes  = 100
	maxTerms       = 10
)

type indexedVerse struct {
	verse model.SearchVerse
	lower string // strings.ToLower(verse.Text)
}

// Index is an immutable in-memory search index.
//
// Posting lists store int32 document indexes in ascending order and never
// contain the same document twice. Unigrams and bigrams are keyed by runes
// of the lowercased text; whitespace is skipped because query terms are split
// on whitespace and therefore never contain it.
type Index struct {
	books     []model.Book
	bookLower []string // lowercased book names, parallel to books
	docs      []indexedVerse
	unigrams  map[rune][]int32
	bigrams   map[[2]rune][]int32
}

// New builds an index from books and search verses. Verses without text are
// ignored. The inputs are copied, so callers may reuse their slices.
func New(books []model.Book, verses []model.SearchVerse) *Index {
	idx := &Index{
		books:     append([]model.Book(nil), books...),
		bookLower: make([]string, len(books)),
		unigrams:  make(map[rune][]int32),
		bigrams:   make(map[[2]rune][]int32),
		docs:      make([]indexedVerse, 0, len(verses)),
	}
	for i, b := range idx.books {
		idx.bookLower[i] = strings.ToLower(b.Name)
	}
	for _, v := range verses {
		if strings.TrimSpace(v.Text) == "" {
			continue
		}
		lower := strings.ToLower(v.Text)
		docIdx := int32(len(idx.docs))
		idx.docs = append(idx.docs, indexedVerse{verse: v, lower: lower})

		var prev rune
		hasPrev := false
		for _, r := range lower {
			if unicode.IsSpace(r) {
				hasPrev = false
				continue
			}
			idx.addUnigram(r, docIdx)
			if hasPrev {
				idx.addBigram([2]rune{prev, r}, docIdx)
			}
			prev = r
			hasPrev = true
		}
	}
	return idx
}

// addUnigram appends doc to the posting list for r unless it is already the
// last entry. Documents are indexed in ascending order, so duplicates for the
// same document are always adjacent at the end of the slice.
func (idx *Index) addUnigram(r rune, doc int32) {
	l := idx.unigrams[r]
	if n := len(l); n == 0 || l[n-1] != doc {
		idx.unigrams[r] = append(l, doc)
	}
}

func (idx *Index) addBigram(bg [2]rune, doc int32) {
	l := idx.bigrams[bg]
	if n := len(l); n == 0 || l[n-1] != doc {
		idx.bigrams[bg] = append(l, doc)
	}
}

// Len returns the number of indexed verses.
func (idx *Index) Len() int {
	if idx == nil {
		return 0
	}
	return len(idx.docs)
}

// VerseCount returns the number of indexed verses. It is an alias for Len.
func (idx *Index) VerseCount() int {
	return idx.Len()
}

// Search runs an AND query over whitespace-separated terms, highlights every
// occurrence of every term, and returns one page of results.
//
// An empty query (or one exceeding maxQueryRunes runes / maxTerms terms)
// yields an empty result with Page 1 and a normalized PerPage.
func (idx *Index) Search(q string, page, perPage int) Result {
	return idx.SearchFiltered(q, page, perPage, Filter{})
}

// SearchFiltered runs Search with an optional testament/book filter.
func (idx *Index) SearchFiltered(q string, page, perPage int, filter Filter) Result {
	perPage = normalizePerPage(perPage)
	rawQuery := strings.TrimSpace(q)
	// Queries may be typed in Traditional Chinese (or mixed scripts); the
	// Scripture corpus is Simplified, so normalize the query to Simplified for
	// matching and highlighting while echoing the original query to the UI.
	query := strings.TrimSpace(t2s.Convert(rawQuery))
	if idx == nil || query == "" || utf8.RuneCountInString(query) > maxQueryRunes {
		return Result{Query: rawQuery, Page: 1, PerPage: perPage}
	}

	fields := strings.Fields(query)
	if len(fields) == 0 || len(fields) > maxTerms {
		return Result{Query: rawQuery, Page: 1, PerPage: perPage}
	}

	terms := make([]string, 0, len(fields))
	seen := make(map[string]struct{}, len(fields))
	for _, f := range fields {
		t := strings.ToLower(f)
		if t == "" {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		terms = append(terms, t)
	}
	if len(terms) == 0 {
		return Result{Query: rawQuery, Page: 1, PerPage: perPage}
	}
	if page < 1 {
		page = 1
	}

	res := Result{
		Query:   rawQuery,
		Books:   idx.searchBooks(strings.ToLower(query), filter),
		Page:    page,
		PerPage: perPage,
	}

	matched := idx.findVerses(terms, query, filter)
	if len(matched) == 0 {
		res.Page = 1
		return res
	}

	res.Total = len(matched)
	res.TotalPages = (res.Total + perPage - 1) / perPage
	if page > res.TotalPages {
		page = res.TotalPages
	}
	if page < 1 {
		page = 1
	}
	res.Page = page

	start := (page - 1) * perPage
	end := start + perPage
	if end > len(matched) {
		end = len(matched)
	}
	res.Verses = make([]VerseHit, 0, end-start)
	for _, di := range matched[start:end] {
		v := &idx.docs[int(di)].verse
		res.Verses = append(res.Verses, VerseHit{
			BookID:    v.BookID,
			BookSlug:  v.BookSlug,
			BookName:  v.BookName,
			Chapter:   v.Chapter,
			VerseRef:  v.VerseRef,
			LineIndex: v.LineIndex,
			Parts:     snippetParts(highlightParts(v.Text, terms), 96),
		})
	}
	return res
}

func normalizePerPage(perPage int) int {
	if perPage <= 0 {
		return defaultPerPage
	}
	if perPage > maxPerPage {
		return maxPerPage
	}
	return perPage
}

// searchBooks returns books whose lowercased name contains qLower, preserving
// input order and removing duplicate book entries.
func (idx *Index) searchBooks(qLower string, filter Filter) []BookHit {
	if qLower == "" || idx == nil {
		return nil
	}
	type bookKey struct {
		id   int64
		slug string
		name string
	}
	seen := make(map[bookKey]struct{})
	var hits []BookHit
	for i, b := range idx.books {
		if filter.BookSlug != "" && b.Slug != filter.BookSlug {
			continue
		}
		if filter.Testament != "" && b.Testament != filter.Testament {
			continue
		}
		if !strings.Contains(idx.bookLower[i], qLower) {
			continue
		}
		k := bookKey{id: b.ID, slug: b.Slug, name: b.Name}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		hits = append(hits, BookHit{
			ID:        b.ID,
			Slug:      b.Slug,
			Name:      b.Name,
			Category:  b.Category,
			Testament: b.Testament,
		})
	}
	return hits
}

// findVerses returns matching document indexes in canonical Bible order.
func (idx *Index) findVerses(terms []string, queryLower string, filter Filter) []int32 {
	anchors := make([][]int32, 0, len(terms))
	for _, term := range terms {
		p, ok := idx.anchorPostings(term)
		if !ok {
			return nil
		}
		anchors = append(anchors, p)
	}
	// Intersect the rarest posting lists first to keep candidate sets small.
	sort.Slice(anchors, func(i, j int) bool {
		return len(anchors[i]) < len(anchors[j])
	})
	cand := anchors[0]
	for _, a := range anchors[1:] {
		cand = intersectPostings(cand, a)
		if len(cand) == 0 {
			return nil
		}
	}

	matched := make([]int32, 0, len(cand))
	for _, di := range cand {
		v := &idx.docs[int(di)].verse
		if filter.BookSlug != "" && v.BookSlug != filter.BookSlug {
			continue
		}
		if filter.Testament != "" && v.Testament != filter.Testament {
			continue
		}
		lower := idx.docs[int(di)].lower
		all := true
		for _, term := range terms {
			if !strings.Contains(lower, term) {
				all = false
				break
			}
		}
		if all {
			matched = append(matched, di)
		}
	}

	sort.SliceStable(matched, func(i, j int) bool {
		aDoc := &idx.docs[int(matched[i])]
		bDoc := &idx.docs[int(matched[j])]
		joinedTerms := strings.Join(terms, "")
		aExact := (queryLower != "" && strings.Contains(aDoc.lower, queryLower)) || (joinedTerms != "" && strings.Contains(aDoc.lower, joinedTerms))
		bExact := (queryLower != "" && strings.Contains(bDoc.lower, queryLower)) || (joinedTerms != "" && strings.Contains(bDoc.lower, joinedTerms))
		if aExact != bExact {
			return aExact
		}
		a := &aDoc.verse
		b := &bDoc.verse
		if a.BookOrder != b.BookOrder {
			return a.BookOrder < b.BookOrder
		}
		if a.Chapter != b.Chapter {
			return a.Chapter < b.Chapter
		}
		if a.LineIndex != b.LineIndex {
			return a.LineIndex < b.LineIndex
		}
		return false
	})
	return matched
}

// anchorPostings returns the shortest posting list that every document
// matching term must appear in. For a one-rune term this is its unigram
// posting list; for longer terms it is the rarest required bigram posting
// list. It reports false when some required key is absent (so no document can
// match the term).
func (idx *Index) anchorPostings(term string) ([]int32, bool) {
	rs := []rune(term)
	if len(rs) == 0 {
		return nil, false
	}
	if len(rs) == 1 {
		p, ok := idx.unigrams[rs[0]]
		if !ok || len(p) == 0 {
			return nil, false
		}
		return p, true
	}
	var best []int32
	haveBest := false
	for i := 0; i+1 < len(rs); i++ {
		p, ok := idx.bigrams[[2]rune{rs[i], rs[i+1]}]
		if !ok || len(p) == 0 {
			return nil, false
		}
		if !haveBest || len(p) < len(best) {
			best = p
			haveBest = true
		}
	}
	if !haveBest {
		return nil, false
	}
	return best, true
}

// intersectPostings intersects two ascending, duplicate-free posting lists.
func intersectPostings(a, b []int32) []int32 {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	capacity := len(a)
	if len(b) < capacity {
		capacity = len(b)
	}
	out := make([]int32, 0, capacity)
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			out = append(out, a[i])
			i++
			j++
		case a[i] < b[j]:
			i++
		default:
			j++
		}
	}
	return out
}

type snippetRune struct {
	r rune
	m bool
}

// snippetParts keeps only a context window around the first match for very
// long verses (ellipsis included), so search result previews stay compact.
// Short verses are returned unchanged.
func snippetParts(parts []Part, maxRunes int) []Part {
	if maxRunes <= 0 {
		return parts
	}
	total := 0
	for _, p := range parts {
		total += utf8.RuneCountInString(p.Text)
	}
	if total <= maxRunes {
		return parts
	}
	rs := make([]snippetRune, 0, total)
	for _, p := range parts {
		for _, r := range p.Text {
			rs = append(rs, snippetRune{r: r, m: p.Match})
		}
	}
	first := 0
	for i, x := range rs {
		if x.m {
			first = i
			break
		}
	}
	start := first - 30
	if start < 0 {
		start = 0
	}
	end := start + maxRunes
	if end > len(rs) {
		end = len(rs)
		start = end - maxRunes
		if start < 0 {
			start = 0
		}
	}
	out := make([]Part, 0, 8)
	if start > 0 {
		out = append(out, Part{Text: "…"})
	}
	for i := start; i < end; {
		j := i + 1
		for j < end && rs[j].m == rs[i].m {
			j++
		}
		var b strings.Builder
		for _, x := range rs[i:j] {
			b.WriteRune(x.r)
		}
		out = append(out, Part{Text: b.String(), Match: rs[i].m})
		i = j
	}
	if end < len(rs) {
		out = append(out, Part{Text: "…"})
	}
	return out
}

type textInterval struct {
	start int // byte offset in original text
	end   int
}

// highlightParts splits text into fragments, marking every case-insensitive
// occurrence of every term. Overlapping or adjacent matches are merged. The
// concatenation of all Part.Text values always equals text exactly.
func highlightParts(text string, terms []string) []Part {
	if text == "" {
		return nil
	}

	seen := make(map[string]struct{}, len(terms))
	termRunes := make([][]rune, 0, len(terms))
	for _, t := range terms {
		t = strings.ToLower(t)
		if t == "" {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		termRunes = append(termRunes, []rune(t))
	}
	if len(termRunes) == 0 {
		return []Part{{Text: text, Match: false}}
	}

	// Lowercase rune-by-rune with matching byte offsets into the original
	// text. strings.ToLower maps each rune via unicode.ToLower, so this keeps
	// rune alignment even when case mapping changes UTF-8 byte length (for
	// example U+212A KELVIN SIGN -> 'k').
	var lower []rune
	offsets := make([]int, 0, utf8.RuneCountInString(text)+1)
	for i, r := range text {
		offsets = append(offsets, i)
		lower = append(lower, unicode.ToLower(r))
	}
	offsets = append(offsets, len(text))

	var matches []textInterval
	for _, tr := range termRunes {
		n := len(tr)
		if n == 0 || n > len(lower) {
			continue
		}
		for i := 0; i+n <= len(lower); i++ {
			if lower[i] != tr[0] {
				continue
			}
			ok := true
			for j := 1; j < n; j++ {
				if lower[i+j] != tr[j] {
					ok = false
					break
				}
			}
			if ok {
				matches = append(matches, textInterval{
					start: offsets[i],
					end:   offsets[i+n],
				})
			}
		}
	}
	if len(matches) == 0 {
		return []Part{{Text: text, Match: false}}
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].start != matches[j].start {
			return matches[i].start < matches[j].start
		}
		return matches[i].end < matches[j].end
	})
	merged := matches[:0]
	for _, m := range matches {
		if len(merged) == 0 || m.start > merged[len(merged)-1].end {
			merged = append(merged, m)
			continue
		}
		if m.end > merged[len(merged)-1].end {
			merged[len(merged)-1].end = m.end
		}
	}

	parts := make([]Part, 0, len(merged)*2+1)
	pos := 0
	for _, m := range merged {
		if m.start > pos {
			parts = append(parts, Part{Text: text[pos:m.start], Match: false})
		}
		if m.end > m.start {
			parts = append(parts, Part{Text: text[m.start:m.end], Match: true})
		}
		pos = m.end
	}
	if pos < len(text) {
		parts = append(parts, Part{Text: text[pos:], Match: false})
	}
	return parts
}
