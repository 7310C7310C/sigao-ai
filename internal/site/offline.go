package site

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/7310C7310C/sigao-ai/internal/model"
	"github.com/7310C7310C/sigao-ai/internal/t2s"
)

type offlineSearchIndex struct {
	Version    int               `json:"v"`
	Books      [][4]string       `json:"books"`
	Verses     [][5]any          `json:"verses"`
	T2SChars   map[string]string `json:"t2sC"`
	T2SPhrases map[string]string `json:"t2sP"`
}

type offlineManifest struct {
	Release     string   `json:"release"`
	SearchIndex string   `json:"searchIndex"`
	Assets      []string `json:"assets"`
	Pages       []string `json:"pages"`
}

func shortContentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:6])
}

// buildOfflineSearchIndex serializes the complete Simplified Chinese 思高
// verse corpus plus the OpenCC Traditional→Simplified dictionaries for local
// offline search. Books must be in display order; verses are ordered by the
// caller (SearchData returns canonical Bible order).
func buildOfflineSearchIndex(books []model.Book, verses []model.SearchVerse) ([]byte, error) {
	bookIdx := make(map[int64]int, len(books))
	bookRows := make([][4]string, 0, len(books))
	for _, bk := range books {
		if bk.ChapterCount <= 0 {
			continue
		}
		bookIdx[bk.ID] = len(bookRows)
		bookRows = append(bookRows, [4]string{bk.Slug, bk.Name, bk.Testament, bk.Category})
	}
	verseRows := make([][5]any, 0, len(verses))
	for _, v := range verses {
		bi, ok := bookIdx[v.BookID]
		if !ok {
			continue
		}
		verseRows = append(verseRows, [5]any{bi, v.Chapter, v.VerseRef, v.LineIndex, v.Text})
	}
	chars, phrases := t2s.Dictionaries()
	payload := offlineSearchIndex{
		Version:    1,
		Books:      bookRows,
		Verses:     verseRows,
		T2SChars:   chars,
		T2SPhrases: phrases,
	}
	return json.Marshal(payload)
}

func buildOfflineManifest(release, searchIndexURL string, assets, pages []string) ([]byte, error) {
	return json.Marshal(offlineManifest{
		Release:     release,
		SearchIndex: searchIndexURL,
		Assets:      assets,
		Pages:       pages,
	})
}
