package render_test

import (
	"html/template"
	"strings"
	"testing"
	"time"

	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/internal/model"
	"github.com/7310C7310C/sigao-ai/internal/render"
)

func TestRenderAllTemplates(t *testing.T) {
	r, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	site := render.Site{
		Title: "思高小助手", Description: "desc", URL: "https://sigao.app",
		AssetCSS: "/assets/app.css?v=1", AssetJS: "/assets/app.js?v=1", AssetBootJS: "/assets/boot.js?v=1",
		AdminCSS: "/assets/admin.css?v=1", AdminJS: "/assets/admin.js?v=1", AssetVersion: "1",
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
		"recent.html":            render.RecentPage{Site: site, Title: "最近阅读"},
		"notfound.html":          render.NotFoundPage{Site: site, Title: "404", Message: "不存在"},
		"error.html":             render.ErrorPage{Site: site, Title: "500", Message: "错误"},
		"admin_login.html":       render.AdminLoginPage{Site: site, Title: "登录", CSRF: "tok", Error: "err", Username: "admin"},
		"admin_dashboard.html":   render.AdminDashboardPage{AdminBase: base, Title: "后台", Stats: model.AIStats{Total: 1}, Usage: model.UsageStats{Day: "2026-12-15", Calls: 1}, BookCount: 73, VerseCount: 35761, PromptCount: 5, CacheCount: 1, BuildLabel: "2026-12-15"},
		"admin_import.html":      render.AdminImportPage{AdminBase: base, Title: "导入", HasReport: true, Success: true, Message: "ok", Rows: 1, Books: 1, Chapters: 1, Verses: 1, Errors: []string{"e"}, Warnings: []string{"w"}},
		"admin_prompts.html":     render.AdminPromptsPage{AdminBase: base, Title: "提示词", SystemPrompts: []model.Prompt{prompt}, FunctionPrompts: []model.Prompt{prompt}},
		"admin_prompt_edit.html": render.AdminPromptEditPage{AdminBase: base, Title: "编辑", Prompt: &prompt},
		"admin_results.html":     render.AdminResultsPage{AdminBase: base, Title: "结果", Results: []model.AIResponse{*resp}, Stats: model.AIStats{Total: 1}, Usage: model.UsageStats{}, Total: 1, Page: 1, TotalPages: 1},
		"admin_result.html":      render.AdminResultPage{AdminBase: base, Title: "详情", Result: resp, ContentHTML: template.HTML("<p>内容</p>"), Citations: []model.Citation{{DocumentTitle: "标题", SourceURL: "https://example.com"}}, RequestPretty: "{}", ResponsePretty: "{}"},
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
	if site.AssetAIJS == "" {
		t.Error("AssetAIJS empty")
	}
}
