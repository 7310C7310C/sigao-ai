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
}
