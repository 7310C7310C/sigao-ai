// Package server provides the dynamic HTTP endpoints: search, AI, and admin.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/7310C7310C/sigao-ai/internal/ai"
	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/internal/model"
	"github.com/7310C7310C/sigao-ai/internal/render"
	"github.com/7310C7310C/sigao-ai/internal/search"
	"github.com/7310C7310C/sigao-ai/internal/site"
	"github.com/7310C7310C/sigao-ai/internal/store"
)

// Server owns all dynamic handlers.
type Server struct {
	cfg      *config.Config
	st       *store.Store
	renderer *render.Renderer
	builder  *site.Builder
	aiSvc    *ai.Service

	idxMu sync.RWMutex
	idx   *search.Index

	login *loginLimiter

	limMu   sync.Mutex
	ipGen   map[string][]time.Time
	ipForce map[string][]time.Time
}

// New creates a Server and builds the initial search index.
func New(cfg *config.Config, st *store.Store, r *render.Renderer, b *site.Builder, aiSvc *ai.Service) (*Server, error) {
	s := &Server{
		cfg:      cfg,
		st:       st,
		renderer: r,
		builder:  b,
		aiSvc:    aiSvc,
		login:    newLoginLimiter(),
		ipGen:    map[string][]time.Time{},
		ipForce:  map[string][]time.Time{},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := s.RebuildIndex(ctx); err != nil {
		return nil, fmt.Errorf("build search index: %w", err)
	}
	return s, nil
}

// RebuildIndex reloads the in-memory search index from SQLite.
func (s *Server) RebuildIndex(ctx context.Context) error {
	books, verses, err := s.st.SearchData(ctx)
	if err != nil {
		return err
	}
	idx := search.New(books, verses)
	s.idxMu.Lock()
	s.idx = idx
	s.idxMu.Unlock()
	return nil
}

func (s *Server) currentIndex() *search.Index {
	s.idxMu.RLock()
	defer s.idxMu.RUnlock()
	return s.idx
}

// Handler builds the HTTP handler tree.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /search", s.handleSearch)
	mux.HandleFunc("POST /api/ai/generate", s.handleAIGenerate)
	mux.HandleFunc("/api/", s.handleAPINotFound)

	mux.HandleFunc("GET /admin/login", s.handleLoginGet)
	mux.HandleFunc("POST /admin/login", s.handleLoginPost)

	admin := http.NewServeMux()
	admin.HandleFunc("GET /admin/", s.handleAdminDashboard)
	admin.HandleFunc("POST /admin/rebuild", s.handleAdminRebuild)
	admin.HandleFunc("GET /admin/import", s.handleAdminImportGet)
	admin.HandleFunc("POST /admin/import", s.handleAdminImportPost)
	admin.HandleFunc("GET /admin/prompts", s.handleAdminPrompts)
	admin.HandleFunc("GET /admin/prompts/new", s.handleAdminPromptNewGet)
	admin.HandleFunc("POST /admin/prompts/new", s.handleAdminPromptNewPost)
	admin.HandleFunc("GET /admin/prompts/{id}", s.handleAdminPromptEditGet)
	admin.HandleFunc("GET /admin/prompts/{id}/preview", s.handleAdminPromptPreview)
	admin.HandleFunc("POST /admin/prompts/{id}", s.handleAdminPromptEditPost)
	admin.HandleFunc("POST /admin/prompts/{id}/toggle", s.handleAdminPromptToggle)
	admin.HandleFunc("POST /admin/prompts/{id}/activate", s.handleAdminPromptActivate)
	admin.HandleFunc("POST /admin/prompts/{id}/delete", s.handleAdminPromptDelete)
	admin.HandleFunc("GET /admin/ai-results", s.handleAdminResults)
	admin.HandleFunc("GET /admin/ai-results/{id}", s.handleAdminResultDetail)
	admin.HandleFunc("GET /admin/ai-results/{id}/raw", s.handleAdminResultRaw)
	admin.HandleFunc("POST /admin/ai-results/{id}/delete", s.handleAdminResultDelete)
	admin.HandleFunc("POST /admin/ai-results/clear", s.handleAdminResultsClear)
	admin.HandleFunc("GET /admin/audit", s.handleAdminAudit)
	admin.HandleFunc("POST /admin/logout", s.handleLogout)

	mux.Handle("/admin/", s.requireAdmin(admin))
	mux.HandleFunc("/", s.handleNotFound)

	return s.securityHeaders(s.recoverer(s.accessLog(mux)))
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DB().PingContext(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "message": "接口不存在"})
}

func (s *Server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		s.handleAPINotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	data := render.NotFoundPage{
		Site:    s.renderer.Site(s.cfg),
		Title:   "页面不存在 · 思高小助手",
		Message: "抱歉，您访问的页面不存在。",
	}
	if err := s.renderer.Render(w, "notfound.html", data); err != nil {
		log.Printf("[error] render 404: %v", err)
		_, _ = w.Write([]byte("404 Not Found"))
	}
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) > 100 {
		q = string([]rune(q)[:100])
	}
	page := 1
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p > 1 {
		page = p
	}
	testament := strings.TrimSpace(r.URL.Query().Get("testament"))
	if testament != "旧约" && testament != "新约" {
		testament = ""
	}
	bookFilter := strings.TrimSpace(r.URL.Query().Get("book"))
	books, _ := s.st.Books(r.Context())
	bookOptions := make([]render.BookOption, 0, len(books))
	bookValid := ""
	for _, b := range books {
		if testament != "" && b.Testament != testament {
			continue
		}
		bookOptions = append(bookOptions, render.BookOption{Slug: b.Slug, Name: b.Name, Testament: b.Testament})
		if b.Slug == bookFilter {
			bookValid = b.Slug
		}
	}
	bookFilter = bookValid
	idx := s.currentIndex()
	var res search.Result
	if idx != nil {
		res = idx.SearchFiltered(q, page, 50, search.Filter{Testament: testament, BookSlug: bookFilter})
	} else {
		res = search.Result{Query: q, Page: 1, PerPage: 50}
	}
	data := render.SearchPage{
		Site:            s.renderer.Site(s.cfg),
		Title:           "搜索 · 思高小助手",
		Canonical:       s.cfg.SiteURL + "/search",
		Query:           q,
		BookOptions:     bookOptions,
		FilterTestament: testament,
		FilterBook:      bookFilter,
		Filtered:        testament != "" || bookFilter != "",
		Total:           res.Total,
		Page:            res.Page,
		PerPage:         res.PerPage,
		TotalPages:      res.TotalPages,
	}
	for _, b := range res.Books {
		data.Books = append(data.Books, render.SearchBookHit{
			ID: b.ID, Slug: b.Slug, Name: b.Name, Category: b.Category, Testament: b.Testament,
		})
	}
	for _, v := range res.Verses {
		hit := render.SearchVerseHit{
			BookID: v.BookID, BookSlug: v.BookSlug, BookName: v.BookName,
			Chapter: v.Chapter, VerseRef: v.VerseRef, LineIndex: v.LineIndex,
			Anchor: fmt.Sprintf("v-%d", v.LineIndex),
		}
		for _, p := range v.Parts {
			hit.Parts = append(hit.Parts, render.HighlightPart{Text: p.Text, Match: p.Match})
		}
		data.Verses = append(data.Verses, hit)
	}
	data.HasResults = len(data.Books) > 0 || len(data.Verses) > 0
	data.HasPrev = res.Page > 1
	data.HasNext = res.Page < res.TotalPages
	if data.HasPrev {
		data.PrevURL = searchURL(q, testament, bookFilter, res.Page-1)
	}
	if data.HasNext {
		data.NextURL = searchURL(q, testament, bookFilter, res.Page+1)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := s.renderer.Render(w, "search.html", data); err != nil {
		log.Printf("[error] render search: %v", err)
		http.Error(w, "页面渲染失败", http.StatusInternalServerError)
	}
}

func searchURL(q, testament, book string, page int) string {
	v := url.Values{}
	v.Set("q", q)
	if testament != "" {
		v.Set("testament", testament)
	}
	if book != "" {
		v.Set("book", book)
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	return "/search?" + v.Encode()
}

// --- AI endpoint ---

type aiRequest struct {
	BookID       int64  `json:"book_id"`
	Chapter      int    `json:"chapter"`
	FunctionType string `json:"function_type"`
	Lang         string `json:"lang"`
	Force        bool   `json:"force"`
	Stream       bool   `json:"stream"`
	Basis        string `json:"basis"`
}

// publicCitations keeps the citation metadata needed by API clients and drops
// the large upstream excerpt (cited_text) and internal document_index fields.
// Full citations remain stored in SQLite and visible in the admin detail page.
func publicCitations(in []model.Citation) []model.Citation {
	out := make([]model.Citation, 0, len(in))
	for _, c := range in {
		c.CitedText = ""
		c.DocumentIndex = nil
		out = append(out, c)
	}
	return out
}

func (s *Server) handleAIGenerate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var req aiRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "请求格式错误"})
		return
	}
	if req.BookID <= 0 || req.Chapter <= 0 || !validFunctionType(req.FunctionType) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "参数不完整或无效"})
		return
	}
	if req.Lang == "" {
		req.Lang = "zh"
	}
	if len(req.Lang) > 8 || !validLang(req.Lang) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "无效的语言参数"})
		return
	}
	req.Basis = strings.ToLower(strings.TrimSpace(req.Basis))
	if req.Basis != "" && req.Basis != "all" && req.Basis != "scripture" && req.Basis != "church" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "无效的回答依据"})
		return
	}

	ip := requestIP(r)
	if ok, retry, why := s.allowAI(ip, req.Force); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "message": why})
		return
	}

	sse := req.Stream || strings.Contains(r.Header.Get("Accept"), "text/event-stream")
	if !sse {
		res, err := s.aiSvc.GenerateWithBasis(r.Context(), req.BookID, req.Chapter, req.FunctionType, req.Lang, req.Force, req.Basis, nil)
		if err != nil {
			status, msg := aiErrorInfo(err)
			if r.Context().Err() != nil {
				return
			}
			writeJSON(w, status, map[string]any{"ok": false, "message": msg})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"id":        res.ID,
			"html":      res.ContentHTML,
			"content":   res.ContentMD,
			"citations": publicCitations(res.Citations),
			"cached":    res.Cached,
			"model":     res.Model,
		})
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	writeEvent := func(event string, payload any) bool {
		b, err := json.Marshal(payload)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b); err != nil {
			return false
		}
		if flusher != nil {
			flusher.Flush()
		}
		return true
	}
	if flusher != nil {
		flusher.Flush()
	}

	streamCtx, cancelStream := context.WithCancel(r.Context())
	defer cancelStream()
	var streamRaw strings.Builder
	var lastSnapshot time.Time
	lastSnapshotLen := 0
	emitSnapshot := func() {
		raw := streamRaw.String()
		if ai.UpstreamArtifactPending(raw) {
			return
		}
		cleaned := ai.StripUpstreamArtifacts(raw)
		if strings.TrimSpace(cleaned) == "" {
			return
		}
		if time.Since(lastSnapshot) < 200*time.Millisecond && len(raw)-lastSnapshotLen < 256 {
			return
		}
		html := ai.RenderAnswerHTML(cleaned, 0)
		if html == "" {
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(60 * time.Second))
		if !writeEvent("html", map[string]any{"html": html}) {
			cancelStream()
			return
		}
		lastSnapshot = time.Now()
		lastSnapshotLen = len(raw)
	}
	res, err := s.aiSvc.GenerateWithBasis(streamCtx, req.BookID, req.Chapter, req.FunctionType, req.Lang, req.Force, req.Basis, func(text string) {
		if text == "" {
			return
		}
		streamRaw.WriteString(text)
		emitSnapshot()
	})
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(30 * time.Second))
		_, msg := aiErrorInfo(err)
		writeEvent("error", map[string]any{"message": msg})
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(60 * time.Second))
	writeEvent("done", map[string]any{
		"ok":        true,
		"id":        res.ID,
		"html":      res.ContentHTML,
		"content":   res.ContentMD,
		"citations": publicCitations(res.Citations),
		"cached":    res.Cached,
		"model":     res.Model,
	})
}

func aiErrorInfo(err error) (int, string) {
	var se *ai.ServiceError
	if errors.As(err, &se) {
		msg := se.Message
		if msg == "" {
			msg = "AI 服务暂时不可用"
		}
		status := se.Status
		if status == 0 {
			status = http.StatusInternalServerError
		}
		return status, msg
	}
	if errors.Is(err, context.Canceled) {
		return 499, "请求已取消"
	}
	log.Printf("[error] ai: %v", err)
	return http.StatusInternalServerError, "AI 服务暂时不可用，请稍后再试"
}

func (s *Server) allowAI(ip string, force bool) (bool, int, string) {
	now := time.Now()
	s.limMu.Lock()
	defer s.limMu.Unlock()
	oneHour := now.Add(-time.Hour)
	tenMin := now.Add(-10 * time.Minute)
	gen := pruneTimes(s.ipGen[ip], oneHour)
	s.ipGen[ip] = gen
	if s.cfg.AIPerIPHour > 0 && len(gen) >= s.cfg.AIPerIPHour {
		retry := int(time.Until(gen[0].Add(time.Hour)).Seconds()) + 1
		if retry < 1 {
			retry = 1
		}
		return false, retry, "请求过于频繁，请稍后再试"
	}
	if force {
		fs := pruneTimes(s.ipForce[ip], tenMin)
		s.ipForce[ip] = fs
		if s.cfg.AIForcePerIP10Min > 0 && len(fs) >= s.cfg.AIForcePerIP10Min {
			retry := int(time.Until(fs[0].Add(10*time.Minute)).Seconds()) + 1
			if retry < 1 {
				retry = 1
			}
			return false, retry, "重新生成过于频繁，请稍后再试"
		}
		s.ipForce[ip] = append(fs, now)
	}
	s.ipGen[ip] = append(gen, now)
	if len(s.ipGen) > 10000 {
		for k, v := range s.ipGen {
			if len(v) == 0 || now.Sub(v[len(v)-1]) > 2*time.Hour {
				delete(s.ipGen, k)
				delete(s.ipForce, k)
			}
		}
	}
	return true, 0, ""
}

func pruneTimes(in []time.Time, after time.Time) []time.Time {
	i := 0
	for i < len(in) && in[i].Before(after) {
		i++
	}
	if i == 0 {
		return in
	}
	return append([]time.Time(nil), in[i:]...)
}

func validFunctionType(fn string) bool {
	if fn == "" || len(fn) > 32 {
		return false
	}
	for _, c := range fn {
		if !(c >= 'a' && c <= 'z') && !(c >= '0' && c <= '9') && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

func validLang(s string) bool {
	for _, c := range s {
		if !(c >= 'a' && c <= 'z') && !(c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return s != ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// --- middleware ---

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if strings.HasPrefix(r.URL.Path, "/admin") {
			h.Set("X-Robots-Tag", "noindex, nofollow")
		}
		h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		h.Set("Content-Security-Policy", s.renderer.Site(s.cfg).CSP)
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		status := sw.status
		if status == 0 {
			status = http.StatusOK
		}
		log.Printf("%s %s %d %s %s", r.Method, r.URL.Path, status, time.Since(start).Round(time.Millisecond), requestIP(r))
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[panic] %s %s: %v", r.Method, r.URL.Path, rec)
				if strings.HasPrefix(r.URL.Path, "/api/") {
					writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "message": "服务器内部错误"})
					return
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(http.StatusInternalServerError)
				data := render.ErrorPage{
					Site:    s.renderer.Site(s.cfg),
					Title:   "服务器错误 · 思高小助手",
					Message: "服务器暂时出了点问题，请稍后再试。",
				}
				if err := s.renderer.Render(w, "error.html", data); err != nil {
					_, _ = w.Write([]byte("500 Internal Server Error"))
				}
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.loggedIn(r) {
			http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}
