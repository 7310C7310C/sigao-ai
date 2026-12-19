package render_test

import (
	"html/template"
	"strings"
	"testing"
	"time"

	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/internal/model"
	"github.com/7310C7310C/sigao-ai/internal/render"
	"github.com/7310C7310C/sigao-ai/web"
)

func TestRenderAllTemplates(t *testing.T) {
	r, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	site := render.Site{
		Title: "思高小助手", Description: "desc", URL: "https://sigao.app",
		AssetCSS: "/assets/app.css?v=1", AssetJS: "/assets/app.js?v=1", AssetBootJS: "/assets/boot.js?v=1",
		AssetOfflineJS:       "/assets/offline.js?v=1",
		AssetOfflineSiteJS:   "/assets/offline-site.js?v=1",
		AssetOfflineSearchJS: "/assets/offline-search.js?v=1",
		AdminCSS:             "/assets/admin.css?v=1", AdminJS: "/assets/admin.js?v=1", AssetVersion: "1",
	}
	book := &model.Book{ID: 1, Slug: "matthew", Name: "玛窦福音", Testament: "新约", Category: "福音", OrderIndex: 47, ChapterCount: 28}
	prev := &model.NavTarget{BookID: 1, BookSlug: "matthew", BookName: "玛窦福音", Chapter: 1}
	prompt := model.Prompt{ID: 2, Key: "summary_zh", Name: "经文总结", Type: "function", Template: "tpl", FunctionType: "summary", Lang: "zh", IsActive: true}
	resp := &model.AIResponse{ID: 1, BookID: 1, BookName: "玛窦福音", Chapter: 1, FunctionType: "summary", Model: "magisterium-1", ContentMD: "内容", ContentHTML: "<p>内容</p>", CitationsJSON: "[]", CreatedAt: time.Now()}
	base := render.AdminBase{Site: site, AdminUser: "admin", CSRF: "tok", Active: "prompts", LoggedIn: true}
	cases := map[string]any{
		"home.html": render.HomePage{Site: site, Title: "首页", Canonical: site.URL + "/", Testaments: []render.TestamentGroup{{Name: "旧约", Groups: []render.BookGroup{{Category: "福音", Books: []model.Book{*book}}}}}, FirstBook: book},
		"book.html": render.BookPage{Site: site, Title: "书", Canonical: site.URL + "/book/matthew/", Book: book, Chapters: []render.ChapterLink{{Number: 1, URL: "/book/matthew/1/"}}},
		"chapter.html": render.ChapterPage{Site: site, Title: "章", Canonical: site.URL + "/book/matthew/1/", Book: book, Chapter: 1,
			Verses: []model.Verse{{ID: 1, LineIndex: 1, VerseRef: "1", Type: "verse", Text: "亚巴郎之子"}, {ID: 2, LineIndex: 2, Type: "note", Text: "注释"}},
			Prev:   prev, PrevURL: "/book/matthew/1/", PrevLabel: "上一章", AIFunctions: []render.AIFunction{{Key: "summary", Name: "经文总结"}}},
		"search.html": render.SearchPage{Site: site, Title: "搜索", Canonical: site.URL + "/search", Query: "玛窦", Books: []render.SearchBookHit{{ID: 1, Slug: "matthew", Name: "玛窦福音"}},
			Verses: []render.SearchVerseHit{{BookID: 1, BookSlug: "matthew", BookName: "玛窦福音", Chapter: 1, VerseRef: "1", LineIndex: 1, Parts: []render.HighlightPart{{Text: "玛窦", Match: true}, {Text: "福音"}}}},
			Total:  1, Page: 1, PerPage: 50, TotalPages: 1, HasResults: true},
		"recent.html":               render.RecentPage{Site: site, Title: "最近阅读"},
		"bookmarks.html":            render.BookmarksPage{Site: site, Title: "我的收藏"},
		"notfound.html":             render.NotFoundPage{Site: site, Title: "404", Message: "不存在"},
		"error.html":                render.ErrorPage{Site: site, Title: "500", Message: "错误"},
		"admin_login.html":          render.AdminLoginPage{Site: site, Title: "登录", CSRF: "tok", Error: "err", Username: "admin"},
		"admin_dashboard.html":      render.AdminDashboardPage{AdminBase: base, Title: "后台", Stats: model.AIStats{Total: 1}, Usage: model.UsageStats{Day: "2026-12-15", Calls: 1}, BookCount: 73, VerseCount: 35761, PromptCount: 5, CacheCount: 1, BuildLabel: "2026-12-15"},
		"admin_import.html":         render.AdminImportPage{AdminBase: base, Title: "导入", HasReport: true, Success: true, Message: "ok", Rows: 1, Books: 1, Chapters: 1, Verses: 1, Errors: []string{"e"}, Warnings: []string{"w"}},
		"admin_prompts.html":        render.AdminPromptsPage{AdminBase: base, Title: "提示词", SystemPrompts: []model.Prompt{prompt}, FunctionPrompts: []model.Prompt{prompt}, FunctionGroups: []render.AdminPromptGroup{{Key: "summary", Name: "经文总结", ActiveName: "经文总结", Prompts: []model.Prompt{prompt}}}},
		"admin_prompt_edit.html":    render.AdminPromptEditPage{AdminBase: base, Title: "编辑", Prompt: &prompt},
		"admin_results.html":        render.AdminResultsPage{AdminBase: base, Title: "结果", Results: []model.AIResponse{*resp}, Stats: model.AIStats{Total: 1}, Usage: model.UsageStats{}, Total: 1, Page: 1, TotalPages: 1},
		"admin_result.html":         render.AdminResultPage{AdminBase: base, Title: "详情", Result: resp, ContentHTML: template.HTML("<p>内容</p>"), Citations: []model.Citation{{DocumentTitle: "标题", SourceURL: "https://example.com"}}, RequestPretty: "{}", ResponsePretty: "{}"},
		"admin_audit.html":          render.AdminAuditPage{AdminBase: base, Title: "审计日志", Entries: []model.AuditEntry{{ID: 1, Action: "login", Detail: "", IP: "127.0.0.1", At: time.Now()}}, Total: 1, Page: 1, TotalPages: 1},
		"admin_prompt_preview.html": render.AdminPromptPreviewPage{AdminBase: base, Title: "提示词测试预览", Prompt: &prompt, Books: []model.Book{*book}, SelectedBook: book, SelectedBookSlug: book.Slug, Chapter: 1, ChapterCount: 28, VersesText: "1 亚巴郎之子", SystemText: "系统", CombinedPrompt: "系统\n\n模板", IsSystem: false},
	}
	for name, data := range cases {
		b, err := r.RenderBytes(name, data)
		if err != nil {
			t.Errorf("render %s: %v", name, err)
			continue
		}
		if len(b) == 0 || !strings.Contains(strings.ToLower(string(b)), "<html") {
			t.Errorf("render %s: suspicious output (%d bytes)", name, len(b))
		}
	}
}

func TestSiteInlineCriticalAssets(t *testing.T) {
	r, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	site := r.Site(&config.Config{SiteURL: "https://sigao.app"})
	if site.BootHash == "" || !strings.Contains(site.CSP, "sha256-"+site.BootHash) {
		t.Fatalf("CSP missing boot hash: hash=%q csp=%q", site.BootHash, site.CSP)
	}
	if !strings.Contains(string(site.InlineCSS), "--accent:#7c1f2d") {
		t.Error("InlineCSS does not include palette")
	}
	if !strings.Contains(string(site.BootInline), "sigao.theme") {
		t.Error("BootInline does not include theme bootstrap")
	}
	if !strings.Contains(string(site.BootInline), "sigao.script") || !strings.Contains(string(site.BootInline), "sigao.lineHeight") {
		t.Error("BootInline does not include reader/script boot preferences")
	}
	for _, want := range []string{`meta[name="theme-color"][data-sigao-theme]`, `meta[name="color-scheme"][data-sigao-theme]`, "#121212"} {
		if !strings.Contains(string(site.BootInline), want) {
			t.Errorf("BootInline missing %q", want)
		}
	}
	if site.AssetAIJS == "" {
		t.Error("AssetAIJS empty")
	}
	if site.AssetOfflineJS == "" {
		t.Error("AssetOfflineJS empty")
	}
	if site.AssetOfflineSiteJS == "" || site.AssetOfflineSearchJS == "" {
		t.Error("offline-site.js or offline-search.js asset URL empty")
	}
	if len(site.AssetVersion) != 16 {
		t.Errorf("AssetVersion length = %d, want 16", len(site.AssetVersion))
	}
}

func TestCSSSubsetPerTemplate(t *testing.T) {
	r, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	site := r.Site(&config.Config{SiteURL: "https://sigao.app"})
	fullCSS := string(site.InlineCSS)
	book := &model.Book{ID: 1, Slug: "matthew", Name: "玛窦福音", Testament: "新约", Category: "福音", OrderIndex: 47, ChapterCount: 28}
	pages := map[string]struct {
		data    any
		want    []string
		notWant []string
	}{
		"home.html": {
			data:    render.HomePage{Site: site, Title: "首页", Canonical: site.URL + "/", Testaments: []render.TestamentGroup{{Name: "旧约", Groups: []render.BookGroup{{Category: "福音", Books: []model.Book{*book}}}}}},
			want:    []string{".testament-title", ".book-card", ".hero h1", "@media (hover:hover) and (pointer:fine){.book-card:hover{border-color:var(--muted);color:var(--ink);background:var(--paper-soft)"},
			notWant: []string{".chapter-page", ".ai-panel{", ".search-form", ".book-card:hover{border-color:var(--accent-text)"},
		},
		"book.html": {
			data:    render.BookPage{Site: site, Title: "书", Canonical: site.URL + "/book/matthew/", Book: book, Chapters: []render.ChapterLink{{Number: 1, URL: "/book/matthew/1/"}}},
			want:    []string{".chapter-grid", ".meta-row", ".chip-neutral", ".offline-book", ".book-page>.offline-book{margin-top:1.8rem;}", ".download-progress", ".download-progress-bar"},
			notWant: []string{".verse .vt", ".testament-title", ".search-form"},
		},
		"chapter.html": {
			data: render.ChapterPage{Site: site, Title: "章", Canonical: site.URL + "/book/matthew/1/", Book: book, Chapter: 1,
				Verses:      []model.Verse{{ID: 1, LineIndex: 1, VerseRef: "1", Type: "verse", Text: "亚巴郎之子"}, {ID: 2, LineIndex: 2, Type: "note", Text: "注释"}},
				AIFunctions: []render.AIFunction{{Key: "summary", Name: "经文总结"}}},
			want:    []string{".verse .vt", ".verse:not(.note) .vtx", ".verse:not(.note).is-pressing .vtx", ".verse:not(.note).is-mark-active .vtx", ".verse.is-bookmarked .vt", ".verse-mark-popover", ".verse-mark-popover::after", "var(--arrow-x,50%)", ".verse-mark-popover.is-below", ".verse-mark-action", ".chapter-nav-bottom", ".ai-actions", ".ai-btn", ".back-to-top", ".chapter-jump select{min-width:0;max-width:9em"},
			notWant: []string{".testament-title", ".search-form", ".recent-page", ".ai-panel{", ".ai-content .ai-refs", "@keyframes dotpulse", ".is-target", ".verse:target", ".verse-bookmark", ".verse-mark-toggle", ".verse-mark-toast"},
		},
		"search.html": {
			data: render.SearchPage{Site: site, Title: "搜索", Canonical: site.URL + "/search", Query: "玛窦", Books: []render.SearchBookHit{{ID: 1, Slug: "matthew", Name: "玛窦福音"}},
				Verses: []render.SearchVerseHit{{BookID: 1, BookSlug: "matthew", BookName: "玛窦福音", Chapter: 1, VerseRef: "1", LineIndex: 1, Parts: []render.HighlightPart{{Text: "玛窦", Match: true}}}},
				Total:  1, Page: 1, PerPage: 50, TotalPages: 1, HasResults: true},
			want:    []string{".search-form", ".book-hit-link", ".verse-hits"},
			notWant: []string{".testament-title", ".verse .vt", ".empty-state"},
		},
		"search.html#empty": {
			data:    render.SearchPage{Site: site, Title: "搜索", Canonical: site.URL + "/search", Query: "", Page: 1, PerPage: 50},
			want:    []string{".search-form", ".empty-state", ".empty-title"},
			notWant: []string{".testament-title", ".book-hits", ".verse-hits"},
		},
		"recent.html": {
			data:    render.RecentPage{Site: site, Title: "最近阅读"},
			want:    []string{".recent-page", ".recent-item", ".recent-title"},
			notWant: []string{".testament-title", ".verse .vt"},
		},
		"bookmarks.html": {
			data:    render.BookmarksPage{Site: site, Title: "我的收藏"},
			want:    []string{".bookmarks-list", ".bookmark-item", ".bookmark-link"},
			notWant: []string{".testament-title", ".verse .vt"},
		},
		"notfound.html": {
			data:    render.NotFoundPage{Site: site, Title: "404", Message: "不存在"},
			want:    []string{".message-page", ".message-code"},
			notWant: []string{".testament-title", ".ai-panel{", ".recent-page"},
		},
	}
	for name, tc := range pages {
		tmplName := name
		if i := strings.IndexByte(tmplName, '#'); i >= 0 {
			tmplName = tmplName[:i]
		}
		out, err := r.RenderBytes(tmplName, tc.data)
		if err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		html := string(out)
		if name == "chapter.html" {
			if !strings.Contains(html, `<span class="vt"><span class="vtx">亚巴郎之子</span></span>`) {
				t.Error("chapter.html: verse text missing vtx inline wrapper")
			}
		}
		if name == "book.html" {
			for _, want := range []string{`id="offline-book"`, `data-book-slug="matthew"`, `id="offline-download"`, `id="offline-remove"`, `id="offline-status"`} {
				if !strings.Contains(html, want) {
					t.Errorf("book.html: missing %q", want)
				}
			}
			navPos := strings.Index(html, `class="book-nav"`)
			offlinePos := strings.Index(html, `id="offline-book"`)
			if navPos < 0 || offlinePos < 0 || offlinePos < navPos {
				t.Errorf("book.html: offline section should be at page bottom after book-nav (nav=%d offline=%d)", navPos, offlinePos)
			}
		}
		if strings.Contains(html, "/*__SIGAO_INLINE_CSS__*/") {
			t.Errorf("%s: CSS marker was not substituted", name)
		}
		start := strings.LastIndex(html, "<style>")
		end := strings.LastIndex(html, "</style>")
		if start < 0 || end < start {
			t.Errorf("%s: missing inline style block", name)
			continue
		}
		css := html[start+len("<style>") : end]
		if len(css) == 0 || len(css) >= len(fullCSS) {
			t.Errorf("%s: CSS subset size %d not smaller than full %d", name, len(css), len(fullCSS))
		}
		for _, want := range tc.want {
			if !strings.Contains(css, want) {
				t.Errorf("%s: CSS subset missing %q", name, want)
			}
		}
		for _, notWant := range tc.notWant {
			if strings.Contains(css, notWant) {
				t.Errorf("%s: CSS subset unexpectedly contains %q", name, notWant)
			}
		}
	}
	// Admin templates do not use app.css and must not leak the inline CSS marker.
	base := render.AdminBase{Site: site, AdminUser: "admin", CSRF: "tok", LoggedIn: true}
	out, err := r.RenderBytes("admin_login.html", render.AdminLoginPage{Site: site, Title: "登录", CSRF: "tok"})
	if err != nil {
		t.Fatalf("render admin_login: %v", err)
	}
	if strings.Contains(string(out), "/*__SIGAO_INLINE_CSS__*/") {
		t.Error("admin template emitted CSS marker")
	}
	if !strings.Contains(strings.ToLower(string(out)), "<html") {
		t.Error("admin template missing html")
	}
	_ = base
}

func TestEarlyDeferScriptInHead(t *testing.T) {
	r, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	site := r.Site(&config.Config{SiteURL: "https://sigao.app"})
	book := &model.Book{ID: 1, Slug: "matthew", Name: "玛窦福音", Testament: "新约", Category: "福音", OrderIndex: 47, ChapterCount: 28}
	pages := map[string]any{
		"home.html":     render.HomePage{Site: site, Title: "首页", Canonical: site.URL + "/"},
		"book.html":     render.BookPage{Site: site, Title: "书", Canonical: site.URL + "/book/matthew/", Book: book},
		"chapter.html":  render.ChapterPage{Site: site, Title: "章", Canonical: site.URL + "/book/matthew/1/", Book: book, Chapter: 1},
		"search.html":   render.SearchPage{Site: site, Title: "搜索", Canonical: site.URL + "/search", Page: 1, PerPage: 50},
		"recent.html":   render.RecentPage{Site: site, Title: "最近阅读"},
		"notfound.html": render.NotFoundPage{Site: site, Title: "404", Message: "不存在"},
		"error.html":    render.ErrorPage{Site: site, Title: "500", Message: "错误"},
	}
	for name, data := range pages {
		out, err := r.RenderBytes(name, data)
		if err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		html := string(out)
		script := `<script src="` + site.AssetJS + `" defer></script>`
		if n := strings.Count(html, script); n != 1 {
			t.Errorf("%s: expected exactly 1 app.js defer script, got %d", name, n)
		}
		if strings.Count(html, `<script src="`+site.AssetJS) != 1 {
			t.Errorf("%s: duplicate app.js script tags", name)
		}
		headEnd := strings.Index(html, "</head>")
		scriptPos := strings.Index(html, script)
		if headEnd < 0 || scriptPos < 0 || scriptPos > headEnd {
			t.Errorf("%s: app.js script not in head (pos=%d headEnd=%d)", name, scriptPos, headEnd)
		}
		offlineScript := `<script src="` + site.AssetOfflineJS + `" defer></script>`
		if name == "book.html" {
			if !strings.Contains(html, offlineScript) {
				t.Error("book.html: missing deferred offline.js script")
			}
			if strings.Index(html, offlineScript) > headEnd {
				t.Error("book.html: offline.js script not in head")
			}
		} else if strings.Contains(html, offlineScript) {
			t.Errorf("%s: offline.js should only be loaded on book pages", name)
		}
		if name == "chapter.html" {
			if !strings.Contains(html, `data-ai-script="`+site.AssetAIJS+`"`) {
				t.Error("chapter.html: missing data-ai-script")
			}
			if strings.Contains(html, `<script src="`+site.AssetAIJS) {
				t.Error("chapter.html: ai.js should be lazy-loaded, not eager")
			}
			for _, want := range []string{`role="dialog"`, `aria-modal="true"`, `class="ai-panel-body" tabindex="-1"`, `id="ai-content" class="ai-content" tabindex="-1"`} {
				if !strings.Contains(html, want) {
					t.Errorf("chapter.html: missing %q", want)
				}
			}
			if strings.Contains(html, "ai-disclaimer") || strings.Contains(html, "内容由 AI 生成，采用天主教视角") {
				t.Error("chapter.html: AI disclaimer should be removed")
			}
		}
	}
}

func TestAIPanelCSSIsLazyInAIJS(t *testing.T) {
	appCSS, err := web.FS.ReadFile("static/app.css")
	if err != nil {
		t.Fatalf("read app.css: %v", err)
	}
	aiJS, err := web.FS.ReadFile("static/ai.js")
	if err != nil {
		t.Fatalf("read ai.js: %v", err)
	}
	if strings.Contains(string(appCSS), ".ai-panel{") {
		t.Error("app.css still contains .ai-panel rules")
	}
	if strings.Contains(string(appCSS), ".ai-content .ai-refs{") {
		t.Error("app.css still contains .ai-content .ai-refs rules")
	}
	if !strings.Contains(string(appCSS), ".ai-actions{") {
		t.Error("app.css lost visible AI action button styles")
	}
	if !strings.Contains(string(aiJS), ".ai-panel{") || !strings.Contains(string(aiJS), "injectAICSS") {
		t.Error("ai.js does not embed/inject AI panel CSS")
	}
}

func TestPublicPagesHaveNoFooter(t *testing.T) {
	r, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	site := r.Site(&config.Config{SiteURL: "https://sigao.app"})
	pages := map[string]any{
		"home.html":     render.HomePage{Site: site, Title: "首页"},
		"book.html":     render.BookPage{Site: site, Title: "书", Book: &model.Book{ID: 1, Slug: "genesis", Name: "创世纪"}},
		"chapter.html":  render.ChapterPage{Site: site, Title: "章", Book: &model.Book{ID: 1, Slug: "genesis", Name: "创世纪"}, Chapter: 1},
		"search.html":   render.SearchPage{Site: site, Title: "搜索", Page: 1, PerPage: 50},
		"recent.html":   render.RecentPage{Site: site, Title: "最近阅读"},
		"notfound.html": render.NotFoundPage{Site: site, Title: "404"},
		"error.html":    render.ErrorPage{Site: site, Title: "500"},
	}
	for name, data := range pages {
		html, err := r.RenderBytes(name, data)
		if err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		for _, unwanted := range []string{"<footer", "site-footer", "footer-inner", "footer-note"} {
			if strings.Contains(string(html), unwanted) {
				t.Errorf("%s: footer markup remains (%q)", name, unwanted)
			}
		}
		if n := strings.Count(string(html), `id="back-to-top"`); n != 1 {
			t.Errorf("%s: back-to-top count = %d, want 1", name, n)
		}
		if !strings.Contains(string(html), `class="back-to-top"`) || !strings.Contains(string(html), `aria-label="返回顶部"`) {
			t.Errorf("%s: back-to-top markup missing", name)
		}
		if strings.Contains(string(html), "is-target") || strings.Contains(string(html), "verse:target") {
			t.Errorf("%s: verse target highlight remains", name)
		}
	}
}

func TestAdminPromptNewTemplate(t *testing.T) {
	r, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	site := r.Site(&config.Config{SiteURL: "https://sigao.app"})
	prompt := &model.Prompt{Type: "function", FunctionType: "summary", Lang: "zh", IsActive: true}
	base := render.AdminBase{Site: site, AdminUser: "admin", CSRF: "tok", Active: "prompts", LoggedIn: true}
	out, err := r.RenderBytes("admin_prompt_edit.html", render.AdminPromptEditPage{AdminBase: base, Title: "新增提示词", Prompt: prompt, IsNew: true})
	if err != nil {
		t.Fatalf("render new prompt: %v", err)
	}
	html := string(out)
	for _, want := range []string{`action="/admin/prompts/new"`, `name="function_type"`, `value="summary"`, `创建后立即选用`, `name="prompt_template"`, `name="prompt_type" value="function"`} {
		if !strings.Contains(html, want) {
			t.Errorf("new prompt page missing %q", want)
		}
	}
	sysPrompt := &model.Prompt{Type: "system", Lang: "zh", IsActive: true}
	sysOut, err := r.RenderBytes("admin_prompt_edit.html", render.AdminPromptEditPage{AdminBase: base, Title: "新增系统提示词", Prompt: sysPrompt, IsNew: true})
	if err != nil {
		t.Fatalf("render new system prompt: %v", err)
	}
	sysHTML := string(sysOut)
	for _, want := range []string{`新增系统提示词`, `name="prompt_type" value="system"`, `系统提示词（所有 AI 功能共用）`, `系统提示词不需要 <code>{verses}</code> 占位符`} {
		if !strings.Contains(sysHTML, want) {
			t.Errorf("new system prompt page missing %q", want)
		}
	}
	if strings.Contains(sysHTML, `name="function_type"`) {
		t.Error("new system prompt page should not expose function select")
	}
}

func TestPublicHeadSEOAndAssets(t *testing.T) {
	r, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	site := r.Site(&config.Config{SiteURL: "https://sigao.app"})
	book := &model.Book{ID: 1, Slug: "genesis", Name: "创世纪", Testament: "旧约", Category: "梅瑟五书", ChapterCount: 50}
	cases := map[string]any{
		"home.html":      render.HomePage{Site: site, Title: "首页", Canonical: site.URL + "/"},
		"book.html":      render.BookPage{Site: site, Title: "书", Canonical: site.URL + "/book/genesis/", Book: book, Intro: render.BookIntroFor("genesis")},
		"chapter.html":   render.ChapterPage{Site: site, Title: "章", Canonical: site.URL + "/book/genesis/1/", Book: book, Chapter: 1},
		"bookmarks.html": render.BookmarksPage{Site: site, Title: "我的收藏", Canonical: site.URL + "/bookmarks/"},
	}
	for name, data := range cases {
		html, err := r.RenderBytes(name, data)
		if err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		s := string(html)
		if strings.Contains(s, `name="robots" content="noindex`) {
			t.Errorf("%s: public page still has noindex meta", name)
		}
		for _, want := range []string{`rel="manifest"`, `property="og:title"`, `property="og:image"`, `name="sw-version"`, `name="theme-color" content="#f8f2ea" data-sigao-theme`, `name="color-scheme" content="light" data-sigao-theme`, `html[data-theme="dark"]{background:#121212;color-scheme:dark}`} {
			if !strings.Contains(s, want) {
				t.Errorf("%s: missing %q", name, want)
			}
		}
		if strings.Contains(s, `<meta name="theme-color" content="#f8f2ea">`) {
			t.Errorf("%s: unmarked light theme-color meta", name)
		}
		boot := `<script>` + string(site.BootInline) + `</script>`
		bootPos := strings.Index(s, boot)
		descPos := strings.Index(s, `<meta name="description"`)
		if bootPos < 0 || descPos < 0 || bootPos > descPos {
			t.Errorf("%s: theme bootstrap not placed before description meta (boot=%d desc=%d)", name, bootPos, descPos)
		}
	}
	// Bookmark page and book intro content.
	bookHTML, _ := r.RenderBytes("book.html", render.BookPage{Site: site, Title: "书", Book: book, Intro: render.BookIntroFor("genesis")})
	if !strings.Contains(string(bookHTML), "本卷导读") || !strings.Contains(string(bookHTML), "创造并珍爱世界") || !strings.Contains(string(bookHTML), "搜索本卷") {
		t.Error("book page missing intro or local search form")
	}
	if !strings.Contains(string(bookHTML), "来源：思高圣经学会") {
		t.Error("book page missing intro source/update metadata")
	}
	chapterHTML, _ := r.RenderBytes("chapter.html", render.ChapterPage{Site: site, Title: "章", Book: book, Chapter: 1, Verses: []model.Verse{{LineIndex: 1, VerseRef: "1", Text: "起初"}}})
	for _, want := range []string{`id="share-chapter"`, `id="chapter-jump"`, `<label class="ai-basis-label" for="ai-basis">回答依据</label>`, `id="ai-citation-note"`, `id="ai-basis"`, `id="ai-retry"`, `data-chapter-count="50"`} {
		if !strings.Contains(string(chapterHTML), want) {
			t.Errorf("chapter page missing %q", want)
		}
	}
	for _, gone := range []string{`id="copy-chapter"`, "复制经文"} {
		if strings.Contains(string(chapterHTML), gone) {
			t.Errorf("chapter page still contains removed %q", gone)
		}
	}
	if strings.Contains(string(chapterHTML), "ai-copy") {
		t.Error("chapter page should not contain removed AI copy button")
	}
	// Admin pages must keep noindex.
	base := render.AdminBase{Site: site, AdminUser: "admin", CSRF: "tok", LoggedIn: true}
	adminHTML, _ := r.RenderBytes("admin_login.html", render.AdminLoginPage{Site: site, Title: "登录", CSRF: "tok"})
	if !strings.Contains(string(adminHTML), `name="robots" content="noindex,nofollow"`) {
		t.Error("admin login page lost noindex meta")
	}
	if !strings.Contains(string(adminHTML), `<meta name="theme-color" content="#7c1f2d">`) || strings.Contains(string(adminHTML), `data-sigao-theme`) {
		t.Error("admin login theme-color should stay static and unmarked")
	}
	_ = base
	if render.BookIntroFor("does-not-exist") != nil {
		t.Error("unknown book should have no intro")
	}
	count := 0
	for _, slug := range []string{"genesis", "exodus", "matthew", "revelation"} {
		if render.BookIntroFor(slug) != nil {
			count++
		}
	}
	if count != 4 {
		t.Errorf("curated intros present = %d, want 4", count)
	}
}

func TestOfflineTemplatesAndAssets(t *testing.T) {
	r, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	site := r.Site(&config.Config{SiteURL: "https://sigao.app"})
	offlineHTML, err := r.RenderBytes("offline.html", render.OfflinePage{
		Site: site, Title: "离线阅读", Canonical: site.URL + "/offline/", ManifestURL: "/assets/offline-manifest-abc.json",
	})
	if err != nil {
		t.Fatalf("render offline: %v", err)
	}
	oh := string(offlineHTML)
	for _, want := range []string{
		`id="offline-page"`, `data-manifest-url="/assets/offline-manifest-abc.json"`,
		`id="offline-site-panel"`, `id="offline-site-download"`, `id="offline-site-remove"`, `id="offline-site-progress"`, `id="offline-site-progress-bar"`, `role="progressbar"`,
		`<script src="` + site.AssetOfflineSiteJS + `" defer></script>`,
	} {
		if !strings.Contains(oh, want) {
			t.Errorf("offline.html missing %q", want)
		}
	}
	if strings.Contains(oh, site.AssetOfflineSearchJS) {
		t.Error("offline.html should not load offline-search.js")
	}
	// Inline CSS subset must contain both static and dynamic offline rules.
	for _, want := range []string{".offline-book", ".offline-status.is-error", ".download-progress", ".download-progress-bar", "@keyframes download-progress-slide", ".offline-actions .btn", ".offline-meta", ".offline-note"} {
		if !strings.Contains(oh, want) {
			t.Errorf("offline.html CSS subset missing %q", want)
		}
	}

	searchHTML, err := r.RenderBytes("offline_search.html", render.OfflineSearchPage{
		Site: site, Title: "离线搜索", Canonical: site.URL + "/offline-search/", SearchIndexURL: "/assets/offline-search-abc.json",
	})
	if err != nil {
		t.Fatalf("render offline_search: %v", err)
	}
	sh := string(searchHTML)
	for _, want := range []string{
		`id="offline-search-page"`, `data-index-url="/assets/offline-search-abc.json"`,
		`id="offline-search-form"`, `id="search-q"`, `id="search-testament"`, `id="search-book"`,
		`id="offline-search-results"`, `name="robots" content="noindex,nofollow"`,
		`<p class="empty-title">开始搜索</p>`, `请输入书卷名称或经文中的关键词`,
		`离线时使用已下载的思高圣经全站索引在本机搜索，查询不会发送到网络；联网时使用在线搜索。`,
		`<script src="` + site.AssetOfflineSearchJS + `" defer></script>`,
	} {
		if !strings.Contains(sh, want) {
			t.Errorf("offline_search.html missing %q", want)
		}
	}
	if strings.Contains(sh, "正在加载离线搜索索引") {
		t.Error("offline_search.html should not pre-render loading state")
	}
	for _, want := range []string{".search-form", ".offline-search-note", ".book-hit-link", ".hit-link", ".verse-hits", ".pagination", ".empty-state", "#offline-search-page #search-book{min-width:8.6em;}"} {
		if !strings.Contains(sh, want) {
			t.Errorf("offline_search.html CSS subset missing %q", want)
		}
	}
	if strings.Contains(oh, "offline-search.js") || strings.Contains(sh, "offline-site.js") {
		t.Error("offline utility pages load each other's scripts")
	}
}

func TestSearchFiltersApplyImmediatelyWithoutButton(t *testing.T) {
	r, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	site := r.Site(&config.Config{SiteURL: "https://sigao.app"})
	searchHTML, err := r.RenderBytes("search.html", render.SearchPage{
		Site: site, Title: "搜索", Canonical: site.URL + "/search",
		Query: "宽恕", FilterTestament: "新约", FilterBook: "matthew", Filtered: true,
		BookOptions: []render.BookOption{{Slug: "matthew", Name: "玛窦福音", Testament: "新约"}},
	})
	if err != nil {
		t.Fatalf("render search: %v", err)
	}
	offlineHTML, err := r.RenderBytes("offline_search.html", render.OfflineSearchPage{
		Site: site, Title: "离线搜索", Canonical: site.URL + "/offline-search/", SearchIndexURL: "/assets/offline-search-abc.json",
	})
	if err != nil {
		t.Fatalf("render offline_search: %v", err)
	}
	for name, html := range map[string]string{"search.html": string(searchHTML), "offline_search.html": string(offlineHTML)} {
		if strings.Contains(html, "应用筛选") {
			t.Errorf("%s should not render an apply-filters button", name)
		}
		for _, want := range []string{`id="search-testament"`, `id="search-book"`} {
			if !strings.Contains(html, want) {
				t.Errorf("%s missing filter control %q", name, want)
			}
		}
	}
}

func TestRecentBookmarksStaticEmptyStates(t *testing.T) {
	r, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	site := r.Site(&config.Config{SiteURL: "https://sigao.app"})
	cases := map[string]struct {
		tmpl string
		data any
		want []string
	}{
		"recent": {
			tmpl: "recent.html",
			data: render.RecentPage{Site: site, Title: "最近阅读", Canonical: site.URL + "/recent/"},
			want: []string{`<p class="muted recent-empty">暂无阅读记录，去首页开始阅读吧。</p>`, `需要启用 JavaScript 显示本地阅读记录。`},
		},
		"bookmarks": {
			tmpl: "bookmarks.html",
			data: render.BookmarksPage{Site: site, Title: "我的收藏", Canonical: site.URL + "/bookmarks/"},
			want: []string{`<p class="muted recent-empty">暂无收藏，长按或点击经文即可收藏。</p>`, `需要启用 JavaScript 显示本地收藏的经文。`},
		},
	}
	for name, tc := range cases {
		out, err := r.RenderBytes(tc.tmpl, tc.data)
		if err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		for _, want := range tc.want {
			if !strings.Contains(string(out), want) {
				t.Errorf("%s missing %q", name, want)
			}
		}
	}
}
