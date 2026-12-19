package site

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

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

type offlineBookBundle struct {
	URL  string `json:"url"`
	Size int64  `json:"size"`
}

type offlineManifest struct {
	Release       string                       `json:"release"`
	Version       string                       `json:"version"`
	VersionScheme string                       `json:"versionScheme"`
	SearchIndex   string                       `json:"searchIndex"`
	Bundle        string                       `json:"bundle"`
	BundleSize    int64                        `json:"bundleSize"`
	CSP           string                       `json:"csp"`
	Assets        []string                     `json:"assets"`
	Pages         []string                     `json:"pages"`
	BookVersions  map[string]string            `json:"bookVersions"`
	BookNames     map[string]string            `json:"bookNames,omitempty"`
	BookBundles   map[string]offlineBookBundle `json:"bookBundles"`
}

type offlineBundleEntry struct {
	Path   string `json:"p"`
	Offset int64  `json:"o"`
	Length int    `json:"l"`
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

func buildOfflineManifest(release, version, versionScheme, searchIndexURL, bundleURL string, bundleSize int64, csp string, assets, pages []string, bookVersions map[string]string, bookNames map[string]string, bookBundles map[string]offlineBookBundle) ([]byte, error) {
	return json.Marshal(offlineManifest{
		Release:       release,
		Version:       version,
		VersionScheme: versionScheme,
		SearchIndex:   searchIndexURL,
		Bundle:        bundleURL,
		BundleSize:    bundleSize,
		CSP:           csp,
		Assets:        assets,
		Pages:         pages,
		BookVersions:  bookVersions,
		BookNames:     bookNames,
		BookBundles:   bookBundles,
	})
}

// buildOfflineBundle packs all public static HTML pages into one binary bundle
// (4-byte big-endian JSON header length + JSON entries + concatenated page
// bytes). One compressed request replaces 1,400+ page requests; gzip across
// all pages also exploits shared template markup for much better compression.
func buildOfflineBundle(root string, pagePaths []string) ([]byte, error) {
	if len(pagePaths) == 0 {
		return nil, fmt.Errorf("no pages for offline bundle")
	}
	entries := make([]offlineBundleEntry, 0, len(pagePaths))
	relPaths := make([]string, 0, len(pagePaths))
	var total int64
	for _, page := range pagePaths {
		rel := strings.TrimPrefix(page, "/")
		if rel == "" {
			rel = "index.html"
		} else if strings.HasSuffix(rel, "/") {
			rel += "index.html"
		}
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, fmt.Errorf("stat bundle page %s: %w", page, err)
		}
		entries = append(entries, offlineBundleEntry{Path: page, Offset: total, Length: int(info.Size())})
		relPaths = append(relPaths, rel)
		total += info.Size()
	}
	header, err := json.Marshal(entries)
	if err != nil {
		return nil, fmt.Errorf("marshal bundle header: %w", err)
	}
	if uint64(len(header)) > uint64(^uint32(0)) {
		return nil, fmt.Errorf("bundle header too large")
	}
	var out bytes.Buffer
	out.Grow(4 + len(header) + int(total))
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(header)))
	out.Write(lenBuf[:])
	out.Write(header)
	for _, rel := range relPaths {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, fmt.Errorf("read bundle page %s: %w", rel, err)
		}
		out.Write(data)
	}
	if int64(out.Len()) != int64(4+len(header))+total {
		return nil, fmt.Errorf("bundle size mismatch")
	}
	return out.Bytes(), nil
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
		hashBookField(h, intro.Source)
		hashBookField(h, intro.Updated)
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

// siteContentVersion fingerprints the Bible content carried by the full-site
// offline package: every book's content hash plus the offline search index
// bytes. Build/UI-only changes (release name, asset versions, inline CSS,
// layout) are intentionally excluded so they do not trigger a false "new
// version" notice for an already downloaded full-site package.
func siteContentVersion(bookVersions map[string]string, searchIndex []byte) string {
	slugs := make([]string, 0, len(bookVersions))
	for slug := range bookVersions {
		slugs = append(slugs, slug)
	}
	sort.Strings(slugs)
	h := sha256.New()
	hashBookField(h, "sigao-site-content-v1")
	for _, slug := range slugs {
		hashBookField(h, slug)
		hashBookField(h, bookVersions[slug])
	}
	hashBookField(h, shortContentHash(searchIndex))
	return bookContentHash(h)
}
