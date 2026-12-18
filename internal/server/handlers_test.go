package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/7310C7310C/sigao-ai/internal/ai"
	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/internal/db"
	"github.com/7310C7310C/sigao-ai/internal/model"
	"github.com/7310C7310C/sigao-ai/internal/render"
	"github.com/7310C7310C/sigao-ai/internal/site"
	"github.com/7310C7310C/sigao-ai/internal/store"
)

var handlerTestCSRFRE = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

type handlerTestEnv struct {
	cfg     *config.Config
	handler http.Handler
	st      *store.Store
}

func newHandlerTestEnv(t *testing.T) *handlerTestEnv {
	t.Helper()
	tmp := t.TempDir()
	cfg := &config.Config{
		AppEnv:            "development",
		SiteURL:           "https://sigao.app",
		DBPath:            filepath.Join(tmp, "data", "sigao.db"),
		StaticRoot:        filepath.Join(tmp, "static"),
		BackupDir:         filepath.Join(tmp, "backups"),
		AdminUser:         "admin",
		AdminPass:         "Str0ng-Random-Admin-Pass-42",
		SessionSecret:     strings.Repeat("s", 64),
		MagisteriumKey:    "test-key",
		MagisteriumURL:    "http://127.0.0.1:1/unused",
		MagisteriumModel:  "magisterium-1",
		AIMaxConcurrency:  1,
		AIDailyMax:        10,
		AIPerIPHour:       100,
		AIForcePerIP10Min: 10,
	}
	sqlDB, err := db.Open(cfg.DBPath)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, sqlDB); err != nil {
		t.Fatalf("migrate test db: %v", err)
	}

	res, err := sqlDB.ExecContext(ctx,
		`INSERT INTO translations (code, name, lang) VALUES ('sigao_cn', '思高(简体)', 'zh')`)
	if err != nil {
		t.Fatalf("insert translation: %v", err)
	}
	translationID, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("translation id: %v", err)
	}

	insertBook := func(slug, name, testament, category string, orderIndex int) int64 {
		t.Helper()
		res, err := sqlDB.ExecContext(ctx,
			`INSERT INTO books (slug, code, name, testament, category, order_index, chapter_count)
			 VALUES (?, ?, ?, ?, ?, ?, 1)`,
			slug, slug, name, testament, category, orderIndex)
		if err != nil {
			t.Fatalf("insert book %s: %v", slug, err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			t.Fatalf("book id %s: %v", slug, err)
		}
		return id
	}
	genesisID := insertBook("genesis", "创世纪", "旧约", "律法", 1)
	matthewID := insertBook("matthew", "玛窦福音", "新约", "福音", 2)

	insertVerse := func(bookID int64, chapter int, verseRef string, lineIndex int, kind, text string) {
		t.Helper()
		if _, err := sqlDB.ExecContext(ctx,
			`INSERT INTO verses (translation_id, book_id, chapter, verse_ref, line_index, type, text, content_hash)
			 VALUES (?, ?, ?, ?, ?, ?, ?, '')`,
			translationID, bookID, chapter, verseRef, lineIndex, kind, text); err != nil {
			t.Fatalf("insert verse book=%d ch=%d line=%d: %v", bookID, chapter, lineIndex, err)
		}
	}
	insertVerse(genesisID, 1, "1", 1, "verse", "起初，天主创造天地。")
	insertVerse(matthewID, 1, "1", 1, "verse", "亚巴郎之子，达味之子的族谱。")
	insertVerse(matthewID, 1, "2", 2, "verse", "玛窦记载了耶稣的族谱。")

	st := store.New(sqlDB)
	renderer, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	builder := site.NewBuilder(st, cfg, renderer)
	aiSvc := ai.NewService(cfg, st)
	srv, err := New(cfg, st, renderer, builder, aiSvc)
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	return &handlerTestEnv{cfg: cfg, handler: srv.Handler(), st: st}
}

func (e *handlerTestEnv) do(method, target string, body io.Reader, cookies []*http.Cookie, contentType string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func handlerTestCSRF(t *testing.T, body string) string {
	t.Helper()
	m := handlerTestCSRFRE.FindStringSubmatch(body)
	if len(m) != 2 || m[1] == "" {
		t.Fatalf("CSRF token not found in HTML body (len=%d)", len(body))
	}
	return m[1]
}

func assertHandlerJSONOK(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantOK bool) {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body=%s)", rec.Code, wantStatus, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var payload struct {
		OK *bool `json:"ok"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response is not valid JSON: %v (body=%q)", err, rec.Body.String())
	}
	if payload.OK == nil {
		t.Fatalf("JSON response missing ok field (body=%q)", rec.Body.String())
	}
	if *payload.OK != wantOK {
		t.Fatalf("JSON ok = %v, want %v (body=%q)", *payload.OK, wantOK, rec.Body.String())
	}
}

func TestHandlerHealthz(t *testing.T) {
	env := newHandlerTestEnv(t)
	rec := env.do(http.MethodGet, "https://sigao.app/healthz", nil, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"ok":true`) {
		t.Fatalf("GET /healthz body = %q, want JSON containing \"ok\":true", body)
	}
	if got := rec.Header().Get("Strict-Transport-Security"); got == "" {
		t.Error("Strict-Transport-Security header missing")
	}
	if got := rec.Header().Get("Content-Security-Policy"); got == "" {
		t.Error("Content-Security-Policy header missing")
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("GET /healthz Content-Type = %q, want application/json", ct)
	}
}

func TestHandlerSearch(t *testing.T) {
	env := newHandlerTestEnv(t)

	rec := env.do(http.MethodGet, "https://sigao.app/search?q="+url.QueryEscape("玛窦"), nil, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /search?q=玛窦 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "玛窦福音") {
		t.Error("GET /search?q=玛窦 body missing book result 玛窦福音")
	}
	if !strings.Contains(body, `/book/matthew/`) {
		t.Error("GET /search?q=玛窦 body missing /book/matthew/ link")
	}
	if !strings.Contains(body, `/book/matthew/1/#v-2`) {
		t.Error("GET /search?q=玛窦 body missing matching verse link")
	}

	xssQuery := `<script>alert(1)</script>`
	xssRec := env.do(http.MethodGet, "https://sigao.app/search?q="+url.QueryEscape(xssQuery), nil, nil, "")
	if xssRec.Code != http.StatusOK {
		t.Fatalf("GET /search XSS query status = %d, want 200", xssRec.Code)
	}
	xssBody := xssRec.Body.String()
	if strings.Contains(xssBody, xssQuery) {
		t.Error("search page contains raw <script>alert(1)</script> from query; must be escaped")
	}
	if !strings.Contains(xssBody, "&lt;script&gt;") {
		t.Error("search page missing HTML-escaped query text")
	}
}

func TestAdminLoginCSRFAndRebuild(t *testing.T) {
	env := newHandlerTestEnv(t)

	// Unauthenticated admin access redirects to the login page.
	rec := env.do(http.MethodGet, "https://sigao.app/admin/", nil, nil, "")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("GET /admin/ without session status = %d, want 303", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/admin/login" {
		t.Fatalf("GET /admin/ without session Location = %q, want /admin/login", loc)
	}

	// Login page renders a CSRF token with no-store caching.
	loginPage := env.do(http.MethodGet, "https://sigao.app/admin/login", nil, nil, "")
	if loginPage.Code != http.StatusOK {
		t.Fatalf("GET /admin/login status = %d, want 200", loginPage.Code)
	}
	if cc := loginPage.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Errorf("GET /admin/login Cache-Control = %q, want no-store", cc)
	}
	loginCSRF := handlerTestCSRF(t, loginPage.Body.String())

	// Wrong CSRF is rejected before checking credentials.
	badForm := url.Values{
		"username": {"admin"},
		"password": {"Str0ng-Random-Admin-Pass-42"},
		"csrf":     {"wrong-token"},
	}
	badRec := env.do(http.MethodPost, "https://sigao.app/admin/login", strings.NewReader(badForm.Encode()), nil, "application/x-www-form-urlencoded")
	if badRec.Code != http.StatusForbidden {
		t.Fatalf("POST /admin/login wrong csrf status = %d, want 403", badRec.Code)
	}

	// Correct login sets an HttpOnly SameSite=Lax session cookie and redirects.
	goodForm := url.Values{
		"username": {"admin"},
		"password": {"Str0ng-Random-Admin-Pass-42"},
		"csrf":     {loginCSRF},
	}
	goodRec := env.do(http.MethodPost, "https://sigao.app/admin/login", strings.NewReader(goodForm.Encode()), nil, "application/x-www-form-urlencoded")
	if goodRec.Code != http.StatusSeeOther {
		t.Fatalf("POST /admin/login status = %d, want 303 (body=%s)", goodRec.Code, goodRec.Body.String())
	}
	if loc := goodRec.Header().Get("Location"); loc != "/admin/" {
		t.Fatalf("POST /admin/login Location = %q, want /admin/", loc)
	}
	var session *http.Cookie
	for _, c := range goodRec.Result().Cookies() {
		if c.Name == sessionCookie {
			session = c
			break
		}
	}
	if session == nil || session.Value == "" {
		t.Fatalf("POST /admin/login did not set %s cookie", sessionCookie)
	}
	if !session.HttpOnly {
		t.Error("session cookie is missing HttpOnly")
	}
	if session.SameSite != http.SameSiteLaxMode {
		t.Errorf("session cookie SameSite = %v, want Lax", session.SameSite)
	}

	// Authenticated dashboard works and exposes a session-bound CSRF token.
	dashRec := env.do(http.MethodGet, "https://sigao.app/admin/", nil, []*http.Cookie{session}, "")
	if dashRec.Code != http.StatusOK {
		t.Fatalf("GET /admin/ with session status = %d, want 200", dashRec.Code)
	}
	sessionCSRF := handlerTestCSRF(t, dashRec.Body.String())
	if sessionCSRF == loginCSRF {
		t.Error("session CSRF token must differ from login CSRF token")
	}

	// A CSRF token supplied only in the query string must not be accepted.
	queryOnlyURL := "https://sigao.app/admin/rebuild?csrf=" + url.QueryEscape(sessionCSRF)
	queryRec := env.do(http.MethodPost, queryOnlyURL, nil, []*http.Cookie{session}, "")
	if queryRec.Code != http.StatusForbidden {
		t.Fatalf("POST /admin/rebuild?csrf=... status = %d, want 403 (query token must be rejected)", queryRec.Code)
	}

	// A form-body CSRF token succeeds, redirects and publishes the static site.
	rebuildForm := url.Values{"csrf": {sessionCSRF}}
	rebuildRec := env.do(http.MethodPost, "https://sigao.app/admin/rebuild", strings.NewReader(rebuildForm.Encode()), []*http.Cookie{session}, "application/x-www-form-urlencoded")
	if rebuildRec.Code != http.StatusSeeOther {
		t.Fatalf("POST /admin/rebuild status = %d, want 303 (body=%s)", rebuildRec.Code, rebuildRec.Body.String())
	}
	if loc := rebuildRec.Header().Get("Location"); loc != "/admin/" {
		t.Fatalf("POST /admin/rebuild Location = %q, want /admin/", loc)
	}
	currentPath := filepath.Join(env.cfg.StaticRoot, "current")
	info, err := os.Lstat(currentPath)
	if err != nil {
		t.Fatalf("static current symlink missing after rebuild: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("static current is not a symlink (mode=%v)", info.Mode())
	}
	if _, err := os.Stat(filepath.Join(currentPath, "index.html")); err != nil {
		t.Errorf("static release missing index.html through current symlink: %v", err)
	}
}

func TestAPIGenerateAndNotFound(t *testing.T) {
	env := newHandlerTestEnv(t)

	badRec := env.do(http.MethodPost, "https://sigao.app/api/ai/generate", strings.NewReader("{not-json"), nil, "application/json")
	assertHandlerJSONOK(t, badRec, http.StatusBadRequest, false)

	unknownBody := `{"book_id":9999,"chapter":1,"function_type":"summary","lang":"zh"}`
	unknownRec := env.do(http.MethodPost, "https://sigao.app/api/ai/generate", strings.NewReader(unknownBody), nil, "application/json")
	assertHandlerJSONOK(t, unknownRec, http.StatusNotFound, false)

	apiMissing := env.do(http.MethodGet, "https://sigao.app/api/nope", nil, nil, "")
	assertHandlerJSONOK(t, apiMissing, http.StatusNotFound, false)

	htmlMissing := env.do(http.MethodGet, "https://sigao.app/definitely-missing", nil, nil, "")
	if htmlMissing.Code != http.StatusNotFound {
		t.Fatalf("GET /definitely-missing status = %d, want 404", htmlMissing.Code)
	}
	if ct := htmlMissing.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("GET /definitely-missing Content-Type = %q, want text/html", ct)
	}
	if body := htmlMissing.Body.String(); !strings.Contains(body, "页面不存在") {
		t.Error("GET /definitely-missing body missing 404 HTML content")
	}
}

func TestCopyUploadLimited(t *testing.T) {
	var dst bytes.Buffer
	n, err := copyUploadLimited(&dst, strings.NewReader("0123456789"), 10)
	if err != nil {
		t.Fatalf("copyUploadLimited(10 bytes, limit 10) error = %v, want nil", err)
	}
	if n != 10 || dst.Len() != 10 {
		t.Fatalf("copyUploadLimited(10 bytes, limit 10) = (%d, %d bytes), want 10", n, dst.Len())
	}

	dst.Reset()
	if _, err := copyUploadLimited(&dst, strings.NewReader("0123456789A"), 10); !errors.Is(err, errUploadTooLarge) {
		t.Fatalf("copyUploadLimited(11 bytes, limit 10) error = %v, want errUploadTooLarge", err)
	}
}

func TestAIGenerateStreamsHTMLSnapshotsWithoutVerifiedText(t *testing.T) {
	env := newHandlerTestEnv(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		flusher, _ := w.(http.Flusher)
		chunks := []string{
			"[Verified Bible text — Si'gao]\n創世紀 1:1: 在起初天主創造了天地。\n\n---\n\n",
			"以下回答由 Magisterium AI 提供。\n\n",
			"**天主**创造天地，并赐给人尊严。",
		}
		for i, c := range chunks {
			body := map[string]any{
				"choices": []any{map[string]any{"delta": map[string]any{"content": c}}},
			}
			if i == len(chunks)-1 {
				body["citations"] = []map[string]any{{
					"document_title": "Doc One",
					"source_url":     "https://example.com/doc",
					"cited_text":     "very long upstream excerpt",
					"document_index": 0,
				}}
			}
			payload, _ := json.Marshal(body)
			_, _ = io.WriteString(w, "data: "+string(payload)+"\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	env.cfg.MagisteriumURL = upstream.URL
	env.cfg.MagisteriumStream = true

	body := strings.NewReader(`{"book_id":1,"chapter":1,"function_type":"summary","stream":true,"lang":"zh"}`)
	rec := env.do(http.MethodPost, "/api/ai/generate", body, nil, "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	out := rec.Body.String()
	if strings.Contains(out, "Verified Bible text") || strings.Contains(out, "創世紀 1:1") {
		t.Fatalf("verified Scripture leaked into stream: %s", out)
	}
	// Decode SSE data lines and inspect the rendered HTML payloads (json.Marshal
	// escapes < as \u003c, so a raw-string check is not enough).
	var snapshots, doneHTML []string
	var doneCitations []any
	event := ""
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "event: "):
			event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			var payload map[string]any
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &payload); err != nil {
				continue
			}
			if h, ok := payload["html"].(string); ok {
				if event == "html" {
					snapshots = append(snapshots, h)
				}
				if event == "done" {
					doneHTML = append(doneHTML, h)
					if cs, ok := payload["citations"].([]any); ok {
						doneCitations = cs
					}
				}
			}
		}
	}
	if len(snapshots) == 0 {
		t.Fatalf("missing html snapshot events: %s", out)
	}
	if len(doneHTML) == 0 {
		t.Fatalf("missing done html event: %s", out)
	}
	if !strings.Contains(doneHTML[0], "<strong>天主</strong>") {
		t.Fatalf("done html is not rendered Markdown: %q", doneHTML[0])
	}
	if strings.Contains(doneHTML[0], "Verified Bible text") {
		t.Fatalf("done html contains verified Scripture: %q", doneHTML[0])
	}
	if len(doneCitations) != 1 {
		t.Fatalf("done citations = %v, want 1 item", doneCitations)
	}
	cit, ok := doneCitations[0].(map[string]any)
	if !ok {
		t.Fatalf("done citation type = %T", doneCitations[0])
	}
	if cit["document_title"] != "Doc One" || cit["source_url"] != "https://example.com/doc" {
		t.Fatalf("done citation metadata lost: %v", cit)
	}
	if _, ok := cit["cited_text"]; ok {
		t.Fatalf("done citation leaked cited_text: %v", cit)
	}
	if _, ok := cit["document_index"]; ok {
		t.Fatalf("done citation leaked document_index: %v", cit)
	}
}

func TestPublicCitationsTrimsHeavyFields(t *testing.T) {
	in := []model.Citation{{
		DocumentTitle: "T",
		CitedText:     "long excerpt",
		DocumentIndex: 2,
		SourceURL:     "https://example.com/doc",
	}}
	out := publicCitations(in)
	if len(out) != 1 || out[0].DocumentTitle != "T" || out[0].SourceURL != "https://example.com/doc" {
		t.Fatalf("metadata lost: %+v", out)
	}
	if out[0].CitedText != "" || out[0].DocumentIndex != nil {
		t.Fatalf("heavy fields not cleared: %+v", out[0])
	}
	if in[0].CitedText != "long excerpt" || in[0].DocumentIndex != 2 {
		t.Fatalf("input mutated: %+v", in[0])
	}
	if got := publicCitations(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil citations should return empty slice, got %#v", got)
	}
}

func loginHandlerTestAdmin(t *testing.T, env *handlerTestEnv) (*http.Cookie, string) {
	t.Helper()
	loginPage := env.do(http.MethodGet, "https://sigao.app/admin/login", nil, nil, "")
	if loginPage.Code != http.StatusOK {
		t.Fatalf("GET login status = %d", loginPage.Code)
	}
	loginCSRF := handlerTestCSRF(t, loginPage.Body.String())
	form := url.Values{
		"username": {"admin"},
		"password": {env.cfg.AdminPass},
		"csrf":     {loginCSRF},
	}
	rec := env.do(http.MethodPost, "https://sigao.app/admin/login", strings.NewReader(form.Encode()), nil, "application/x-www-form-urlencoded")
	if rec.Code != http.StatusSeeOther && rec.Code != http.StatusFound {
		t.Fatalf("login status = %d body=%s", rec.Code, rec.Body.String())
	}
	var session *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			session = c
		}
	}
	if session == nil {
		t.Fatal("login did not set session cookie")
	}
	dash := env.do(http.MethodGet, "https://sigao.app/admin/prompts", nil, []*http.Cookie{session}, "")
	if dash.Code != http.StatusOK {
		t.Fatalf("GET admin prompts status = %d", dash.Code)
	}
	return session, handlerTestCSRF(t, dash.Body.String())
}

func TestAdminPromptManagementCRUD(t *testing.T) {
	env := newHandlerTestEnv(t)
	session, csrf := loginHandlerTestAdmin(t, env)
	cookies := []*http.Cookie{session}

	// List page shows the new-prompt entry point.
	list := env.do(http.MethodGet, "https://sigao.app/admin/prompts", nil, cookies, "")
	if !strings.Contains(list.Body.String(), "新增提示词") || !strings.Contains(list.Body.String(), "经文总结") {
		t.Fatal("prompt list missing management UI")
	}
	newPage := env.do(http.MethodGet, "https://sigao.app/admin/prompts/new", nil, cookies, "")
	if newPage.Code != http.StatusOK || !strings.Contains(newPage.Body.String(), `name="function_type"`) {
		t.Fatalf("new prompt page status=%d", newPage.Code)
	}

	ctx := context.Background()
	before, err := env.st.FunctionPrompt(ctx, "summary", "zh")
	if err != nil {
		t.Fatalf("initial summary prompt: %v", err)
	}
	// Create active custom prompt.
	create := url.Values{
		"csrf":            {csrf},
		"function_type":   {"summary"},
		"prompt_name":     {"测试总结"},
		"prompt_template": {"测试模板：\n\n{verses}"},
		"is_active":       {"1"},
	}
	rec := env.do(http.MethodPost, "https://sigao.app/admin/prompts/new", strings.NewReader(create.Encode()), cookies, "application/x-www-form-urlencoded")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create prompt status=%d body=%s", rec.Code, rec.Body.String())
	}
	active, err := env.st.FunctionPrompt(ctx, "summary", "zh")
	if err != nil || active.Name != "测试总结" || active.Key == before.Key {
		t.Fatalf("created prompt not active: %+v err=%v", active, err)
	}
	// Switch back to original prompt through the activate endpoint.
	act := url.Values{"csrf": {csrf}}
	rec = env.do(http.MethodPost, "https://sigao.app/admin/prompts/"+strconv.FormatInt(before.ID, 10)+"/activate", strings.NewReader(act.Encode()), cookies, "application/x-www-form-urlencoded")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("activate prompt status=%d", rec.Code)
	}
	active, _ = env.st.FunctionPrompt(ctx, "summary", "zh")
	if active.ID != before.ID {
		t.Fatalf("activate did not switch active: %+v", active)
	}
	// Edit the custom prompt to update its name/template (inactive save).
	edit := url.Values{
		"csrf":            {csrf},
		"prompt_name":     {"测试总结改"},
		"prompt_template": {"测试模板改：\n\n{verses}"},
	}
	rec = env.do(http.MethodPost, "https://sigao.app/admin/prompts/"+strconv.FormatInt(activeCtxID(t, env, "测试总结"), 10), strings.NewReader(edit.Encode()), cookies, "application/x-www-form-urlencoded")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("edit prompt status=%d body=%s", rec.Code, rec.Body.String())
	}
	if p, err := env.st.PromptByID(ctx, activeCtxID(t, env, "测试总结改")); err != nil || p.Template != "测试模板改：\n\n{verses}" {
		t.Fatalf("edit not saved: %+v err=%v", p, err)
	}
	// Deleting the active original selects another prompt; deleting last remaining fails.
	rec = env.do(http.MethodPost, "https://sigao.app/admin/prompts/"+strconv.FormatInt(before.ID, 10)+"/delete", strings.NewReader(act.Encode()), cookies, "application/x-www-form-urlencoded")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("delete active status=%d", rec.Code)
	}
	remain, err := env.st.FunctionPrompt(ctx, "summary", "zh")
	if err != nil || remain.ID == before.ID {
		t.Fatalf("active after delete: %+v err=%v", remain, err)
	}
}

func activeCtxID(t *testing.T, env *handlerTestEnv, name string) int64 {
	t.Helper()
	all, err := env.st.AllPrompts(context.Background())
	if err != nil {
		t.Fatalf("list prompts: %v", err)
	}
	for _, p := range all {
		if p.Name == name {
			return p.ID
		}
	}
	t.Fatalf("prompt %q not found", name)
	return 0
}

func TestAdminAuditResultsFilterAndPromptPreview(t *testing.T) {
	env := newHandlerTestEnv(t)
	session, _ := loginHandlerTestAdmin(t, env)
	cookies := []*http.Cookie{session}
	ctx := context.Background()

	// Audit log page lists the login action recorded above.
	audit := env.do(http.MethodGet, "https://sigao.app/admin/audit", nil, cookies, "")
	if audit.Code != http.StatusOK || !strings.Contains(audit.Body.String(), "审计日志") || !strings.Contains(audit.Body.String(), "login") {
		t.Fatalf("GET /admin/audit status=%d body=%s", audit.Code, audit.Body.String())
	}

	// Seed one AI response per book and verify the book filter.
	if _, err := env.st.SaveAIResponse(ctx, &model.AIResponse{
		BookID: 1, Chapter: 1, FunctionType: "summary", Lang: "zh", InputHash: "in1", PromptHash: "p1",
		Model: "m", ContentMD: "genesis", ContentHTML: "<p>genesis</p>", CitationsJSON: "[]",
	}); err != nil {
		t.Fatalf("save genesis response: %v", err)
	}
	if _, err := env.st.SaveAIResponse(ctx, &model.AIResponse{
		BookID: 2, Chapter: 1, FunctionType: "history", Lang: "zh", InputHash: "in2", PromptHash: "p2",
		Model: "m", ContentMD: "matthew", ContentHTML: "<p>matthew</p>", CitationsJSON: "[]",
	}); err != nil {
		t.Fatalf("save matthew response: %v", err)
	}
	filtered := env.do(http.MethodGet, "https://sigao.app/admin/ai-results?book=genesis&fn=summary", nil, cookies, "")
	body := filtered.Body.String()
	if filtered.Code != http.StatusOK || !strings.Contains(body, "创世纪") || strings.Contains(body, "玛窦福音 第 1 章") {
		t.Fatalf("book filter failed status=%d body=%s", filtered.Code, body)
	}

	// Prompt preview renders the combined prompt with the selected chapter.
	prompt, err := env.st.FunctionPrompt(ctx, "summary", "zh")
	if err != nil {
		t.Fatalf("active summary prompt: %v", err)
	}
	preview := env.do(http.MethodGet, "https://sigao.app/admin/prompts/"+strconv.FormatInt(prompt.ID, 10)+"/preview?book=genesis&chapter=1", nil, cookies, "")
	pbody := preview.Body.String()
	if preview.Code != http.StatusOK {
		t.Fatalf("GET prompt preview status=%d body=%s", preview.Code, preview.Body.String())
	}
	for _, want := range []string{"最终提示词", "起初，天主创造天地。", "创世纪 第 1 章"} {
		if !strings.Contains(pbody, want) {
			t.Errorf("prompt preview missing %q", want)
		}
	}
}

func TestSearchBookOptionsFollowTestament(t *testing.T) {
	env := newHandlerTestEnv(t)
	all := env.do(http.MethodGet, "https://sigao.app/search?q=", nil, nil, "")
	if all.Code != http.StatusOK {
		t.Fatalf("GET search status = %d", all.Code)
	}
	body := all.Body.String()
	if !strings.Contains(body, `value="genesis"`) || !strings.Contains(body, `value="matthew"`) {
		t.Fatal("unfiltered search should list both testaments' books")
	}
	ot := env.do(http.MethodGet, "https://sigao.app/search?q=&testament=%E6%97%A7%E7%BA%A6&book=matthew", nil, nil, "")
	otBody := ot.Body.String()
	if ot.Code != http.StatusOK {
		t.Fatalf("GET OT search status = %d", ot.Code)
	}
	if !strings.Contains(otBody, `value="genesis"`) {
		t.Error("OT search missing genesis option")
	}
	if strings.Contains(otBody, `<option value="matthew"`) {
		t.Error("OT search should not list NT book matthew")
	}
	if strings.Contains(otBody, `value="matthew" selected`) {
		t.Error("mismatched book matthew should not remain selected for OT")
	}
}

func TestAdminCreateSystemPrompt(t *testing.T) {
	env := newHandlerTestEnv(t)
	session, csrf := loginHandlerTestAdmin(t, env)
	cookies := []*http.Cookie{session}
	ctx := context.Background()

	list := env.do(http.MethodGet, "https://sigao.app/admin/prompts", nil, cookies, "")
	if !strings.Contains(list.Body.String(), "新增系统提示词") || !strings.Contains(list.Body.String(), "默认系统提示词·思高用语版") {
		t.Fatal("prompt list missing system prompt creation entry/new version")
	}
	newSys := env.do(http.MethodGet, "https://sigao.app/admin/prompts/new?type=system", nil, cookies, "")
	body := newSys.Body.String()
	if newSys.Code != http.StatusOK || !strings.Contains(body, "新增系统提示词") || !strings.Contains(body, `name="prompt_type" value="system"`) || strings.Contains(body, `name="function_type"`) {
		t.Fatalf("system prompt new page unexpected status=%d body=%s", newSys.Code, body)
	}
	// System prompt templates do not require {verses}.
	create := url.Values{
		"csrf":            {csrf},
		"prompt_type":     {"system"},
		"prompt_name":     {"系统测试版"},
		"prompt_template": {"系统测试内容，不含占位符。"},
		"is_active":       {"1"},
	}
	rec := env.do(http.MethodPost, "https://sigao.app/admin/prompts/new", strings.NewReader(create.Encode()), cookies, "application/x-www-form-urlencoded")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create system prompt status=%d body=%s", rec.Code, rec.Body.String())
	}
	active, err := env.st.SystemPrompt(ctx, "zh")
	if err != nil || active.Name != "系统测试版" || active.Template != "系统测试内容，不含占位符。" || !active.IsActive {
		t.Fatalf("created system prompt not active: %+v err=%v", active, err)
	}
	// Preview a system prompt renders its template directly.
	preview := env.do(http.MethodGet, "https://sigao.app/admin/prompts/"+strconv.FormatInt(active.ID, 10)+"/preview?book=genesis&chapter=1", nil, cookies, "")
	if preview.Code != http.StatusOK || !strings.Contains(preview.Body.String(), "系统测试内容，不含占位符。") {
		t.Fatalf("system prompt preview failed status=%d", preview.Code)
	}
	// Restoring the previous active system prompt still works.
	all, err := env.st.AllPrompts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var sigaoID int64
	for _, p := range all {
		if p.Key == "system_sigao_terms_zh" {
			sigaoID = p.ID
			break
		}
	}
	if sigaoID == 0 {
		t.Fatal("sigao terms system prompt not found")
	}
	act := url.Values{"csrf": {csrf}}
	rec = env.do(http.MethodPost, "https://sigao.app/admin/prompts/"+strconv.FormatInt(sigaoID, 10)+"/activate", strings.NewReader(act.Encode()), cookies, "application/x-www-form-urlencoded")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("activate sigao system prompt status=%d", rec.Code)
	}
	active, _ = env.st.SystemPrompt(ctx, "zh")
	if active == nil || active.Key != "system_sigao_terms_zh" || !strings.Contains(active.Template, "思高用语参考") {
		t.Fatalf("restored active system prompt = %+v", active)
	}
}
