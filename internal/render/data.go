// Package render defines template data structures shared with the templates.
package render

import (
	"html/template"

	"github.com/7310C7310C/sigao-ai/internal/model"
)

// Site holds global site metadata and versioned asset URLs.
type Site struct {
	Title                string
	Description          string
	URL                  string
	AssetCSS             string
	AssetJS              string
	AssetAIJS            string
	AssetOfflineJS       string
	AssetOfflineSiteJS   string
	AssetOfflineSearchJS string
	AssetBootJS          string
	AdminCSS             string
	AdminJS              string
	AssetVersion         string
	InlineCSS            template.CSS
	BootInline           template.JS
	BootHash             string
	CSP                  string
}

// BookGroup is a category group inside a testament.
type BookGroup struct {
	Category string
	Books    []model.Book
}

// TestamentGroup is one testament section on the home page.
type TestamentGroup struct {
	Name   string
	Groups []BookGroup
}

// AIFunction is one AI action button.
type AIFunction struct {
	Key   string
	Name  string
	Order int
}

// HomePage is the data for templates/home.html.
type HomePage struct {
	Site       Site
	Title      string
	Canonical  string
	Testaments []TestamentGroup
	FirstBook  *model.Book
}

// ChapterLink is one chapter entry on a book page.
type ChapterLink struct {
	Number int
	URL    string
}

// BookPage is the data for templates/book.html.
type BookPage struct {
	Site           Site
	Title          string
	Canonical      string
	Book           *model.Book
	Intro          *BookIntro
	Chapters       []ChapterLink
	PrevBook       *model.Book
	NextBook       *model.Book
	OfflineVersion string
}

// ChapterPage is the data for templates/chapter.html.
type ChapterPage struct {
	Site        Site
	Title       string
	Canonical   string
	Book        *model.Book
	Chapter     int
	Verses      []model.Verse
	Prev        *model.NavTarget
	Next        *model.NavTarget
	AIFunctions []AIFunction
	PrevURL     string
	NextURL     string
	PrevLabel   string
	NextLabel   string
}

// RecentPage is the data for templates/recent.html.
type RecentPage struct {
	Site      Site
	Title     string
	Canonical string
}

// BookmarksPage is the data for templates/bookmarks.html.
type BookmarksPage struct {
	Site      Site
	Title     string
	Canonical string
}

// OfflinePage is the data for templates/offline.html.
type OfflinePage struct {
	Site        Site
	Title       string
	Canonical   string
	ManifestURL string
}

// OfflineSearchPage is the data for templates/offline_search.html.
type OfflineSearchPage struct {
	Site           Site
	Title          string
	Canonical      string
	SearchIndexURL string
}

// BookOption is a selectable book in search/admin filter controls.
type BookOption struct {
	Slug      string
	Name      string
	Testament string
}

// HighlightPart is a text fragment with an optional match flag for search highlighting.
type HighlightPart struct {
	Text  string
	Match bool
}

// SearchBookHit is a book matched by name.
type SearchBookHit struct {
	ID        int64
	Slug      string
	Name      string
	Category  string
	Testament string
}

// SearchVerseHit is one matched verse.
type SearchVerseHit struct {
	BookID    int64
	BookSlug  string
	BookName  string
	Chapter   int
	VerseRef  string
	LineIndex int
	Anchor    string
	Parts     []HighlightPart
}

// SearchPage is the data for templates/search.html.
type SearchPage struct {
	Site            Site
	Title           string
	Canonical       string
	Query           string
	Books           []SearchBookHit
	Verses          []SearchVerseHit
	BookOptions     []BookOption
	FilterTestament string
	FilterBook      string
	Filtered        bool
	Total           int
	Page            int
	PerPage         int
	TotalPages      int
	HasPrev         bool
	HasNext         bool
	PrevURL         string
	NextURL         string
	HasResults      bool
}

// NotFoundPage is the data for templates/notfound.html.
type NotFoundPage struct {
	Site      Site
	Title     string
	Canonical string
	Message   string
}

// ErrorPage is the data for templates/error.html (dynamic 500 pages).
type ErrorPage struct {
	Site      Site
	Title     string
	Canonical string
	Message   string
}

// --- Admin page data ---

// AdminBase is embedded in every admin page.
type AdminBase struct {
	Site      Site
	AdminUser string
	CSRF      string
	Flash     string
	FlashType string
	Active    string
	LoggedIn  bool
}

// AdminLoginPage is the data for templates/admin/login.html.
type AdminLoginPage struct {
	Site     Site
	Title    string
	Error    string
	Username string
	CSRF     string
}

// AdminDashboardPage is the data for templates/admin/dashboard.html.
type AdminDashboardPage struct {
	AdminBase
	Title       string
	Stats       model.AIStats
	Usage       model.UsageStats
	BookCount   int
	VerseCount  int
	PromptCount int
	CacheCount  int
	BuildLabel  string
}

// AdminImportPage is the data for templates/admin/import.html.
type AdminImportPage struct {
	AdminBase
	Title     string
	HasReport bool
	Success   bool
	Message   string
	Rows      int
	Books     int
	Chapters  int
	Verses    int
	Notes     int
	Errors    []string
	Warnings  []string
}

// AdminPromptGroup is one of the four AI functions and its prompt variants.
type AdminPromptGroup struct {
	Key        string
	Name       string
	ActiveName string
	Prompts    []model.Prompt
}

// AdminPromptsPage is the data for templates/admin/prompts.html.
type AdminPromptsPage struct {
	AdminBase
	Title           string
	SystemPrompts   []model.Prompt
	FunctionPrompts []model.Prompt
	FunctionGroups  []AdminPromptGroup
}

// AdminPromptEditPage is the data for templates/admin/prompt_edit.html.
type AdminPromptEditPage struct {
	AdminBase
	Title  string
	Prompt *model.Prompt
	Error  string
	IsNew  bool
}

// AdminResultsPage is the data for templates/admin/results.html.
type AdminResultsPage struct {
	AdminBase
	Title      string
	Results    []model.AIResponse
	Stats      model.AIStats
	Usage      model.UsageStats
	Books      []model.Book
	Total      int
	Page       int
	TotalPages int
	Filter     string
	BookFilter string
	HasPrev    bool
	HasNext    bool
	PrevURL    string
	NextURL    string
}

// AdminAuditPage is the data for templates/admin/audit.html.
type AdminAuditPage struct {
	AdminBase
	Title      string
	Entries    []model.AuditEntry
	Total      int
	Page       int
	TotalPages int
	HasPrev    bool
	HasNext    bool
	PrevURL    string
	NextURL    string
}

// AdminPromptPreviewPage is the data for templates/admin/prompt_preview.html.
type AdminPromptPreviewPage struct {
	AdminBase
	Title            string
	Prompt           *model.Prompt
	Books            []model.Book
	SelectedBook     *model.Book
	SelectedBookSlug string
	Chapter          int
	ChapterCount     int
	VersesText       string
	SystemText       string
	CombinedPrompt   string
	IsSystem         bool
	Error            string
}

// AdminResultPage is the data for templates/admin/result.html.
type AdminResultPage struct {
	AdminBase
	Title          string
	Result         *model.AIResponse
	ContentHTML    template.HTML
	Citations      []model.Citation
	RequestPretty  string
	ResponsePretty string
}
