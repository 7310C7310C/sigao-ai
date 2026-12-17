package site

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"hash"
	"io"
	"strconv"

	"github.com/7310C7310C/sigao-ai/internal/model"
	"github.com/7310C7310C/sigao-ai/internal/render"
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

func hashBookField(h hash.Hash, s string) {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(len(s)))
	h.Write(buf[:])
	_, _ = io.WriteString(h, s)
}

// startBookContentHash fingerprints the offline-relevant content of one book:
// book metadata, curated intro and every verse/note. Shared UI asset versions
// are intentionally excluded so look-and-feel releases do not mark downloaded
// books as having a new content version.
func startBookContentHash(bk model.Book, intro *render.BookIntro) hash.Hash {
	h := sha256.New()
	hashBookField(h, "sigao-book-content-v1")
	hashBookField(h, bk.Slug)
	hashBookField(h, bk.Name)
	hashBookField(h, bk.Testament)
	hashBookField(h, bk.Category)
	hashBookField(h, strconv.Itoa(bk.ChapterCount))
	if intro != nil {
		hashBookField(h, intro.Background)
		hashBookField(h, intro.Theme)
		hashBookField(h, intro.Structure)
	} else {
		hashBookField(h, "")
		hashBookField(h, "")
		hashBookField(h, "")
	}
	return h
}

func hashBookChapter(h hash.Hash, chapter int, verses []model.Verse) {
	hashBookField(h, strconv.Itoa(chapter))
	for _, v := range verses {
		hashBookField(h, strconv.Itoa(v.LineIndex))
		hashBookField(h, v.Type)
		hashBookField(h, v.VerseRef)
		hashBookField(h, v.Text)
	}
}

func bookContentHash(h hash.Hash) string {
	return hex.EncodeToString(h.Sum(nil))[:12]
}
