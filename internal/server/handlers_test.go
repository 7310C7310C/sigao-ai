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
	"strings"
	"testing"

	"github.com/7310C7310C/sigao-ai/internal/ai"
	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/internal/db"
	"github.com/7310C7310C/sigao-ai/internal/render"
	"github.com/7310C7310C/sigao-ai/internal/site"
	"github.com/7310C7310C/sigao-ai/internal/store"
)

var handlerTestCSRFRE = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

type handlerTestEnv struct {
	cfg     *config.Config
	handler http.Handler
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
	return &handlerTestEnv{cfg: cfg, handler: srv.Handler()}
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
		for _, c := range chunks {
			payload, _ := json.Marshal(map[string]any{
				"choices": []any{map[string]any{"delta": map[string]any{"content": c}}},
			})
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
}
