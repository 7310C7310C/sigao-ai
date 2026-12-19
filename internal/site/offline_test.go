package site

import (
	"testing"

	"github.com/7310C7310C/sigao-ai/internal/model"
	"github.com/7310C7310C/sigao-ai/internal/render"
)

func TestBookContentHashTracksScriptureIntroAndNotes(t *testing.T) {
	bk := model.Book{ID: 1, Slug: "genesis", Name: "创世纪", Testament: "旧约", Category: "梅瑟五书", ChapterCount: 1}
	intro := &render.BookIntro{Background: "背景", Theme: "主题", Structure: "结构"}
	verses := []model.Verse{{LineIndex: 1, Type: "verse", VerseRef: "1", Text: "在起初天主创造了天地。"}}
	hash := func(b model.Book, in *render.BookIntro, vs []model.Verse) string {
		h := startBookContentHash(b, in)
		hashBookChapter(h, 1, vs)
		return bookContentHash(h)
	}
	base := hash(bk, intro, verses)
	if len(base) != 12 {
		t.Fatalf("hash length = %d, want 12", len(base))
	}
	if got := hash(bk, intro, verses); got != base {
		t.Errorf("identical content hash changed: %q vs %q", got, base)
	}
	changedVerse := append([]model.Verse(nil), verses...)
	changedVerse[0].Text = "在起初天主创造了天地。 "
	if got := hash(bk, intro, changedVerse); got == base {
		t.Error("verse text change did not change content hash")
	}
	changedNote := append([]model.Verse(nil), verses...)
	changedNote = append(changedNote, model.Verse{LineIndex: 2, Type: "note", Text: "注释"})
	if got := hash(bk, intro, changedNote); got == base {
		t.Error("added note did not change content hash")
	}
	changedIntro := *intro
	changedIntro.Theme = "新主题"
	if got := hash(bk, &changedIntro, verses); got == base {
		t.Error("intro change did not change content hash")
	}
	changedSource := *intro
	changedSource.Source = "来源：测试"
	if got := hash(bk, &changedSource, verses); got == base {
		t.Error("intro source change did not change content hash")
	}
	changedUpdated := *intro
	changedUpdated.Updated = "更新：2099-01-01"
	if got := hash(bk, &changedUpdated, verses); got == base {
		t.Error("intro updated change did not change content hash")
	}
}

func TestSiteContentVersion(t *testing.T) {
	baseBooks := map[string]string{"genesis": "aaaaaaaaaaaa", "matthew": "bbbbbbbbbbbb"}
	baseIndex := []byte(`{"v":1}`)
	v1 := siteContentVersion(baseBooks, baseIndex)
	if len(v1) != 12 {
		t.Fatalf("version length = %d, want 12", len(v1))
	}
	reordered := map[string]string{"matthew": "bbbbbbbbbbbb", "genesis": "aaaaaaaaaaaa"}
	if got := siteContentVersion(reordered, baseIndex); got != v1 {
		t.Errorf("version changed on map order only: %q != %q", got, v1)
	}
	changedBook := map[string]string{"genesis": "aaaaaaaaaaab", "matthew": "bbbbbbbbbbbb"}
	if got := siteContentVersion(changedBook, baseIndex); got == v1 {
		t.Error("version did not change when book content version changed")
	}
	if got := siteContentVersion(baseBooks, []byte(`{"v":2}`)); got == v1 {
		t.Error("version did not change when search index changed")
	}
}
