package search

import (
	"testing"

	"github.com/7310C7310C/sigao-ai/internal/model"
)

func TestSearchTraditionalSimplifiedCrossScript(t *testing.T) {
	books := []model.Book{
		{ID: 1, Slug: "genesis", Name: "创世纪", Testament: "旧约", Category: "梅瑟五书", OrderIndex: 1},
		{ID: 2, Slug: "matthew", Name: "玛窦福音", Testament: "新约", Category: "福音", OrderIndex: 2},
	}
	verses := []model.SearchVerse{
		{ID: 1, BookID: 1, BookSlug: "genesis", BookName: "创世纪", Chapter: 1, VerseRef: "1", LineIndex: 1, Text: "在起初天主创造了天地。"},
		{ID: 2, BookID: 2, BookSlug: "matthew", BookName: "玛窦福音", Chapter: 1, VerseRef: "1", LineIndex: 1, Text: "亚巴郎之子，达味之子耶稣基督的族谱。"},
	}
	idx := New(books, verses)

	for _, q := range []string{"创世纪", "創世紀", "创世紀", "創世纪"} {
		res := idx.Search(q, 1, 50)
		if len(res.Books) == 0 {
			t.Fatalf("query %q did not match book name; result=%+v", q, res)
		}
		if res.Books[0].Name != "创世纪" {
			t.Fatalf("query %q book hit=%+v", q, res.Books[0])
		}
		if res.Query != q {
			t.Errorf("query %q echoed as %q", q, res.Query)
		}
	}
	// Traditional book name query.
	res := idx.Search("瑪竇福音", 1, 50)
	if len(res.Books) == 0 || res.Books[0].Name != "玛窦福音" {
		t.Fatalf("traditional book name not matched: %+v", res)
	}
	// Traditional verse-text query.
	res = idx.Search("創造", 1, 50)
	if res.Total != 1 || res.Verses[0].BookName != "创世纪" {
		t.Fatalf("traditional verse query result=%+v", res)
	}
	// Highlight parts still reconstruct original simplified text.
	var text string
	for _, p := range res.Verses[0].Parts {
		text += p.Text
	}
	if text != "在起初天主创造了天地。" {
		t.Fatalf("highlight text = %q", text)
	}
}
