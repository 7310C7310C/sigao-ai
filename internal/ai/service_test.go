package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/internal/db"
	"github.com/7310C7310C/sigao-ai/internal/model"
	"github.com/7310C7310C/sigao-ai/internal/store"
)

// --- markdown tests ---

func TestRenderMarkdownSanitizesXSS(t *testing.T) {
	inputs := []string{
		`<script>alert(1)</script>`,
		`<img src="x" onerror="alert(1)">`,
		`[click](javascript:alert(1))`,
		`<a href="javascript:alert(1)" onclick="alert(1)">raw</a>`,
		`<div style="background:url(javascript:alert(1))">styled</div>`,
		`<sup class="ref" onclick="alert(1)">x</sup>`,
	}
	badTokens := []string{"<script", "onerror", "javascript:", "onclick", "<img", "style="}
	for _, in := range inputs {
		out := RenderMarkdown(in, 0)
		lowered := strings.ToLower(out)
		for _, bad := range badTokens {
			if strings.Contains(lowered, bad) {
				t.Errorf("RenderMarkdown(%q) = %q, must not contain %q", in, out, bad)
			}
		}
	}

	// Allowed markdown still renders and safe links survive sanitization.
	out := RenderMarkdown("**粗体** 与 `code` 与 [ok](https://example.com/a?b=1&c=2)", 0)
	if !strings.Contains(out, "<strong>粗体</strong>") {
		t.Errorf("expected strong tag, got %q", out)
	}
	if !strings.Contains(out, "<code>code</code>") {
		t.Errorf("expected code tag, got %q", out)
	}
	if !strings.Contains(out, `href="https://example.com/a?b=1&amp;c=2"`) {
		t.Errorf("expected safe link to survive, got %q", out)
	}

	// Raw markdown code containing a script tag is escaped as text.
	escaped := RenderMarkdown("`<script>alert(1)</script>`", 0)
	if strings.Contains(escaped, "<script") {
		t.Errorf("code span must escape script tag, got %q", escaped)
	}
	if !strings.Contains(escaped, "&lt;script&gt;") {
		t.Errorf("expected escaped script text, got %q", escaped)
	}
}

func TestRenderMarkdownCitationMarkers(t *testing.T) {
	out := RenderMarkdown("**粗体** [^1] 与 [^2] 与越界 [^3]。", 2)
	sup1 := `<sup class="ref"><a href="#cite-1" id="ref-1">[1]</a></sup>`
	sup2 := `<sup class="ref"><a href="#cite-2" id="ref-2">[2]</a></sup>`
	if !strings.Contains(out, sup1) {
		t.Errorf("missing citation 1 markup in %q", out)
	}
	if !strings.Contains(out, sup2) {
		t.Errorf("missing citation 2 markup in %q", out)
	}
	for _, bad := range []string{"[^1]", "[^2]", "[^3]", "cite-3", "ref-3"} {
		if strings.Contains(out, bad) {
			t.Errorf("marker %q should not remain in %q", bad, out)
		}
	}

	none := RenderMarkdown("文字 [^1] 结束", 0)
	if strings.Contains(none, "[^1]") || strings.Contains(none, "<sup") {
		t.Errorf("markers must be removed when citationCount is 0, got %q", none)
	}
	if !strings.Contains(none, "文字") || !strings.Contains(none, "结束") {
		t.Errorf("text around removed marker must remain, got %q", none)
	}
}

func TestStripFootnoteDefinitions(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "separator",
			in:   "正文内容\n\n---\n\n[^1] 文献一\n[^2] 文献二",
			want: "正文内容",
		},
		{
			name: "no separator",
			in:   "正文内容\n\n[^1] 文献一",
			want: "正文内容",
		},
		{
			name: "markdown footnote definitions with colon",
			in:   "正文。[^1] [^3]\n\n[^1]: [^2] [^4]  \n[^2]: [^6]  \n[^3]: [^1] [^4]",
			want: "正文。[^1] [^3]",
		},
		{
			name: "inline reference unchanged",
			in:   "正文 [^1] 仍在句中",
			want: "正文 [^1] 仍在句中",
		},
		{
			name: "no footnotes unchanged",
			in:   "  纯正文  ",
			want: "  纯正文  ",
		},
		{
			name: "multiple separators",
			in:   "A\n\n---\n\nB\n\n---\n\n[^1] 文献",
			want: "A\n\n---\n\nB",
		},
		{
			name: "marker without trailing whitespace",
			in:   "正文\n[^1]，不是定义",
			want: "正文\n[^1]，不是定义",
		},
		{
			name: "trailing whitespace trimmed",
			in:   "正文  \n[^1] 文献",
			want: "正文",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := StripFootnoteDefinitions(tc.in); got != tc.want {
				t.Errorf("StripFootnoteDefinitions(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestRenderCitationsHTML(t *testing.T) {
	if got := RenderCitationsHTML("", nil); got != "" {
		t.Errorf("empty citations should render empty string, got %q", got)
	}
	if got := RenderCitationsHTML("", []model.Citation{}); got != "" {
		t.Errorf("empty citations slice should render empty string, got %q", got)
	}

	// Year "0" is skipped.
	got := RenderCitationsHTML("", []model.Citation{{DocumentTitle: "T", DocumentYear: "0"}})
	want := `<section class="ai-refs"><h4>引用资料</h4><ol><li id="cite-1" value="1">T</li></ol></section>`
	if got != want {
		t.Errorf("simple citation = %q, want %q", got, want)
	}

	cites := []model.Citation{
		{
			DocumentTitle:     `<script>alert("x")</script>`,
			DocumentReference: "A & B",
			DocumentAuthor:    "<b>作者</b>",
			DocumentYear:      "0",
			SourceURL:         "javascript:alert(1)",
		},
		{
			DocumentTitle:     "文献二",
			DocumentReference: "参考二",
			DocumentAuthor:    "作者二",
			DocumentYear:      "2020",
			SourceURL:         "https://example.com/doc?x=1&y=2",
		},
		{
			DocumentTitle: "无安全链接",
			SourceURL:     "ftp://example.com/file",
		},
	}
	out := RenderCitationsHTML("", cites)
	if !strings.Contains(out, `<section class="ai-refs"><h4>引用资料</h4><ol>`) {
		t.Errorf("missing section prefix in %q", out)
	}
	for i := 1; i <= 3; i++ {
		if !strings.Contains(out, fmt.Sprintf(`id="cite-%d"`, i)) {
			t.Errorf("missing cite-%d in %q", i, out)
		}
	}
	if strings.Contains(out, "<script>") {
		t.Errorf("title must be escaped, got %q", out)
	}
	if !strings.Contains(out, "&lt;script&gt;") {
		t.Errorf("expected escaped title in %q", out)
	}
	if !strings.Contains(out, "A &amp; B") {
		t.Errorf("expected escaped reference in %q", out)
	}
	if !strings.Contains(out, "&lt;b&gt;作者&lt;/b&gt;") {
		t.Errorf("expected escaped author in %q", out)
	}
	if strings.Contains(strings.ToLower(out), "javascript:") {
		t.Errorf("javascript URL must not appear in %q", out)
	}
	if strings.Contains(out, "ftp://") {
		t.Errorf("non-http scheme must not appear in %q", out)
	}
	link := `<a href="https://example.com/doc?x=1&amp;y=2" target="_blank" rel="noopener noreferrer">原文链接</a>`
	if !strings.Contains(out, link) {
		t.Errorf("expected safe source link %q in %q", link, out)
	}
	if strings.Count(out, "原文链接") != 1 {
		t.Errorf("expected exactly one source link, got %d in %q", strings.Count(out, "原文链接"), out)
	}
	if !strings.Contains(out, "2020") {
		t.Errorf("expected year 2020 in %q", out)
	}
}

func TestRenderCitationsHTMLCitedFirstAndFolded(t *testing.T) {
	cites := []model.Citation{
		{DocumentTitle: "一"},
		{DocumentTitle: "二"},
		{DocumentTitle: "三"},
		{DocumentTitle: "四"},
	}
	md := "正文引用一和三。[^1] [^3]"

	got := RenderCitationsHTML(md, cites)
	if !strings.Contains(got, `<section class="ai-refs"><h4>引用资料</h4><ol>`) {
		t.Fatalf("missing main citation list: %q", got)
	}
	main := got[:strings.Index(got, `<details`)]
	if !strings.Contains(main, `id="cite-1" value="1"`) || !strings.Contains(main, `id="cite-3" value="3"`) {
		t.Errorf("cited items missing from main list: %q", main)
	}
	if strings.Contains(main, `id="cite-2"`) || strings.Contains(main, `id="cite-4"`) {
		t.Errorf("uncited items should not be in main list: %q", main)
	}
	if !strings.Contains(got, `<details class="ai-refs-more"><summary>更多检索资料（2）</summary><ol>`) {
		t.Errorf("missing folded extra sources block: %q", got)
	}
	extra := got[strings.Index(got, `<details`):]
	if !strings.Contains(extra, `id="cite-2" value="2"`) || !strings.Contains(extra, `id="cite-4" value="4"`) {
		t.Errorf("uncited items missing from folded block: %q", extra)
	}
	if strings.Contains(extra, `id="cite-1"`) || strings.Contains(extra, `id="cite-3"`) {
		t.Errorf("cited items duplicated in folded block: %q", extra)
	}
}

func TestRenderCitationsHTMLNoFoldingWhenAllCitedOrNoMarkers(t *testing.T) {
	cites := []model.Citation{{DocumentTitle: "一"}, {DocumentTitle: "二"}}

	// All citations cited -> no details block.
	all := RenderCitationsHTML("正文 [^1] [^2]", cites)
	if strings.Contains(all, "<details") {
		t.Errorf("all cited should not render details: %q", all)
	}
	if !strings.Contains(all, `id="cite-1"`) || !strings.Contains(all, `id="cite-2"`) {
		t.Errorf("all cited items missing: %q", all)
	}

	// No valid marker -> legacy full list, no details.
	for _, md := range []string{"", "正文 [^0] [^3] [^x]", "正文没有标记"} {
		out := RenderCitationsHTML(md, cites)
		if strings.Contains(out, "<details") || strings.Contains(out, "更多检索资料") {
			t.Errorf("no valid markers should not fold for %q: %q", md, out)
		}
		if !strings.Contains(out, `id="cite-1"`) || !strings.Contains(out, `id="cite-2"`) {
			t.Errorf("fallback missing items for %q: %q", md, out)
		}
	}
}

// --- prompt/hash helper tests ---

func TestHashAndPromptHelpers(t *testing.T) {
	validFns := []string{"summary", "history", "saints", "prayer", "custom_fn-1", "a", strings.Repeat("x", 32)}
	for _, fn := range validFns {
		if !validFunctionType(fn) {
			t.Errorf("validFunctionType(%q) = false, want true", fn)
		}
	}
	invalidFns := []string{"", "Summary", "bad fn", "bad/slash", "中文", strings.Repeat("x", 33), "a.b"}
	for _, fn := range invalidFns {
		if validFunctionType(fn) {
			t.Errorf("validFunctionType(%q) = true, want false", fn)
		}
	}

	verses := []model.Verse{
		{VerseRef: "1", Text: "起初"},
		{VerseRef: "", Text: "注释行"},
		{VerseRef: "2", Text: "大地"},
	}
	if got, want := buildVersesText(verses), "1 起初\n注释行\n2 大地"; got != want {
		t.Errorf("buildVersesText = %q, want %q", got, want)
	}

	tmpl := "书卷 {book}，共 {chapter_num} 章，位置 {chapter}：\n{verses}\n再提 {book}/{chapter_num}"
	gotPrompt := renderPromptTemplate(tmpl, "1 起初", "创世纪", 1)
	wantPrompt := "书卷 创世纪，共 1 章，位置 创世纪 第 1 章：\n1 起初\n再提 创世纪/1"
	if gotPrompt != wantPrompt {
		t.Errorf("renderPromptTemplate = %q, want %q", gotPrompt, wantPrompt)
	}

	h1 := computeInputHash("a")
	h2 := computeInputHash("a")
	h3 := computeInputHash("b")
	if len(h1) != 64 || h1 != h2 || h1 == h3 {
		t.Errorf("unexpected input hashes: %q %q %q", h1, h2, h3)
	}

	base := computePromptHash("m", 1.2, 0.95, "sys", "fn")
	if len(base) != 64 {
		t.Errorf("prompt hash length = %d, want 64", len(base))
	}
	variants := []string{
		computePromptHash("m2", 1.2, 0.95, "sys", "fn"),
		computePromptHash("m", 1.3, 0.95, "sys", "fn"),
		computePromptHash("m", 1.2, 0.9, "sys", "fn"),
		computePromptHash("m", 1.2, 0.95, "sys2", "fn"),
		computePromptHash("m", 1.2, 0.95, "sys", "fn2"),
	}
	for _, v := range variants {
		if v == base {
			t.Errorf("prompt hash did not change for variant %q", v)
		}
	}
	if computePromptHash("m", 1.2, 0.95, "sys", "fn") != base {
		t.Errorf("prompt hash is not deterministic")
	}

	if got := modelName(&config.Config{}); got != "magisterium-1" {
		t.Errorf("default model = %q, want magisterium-1", got)
	}
	if got := modelName(&config.Config{MagisteriumModel: "custom"}); got != "custom" {
		t.Errorf("configured model = %q, want custom", got)
	}
}

// --- upstream client tests ---

func testConfig(upstreamURL string, stream bool) *config.Config {
	return &config.Config{
		MagisteriumKey:    "test-secret-key",
		MagisteriumURL:    upstreamURL,
		MagisteriumModel:  "test-model",
		MagisteriumStream: stream,
		Temperature:       1.2,
		TopP:              0.95,
		AIDailyMax:        100,
		AIMaxConcurrency:  2,
	}
}

func asServiceError(t *testing.T, err error) *ServiceError {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	var se *ServiceError
	if !errors.As(err, &se) {
		t.Fatalf("expected *ServiceError, got %T (%v)", err, err)
	}
	return se
}

func TestUpstreamClientNonStream(t *testing.T) {
	type captured struct {
		method string
		auth   string
		ct     string
		body   map[string]any
	}
	reqCh := make(chan captured, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		reqCh <- captured{
			method: r.Method,
			auth:   r.Header.Get("Authorization"),
			ct:     r.Header.Get("Content-Type"),
			body:   body,
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"Hello **world**"}}],"citations":[{"document_title":"Doc","source_url":"https://example.com/doc"}],"usage":{"total_tokens":42}}`)
	}))
	defer srv.Close()

	c := newUpstreamClient(testConfig(srv.URL, false))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var deltas []string
	res, err := c.chat(ctx, []chatMessage{{Role: "user", Content: "hi"}}, func(s string) {
		deltas = append(deltas, s)
	})
	if err != nil {
		t.Fatalf("chat failed: %v", err)
	}

	req := <-reqCh
	if req.method != http.MethodPost {
		t.Errorf("method = %q, want POST", req.method)
	}
	if req.auth != "Bearer test-secret-key" {
		t.Errorf("Authorization = %q", req.auth)
	}
	if req.ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", req.ct)
	}
	if req.body["model"] != "test-model" {
		t.Errorf("model = %v, want test-model", req.body["model"])
	}
	if req.body["stream"] != false {
		t.Errorf("stream = %v, want false", req.body["stream"])
	}
	if req.body["return_related_questions"] != false {
		t.Errorf("return_related_questions = %v, want false", req.body["return_related_questions"])
	}
	if temp, ok := req.body["temperature"].(float64); !ok || math.Abs(temp-1.2) > 1e-9 {
		t.Errorf("temperature = %v, want 1.2", req.body["temperature"])
	}
	if topP, ok := req.body["top_p"].(float64); !ok || math.Abs(topP-0.95) > 1e-9 {
		t.Errorf("top_p = %v, want 0.95", req.body["top_p"])
	}
	msgs, ok := req.body["messages"].([]any)
	if !ok || len(msgs) != 1 {
		t.Fatalf("messages = %#v, want 1 message", req.body["messages"])
	}

	if res.Content != "Hello **world**" {
		t.Errorf("content = %q", res.Content)
	}
	if len(res.Citations) != 1 || res.Citations[0].DocumentTitle != "Doc" || res.Citations[0].SourceURL != "https://example.com/doc" {
		t.Errorf("citations = %#v", res.Citations)
	}
	if res.TokensUsed != 42 {
		t.Errorf("tokens = %d, want 42", res.TokensUsed)
	}
	if len(deltas) != 1 || deltas[0] != "Hello **world**" {
		t.Errorf("deltas = %#v", deltas)
	}

	var apiReq map[string]any
	if err := json.Unmarshal([]byte(res.APIRequestJSON), &apiReq); err != nil {
		t.Errorf("APIRequestJSON invalid: %v", err)
	}
	if apiReq["model"] != "test-model" {
		t.Errorf("APIRequestJSON model = %v", apiReq["model"])
	}
	if strings.Contains(res.APIRequestJSON, "test-secret-key") {
		t.Errorf("APIRequestJSON must not contain api key")
	}
	var apiResp map[string]any
	if err := json.Unmarshal([]byte(res.APIResponseJSON), &apiResp); err != nil {
		t.Errorf("APIResponseJSON invalid: %v", err)
	}
	if !strings.Contains(res.APIResponseJSON, "Doc") {
		t.Errorf("APIResponseJSON missing citation: %s", res.APIResponseJSON)
	}
}

func TestUpstreamClientSSE(t *testing.T) {
	reqCh := make(chan map[string]any, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		reqCh <- body
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		flusher, _ := w.(http.Flusher)
		emit := func(line string) {
			_, _ = io.WriteString(w, line)
			if flusher != nil {
				flusher.Flush()
			}
		}
		emit(": ping\n\n")
		emit("event: message\n")
		emit(`data: {"choices":[{"delta":{"role":"assistant"}}]}` + "\n\n")
		emit(`data: {"choices":[{"delta":{"content":"Hello "}}]}` + "\n\n")
		emit("data: not-json-heartbeat\n\n")
		emit(`data: {"choices":[{"delta":{"content":"world"}}],"citations":[{"document_title":"First"}]}` + "\n\n")
		emit(`data: {"choices":[{"message":{"content":"!"}}],"citations":[{"document_title":"Second"}],"usage":{"total_tokens":17}}` + "\n\n")
		emit("data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := newUpstreamClient(testConfig(srv.URL, true))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var deltas []string
	res, err := c.chat(ctx, []chatMessage{{Role: "user", Content: "hi"}}, func(s string) {
		deltas = append(deltas, s)
	})
	if err != nil {
		t.Fatalf("chat failed: %v", err)
	}
	body := <-reqCh
	if body["stream"] != true {
		t.Errorf("request stream = %v, want true", body["stream"])
	}
	if res.Content != "Hello world!" {
		t.Errorf("content = %q, want %q", res.Content, "Hello world!")
	}
	wantDeltas := []string{"Hello ", "world", "!"}
	if len(deltas) != len(wantDeltas) {
		t.Fatalf("deltas = %#v, want %#v", deltas, wantDeltas)
	}
	for i := range wantDeltas {
		if deltas[i] != wantDeltas[i] {
			t.Errorf("delta[%d] = %q, want %q", i, deltas[i], wantDeltas[i])
		}
	}
	if len(res.Citations) != 1 || res.Citations[0].DocumentTitle != "Second" {
		t.Errorf("citations = %#v, want latest chunk citations", res.Citations)
	}
	if res.TokensUsed != 17 {
		t.Errorf("tokens = %d, want 17", res.TokensUsed)
	}

	var stored struct {
		Model     string            `json:"model"`
		Stream    bool              `json:"stream"`
		Chunks    []json.RawMessage `json:"chunks"`
		Citations []model.Citation  `json:"citations"`
		Content   string            `json:"content"`
	}
	if err := json.Unmarshal([]byte(res.APIResponseJSON), &stored); err != nil {
		t.Fatalf("APIResponseJSON invalid: %v", err)
	}
	if !stored.Stream || stored.Model != "test-model" {
		t.Errorf("stored stream/model = %v/%q", stored.Stream, stored.Model)
	}
	if len(stored.Chunks) != 4 {
		t.Errorf("stored chunks = %d, want 4", len(stored.Chunks))
	}
	if stored.Content != "Hello world!" {
		t.Errorf("stored content = %q", stored.Content)
	}
	if len(stored.Citations) != 1 || stored.Citations[0].DocumentTitle != "Second" {
		t.Errorf("stored citations = %#v", stored.Citations)
	}
}

func TestUpstreamClientStreamFlagWithJSONResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"fallback"}}],"usage":{"total_tokens":3}}`)
	}))
	defer srv.Close()

	c := newUpstreamClient(testConfig(srv.URL, true))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var deltas []string
	res, err := c.chat(ctx, []chatMessage{{Role: "user", Content: "hi"}}, func(s string) { deltas = append(deltas, s) })
	if err != nil {
		t.Fatalf("chat failed: %v", err)
	}
	if res.Content != "fallback" || res.TokensUsed != 3 {
		t.Errorf("result = %+v", res)
	}
	if len(deltas) != 1 || deltas[0] != "fallback" {
		t.Errorf("deltas = %#v", deltas)
	}
}

func TestUpstreamClientErrors(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	t.Run("http 429", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":"secret body"}`)
		}))
		defer srv.Close()
		c := newUpstreamClient(testConfig(srv.URL, false))
		_, err := c.chat(ctx, []chatMessage{{Role: "user", Content: "hi"}}, nil)
		se := asServiceError(t, err)
		if se.Status != 429 || se.Message != "请求过于频繁，请稍后再试" {
			t.Errorf("got status=%d message=%q", se.Status, se.Message)
		}
		if strings.Contains(err.Error(), "secret body") || strings.Contains(err.Error(), "test-secret-key") {
			t.Errorf("error leaked body or key: %v", err)
		}
	})

	t.Run("http 401", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"nope"}`)
		}))
		defer srv.Close()
		c := newUpstreamClient(testConfig(srv.URL, false))
		_, err := c.chat(ctx, []chatMessage{{Role: "user", Content: "hi"}}, nil)
		se := asServiceError(t, err)
		if se.Status != 502 || se.Message != "AI 服务认证失败，请联系管理员" {
			t.Errorf("got status=%d message=%q", se.Status, se.Message)
		}
	})

	t.Run("http 500", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":"boom"}`)
		}))
		defer srv.Close()
		c := newUpstreamClient(testConfig(srv.URL, false))
		_, err := c.chat(ctx, []chatMessage{{Role: "user", Content: "hi"}}, nil)
		se := asServiceError(t, err)
		if se.Status != 502 || !strings.Contains(se.Message, "HTTP 500") {
			t.Errorf("got status=%d message=%q", se.Status, se.Message)
		}
	})

	t.Run("json error field", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"error":{"message":"quota exceeded"}}`)
		}))
		defer srv.Close()
		c := newUpstreamClient(testConfig(srv.URL, false))
		_, err := c.chat(ctx, []chatMessage{{Role: "user", Content: "hi"}}, nil)
		se := asServiceError(t, err)
		if se.Status != 502 {
			t.Errorf("status = %d, want 502", se.Status)
		}
		if strings.Contains(se.Message, "quota") {
			t.Errorf("user-facing message must not include raw upstream error: %q", se.Message)
		}
		if !strings.Contains(err.Error(), "quota exceeded") {
			t.Errorf("internal error should retain detail: %v", err)
		}
	})

	t.Run("empty content", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"choices":[{"message":{"content":""}}]}`)
		}))
		defer srv.Close()
		c := newUpstreamClient(testConfig(srv.URL, false))
		_, err := c.chat(ctx, []chatMessage{{Role: "user", Content: "hi"}}, nil)
		se := asServiceError(t, err)
		if se.Status != 502 || !strings.Contains(se.Message, "空响应") {
			t.Errorf("got status=%d message=%q", se.Status, se.Message)
		}
	})

	t.Run("empty stream", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		}))
		defer srv.Close()
		c := newUpstreamClient(testConfig(srv.URL, true))
		_, err := c.chat(ctx, []chatMessage{{Role: "user", Content: "hi"}}, nil)
		se := asServiceError(t, err)
		if se.Status != 502 || !strings.Contains(se.Message, "空响应") {
			t.Errorf("got status=%d message=%q", se.Status, se.Message)
		}
	})

	t.Run("missing api key", func(t *testing.T) {
		cfg := testConfig("http://127.0.0.1:1/never", false)
		cfg.MagisteriumKey = ""
		c := newUpstreamClient(cfg)
		_, err := c.chat(ctx, []chatMessage{{Role: "user", Content: "hi"}}, nil)
		se := asServiceError(t, err)
		if se.Status != 503 || se.Message != "AI 服务未配置" {
			t.Errorf("got status=%d message=%q", se.Status, se.Message)
		}
	})

	t.Run("invalid url scheme", func(t *testing.T) {
		cfg := testConfig("ftp://example.com/api", false)
		c := newUpstreamClient(cfg)
		_, err := c.chat(ctx, []chatMessage{{Role: "user", Content: "hi"}}, nil)
		se := asServiceError(t, err)
		if se.Status != 500 {
			t.Errorf("status = %d, want 500", se.Status)
		}
	})
}

func TestUpstreamClientContextCanceled(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer srv.Close()
	defer close(release)

	c := newUpstreamClient(testConfig(srv.URL, true))
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		_, err := c.chat(ctx, []chatMessage{{Role: "user", Content: "hi"}}, nil)
		errCh <- err
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("upstream request did not start")
	}
	cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %T %v", err, err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("chat did not return after cancellation")
	}
}

// --- service tests ---

func setupTestStore(t *testing.T) (*store.Store, int64) {
	t.Helper()
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, sqlDB); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	res, err := sqlDB.ExecContext(ctx,
		`INSERT INTO books (slug, code, name, testament, category, order_index, chapter_count) VALUES ('genesis', 'Gn', '创世纪', '旧约', '律法书', 1, 50)`)
	if err != nil {
		t.Fatalf("insert book: %v", err)
	}
	bookID, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("book id: %v", err)
	}
	res, err = sqlDB.ExecContext(ctx,
		`INSERT INTO translations (code, name, lang) VALUES ('sigao', '思高圣经', 'zh')`)
	if err != nil {
		t.Fatalf("insert translation: %v", err)
	}
	transID, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("translation id: %v", err)
	}
	_, err = sqlDB.ExecContext(ctx,
		`INSERT INTO verses (translation_id, book_id, chapter, verse_ref, line_index, type, text) VALUES
		 (?, ?, 1, '1', 0, 'verse', '起初，天主创造天地。'),
		 (?, ?, 1, '2', 1, 'verse', '大地还是混沌空虚。')`,
		transID, bookID, transID, bookID)
	if err != nil {
		t.Fatalf("insert verses: %v", err)
	}
	return store.New(sqlDB), bookID
}

func expectServiceError(t *testing.T, err error, wantStatus int, wantMsgPart string) {
	t.Helper()
	se := asServiceError(t, err)
	if se.Status != wantStatus {
		t.Errorf("status = %d, want %d (message=%q", se.Status, wantStatus, se.Message)
	}
	if wantMsgPart != "" && !strings.Contains(se.Message, wantMsgPart) {
		t.Errorf("message = %q, want substring %q", se.Message, wantMsgPart)
	}
}

func TestServiceValidation(t *testing.T) {
	st, bookID := setupTestStore(t)
	cfg := testConfig("http://127.0.0.1:1/unused", false)
	svc := NewService(cfg, st)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := svc.Generate(ctx, bookID, 1, "Bad!", "zh", false, nil)
	expectServiceError(t, err, 400, "无效")

	_, err = svc.Generate(ctx, bookID, 1, "missing", "zh", false, nil)
	expectServiceError(t, err, 400, "暂未开放")

	_, err = svc.Generate(ctx, 99999, 1, "summary", "zh", false, nil)
	expectServiceError(t, err, 404, "未找到该章节的经文")

	_, err = svc.Generate(ctx, bookID, 99, "summary", "zh", false, nil)
	expectServiceError(t, err, 404, "未找到该章节的经文")

	_, err = svc.Generate(ctx, bookID, 1, "summary", "en", false, nil)
	expectServiceError(t, err, 400, "暂未开放")

	fp, err := st.FunctionPrompt(ctx, "summary", "zh")
	if err != nil {
		t.Fatalf("load summary prompt: %v", err)
	}
	if err := st.UpdatePrompt(ctx, fp.ID, fp.Name, fp.Template, false); err != nil {
		t.Fatalf("disable summary prompt: %v", err)
	}
	_, err = svc.Generate(ctx, bookID, 1, "summary", "zh", false, nil)
	expectServiceError(t, err, 400, "暂未开放")
}

func TestServiceCacheForcePromptChangeAndUsage(t *testing.T) {
	st, bookID := setupTestStore(t)
	var calls int32
	var fail int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if atomic.LoadInt32(&fail) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":"boom"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":"答案 [^1] 说明\n\n---\n\n[^1] 脚注定义"}}],"citations":[{"document_title":"文献一","document_year":"2020","source_url":"https://example.com/a"}],"usage":{"total_tokens":%d}}`, 10+int(n))
	}))
	defer srv.Close()

	svc := NewService(testConfig(srv.URL, false), st)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var firstDeltas int
	res1, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, func(string) { firstDeltas++ })
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	if res1.Cached {
		t.Errorf("first result should not be cached")
	}
	if res1.ID <= 0 {
		t.Errorf("expected saved row id, got %d", res1.ID)
	}
	if res1.ContentMD != "答案 [^1] 说明" {
		t.Errorf("ContentMD = %q", res1.ContentMD)
	}
	if !strings.Contains(res1.ContentHTML, `<sup class="ref"><a href="#cite-1" id="ref-1">[1]</a></sup>`) {
		t.Errorf("ContentHTML missing citation link: %q", res1.ContentHTML)
	}
	if !strings.Contains(res1.ContentHTML, `<section class="ai-refs">`) || !strings.Contains(res1.ContentHTML, "文献一") {
		t.Errorf("ContentHTML missing citations section: %q", res1.ContentHTML)
	}
	if strings.Contains(res1.ContentHTML, "脚注定义") {
		t.Errorf("footnote definition should be stripped: %q", res1.ContentHTML)
	}
	if len(res1.Citations) != 1 || res1.Citations[0].DocumentTitle != "文献一" {
		t.Errorf("citations = %#v", res1.Citations)
	}
	if res1.TokensUsed != 11 || res1.Model != "test-model" {
		t.Errorf("tokens/model = %d/%q", res1.TokensUsed, res1.Model)
	}
	if len(res1.InputHash) != 64 || len(res1.PromptHash) != 64 {
		t.Errorf("hashes: input=%q prompt=%q", res1.InputHash, res1.PromptHash)
	}
	if firstDeltas != 1 {
		t.Errorf("non-stream onDelta call count = %d, want 1", firstDeltas)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("upstream calls = %d, want 1", got)
	}

	row, err := st.AIResponseByID(ctx, res1.ID)
	if err != nil {
		t.Fatalf("load saved row: %v", err)
	}
	if row.ContentMD != res1.ContentMD {
		t.Errorf("saved ContentMD = %q", row.ContentMD)
	}
	if !strings.Contains(row.APIRequestJSON, `"model":"test-model"`) || !strings.Contains(row.APIRequestJSON, `"stream":false`) {
		t.Errorf("saved APIRequestJSON unexpected: %s", row.APIRequestJSON)
	}
	if strings.Contains(row.APIRequestJSON, "test-secret-key") {
		t.Errorf("saved request leaked api key")
	}
	if !strings.Contains(row.APIResponseJSON, "文献一") {
		t.Errorf("saved APIResponseJSON unexpected: %s", row.APIResponseJSON)
	}

	// Cache hit: no upstream call and no onDelta callback.
	secondDeltas := 0
	res2, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, func(string) { secondDeltas++ })
	if err != nil {
		t.Fatalf("cached generate: %v", err)
	}
	if !res2.Cached || res2.ID != res1.ID || res2.ContentHTML != res1.ContentHTML {
		t.Errorf("cache hit mismatch: cached=%v id=%d", res2.Cached, res2.ID)
	}
	if secondDeltas != 0 {
		t.Errorf("cache hit must not call onDelta, got %d", secondDeltas)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("upstream calls after cache hit = %d, want 1", got)
	}

	// Changing the prompt template changes promptHash and misses the cache.
	fp, err := st.FunctionPrompt(ctx, "summary", "zh")
	if err != nil {
		t.Fatalf("load function prompt: %v", err)
	}
	if err := st.UpdatePrompt(ctx, fp.ID, fp.Name, fp.Template+"\n请更简洁。", true); err != nil {
		t.Fatalf("update prompt: %v", err)
	}
	res3, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, nil)
	if err != nil {
		t.Fatalf("generate after prompt change: %v", err)
	}
	if res3.Cached {
		t.Errorf("prompt change should miss cache")
	}
	if res3.PromptHash == res1.PromptHash {
		t.Errorf("promptHash did not change after template update")
	}
	if res3.ID == res1.ID {
		t.Errorf("expected new row id after prompt change")
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Errorf("upstream calls after prompt change = %d, want 2", got)
	}
	if _, err := st.AIResponseByID(ctx, res1.ID); err != nil {
		t.Errorf("old cached row should still exist: %v", err)
	}

	// Failed force regeneration must not destroy the previous cache row.
	atomic.StoreInt32(&fail, 1)
	_, err = svc.Generate(ctx, bookID, 1, "summary", "zh", true, nil)
	expectServiceError(t, err, 502, "HTTP 500")
	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Errorf("upstream calls after failed force = %d, want 3", got)
	}
	atomic.StoreInt32(&fail, 0)

	resAfterFail, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, nil)
	if err != nil {
		t.Fatalf("cache lookup after failed force: %v", err)
	}
	if !resAfterFail.Cached || resAfterFail.ID != res3.ID {
		t.Errorf("previous cache should survive failed force: cached=%v id=%d want %d", resAfterFail.Cached, resAfterFail.ID, res3.ID)
	}
	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Errorf("upstream calls after cache hit = %d, want 3", got)
	}

	// Successful force regeneration inserts a new row and keeps the old ones.
	res4, err := svc.Generate(ctx, bookID, 1, "summary", "zh", true, nil)
	if err != nil {
		t.Fatalf("force generate: %v", err)
	}
	if res4.Cached || res4.ID == res3.ID || res4.ID <= 0 {
		t.Errorf("force result unexpected: cached=%v id=%d", res4.Cached, res4.ID)
	}
	if got := atomic.LoadInt32(&calls); got != 4 {
		t.Errorf("upstream calls after force = %d, want 4", got)
	}
	_, total, err := st.ListAIResponses(ctx, "summary", "", 1, 10)
	if err != nil {
		t.Fatalf("list responses: %v", err)
	}
	if total != 3 {
		t.Errorf("stored rows = %d, want 3", total)
	}

	usage, err := st.TodayUsage(ctx)
	if err != nil {
		t.Fatalf("today usage: %v", err)
	}
	if usage.Calls != 3 || usage.Tokens <= 0 {
		t.Errorf("usage = %+v, want 3 calls and positive tokens", usage)
	}
}

func TestServiceSingleflight(t *testing.T) {
	st, bookID := setupTestStore(t)
	var calls int32
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		once.Do(func() { close(started) })
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"共享答案"}}],"citations":[{"document_title":"共享文献"}],"usage":{"total_tokens":9}}`)
	}))
	defer srv.Close()

	svc := NewService(testConfig(srv.URL, false), st)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	type outcome struct {
		res *Result
		err error
	}
	out1 := make(chan outcome, 1)
	go func() {
		r, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, nil)
		out1 <- outcome{r, err}
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("upstream call did not start")
	}

	out2 := make(chan outcome, 1)
	go func() {
		r, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, nil)
		out2 <- outcome{r, err}
	}()

	// Give the second request time to finish its cache miss and join the
	// inflight call before the first one completes.
	time.Sleep(150 * time.Millisecond)
	close(release)

	var o1, o2 outcome
	select {
	case o1 = <-out1:
	case <-time.After(5 * time.Second):
		t.Fatal("first request did not finish")
	}
	select {
	case o2 = <-out2:
	case <-time.After(5 * time.Second):
		t.Fatal("second request did not finish")
	}
	if o1.err != nil || o2.err != nil {
		t.Fatalf("errors: first=%v second=%v", o1.err, o2.err)
	}
	if o1.res == o2.res {
		t.Errorf("callers should receive separate Result copies")
	}
	if o1.res.Cached || o2.res.Cached {
		t.Errorf("shared fresh results should not be marked cached: %v/%v", o1.res.Cached, o2.res.Cached)
	}
	if o1.res.ContentMD != "共享答案" || o2.res.ContentMD != "共享答案" {
		t.Errorf("content mismatch: %q / %q", o1.res.ContentMD, o2.res.ContentMD)
	}
	if o1.res.ID != o2.res.ID || o1.res.ID <= 0 {
		t.Errorf("expected same saved row id, got %d and %d", o1.res.ID, o2.res.ID)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("upstream calls = %d, want 1 (singleflight)", got)
	}
	if len(o1.res.Citations) != 1 || len(o2.res.Citations) != 1 {
		t.Fatalf("citations missing: %#v / %#v", o1.res.Citations, o2.res.Citations)
	}
	o1.res.Citations[0].DocumentTitle = "changed"
	if o2.res.Citations[0].DocumentTitle != "共享文献" {
		t.Errorf("Result copies share citations slice")
	}
}

func TestServiceDailyLimit(t *testing.T) {
	st, bookID := setupTestStore(t)
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"限量答案"}}],"usage":{"total_tokens":7}}`)
	}))
	defer srv.Close()

	cfg := testConfig(srv.URL, false)
	cfg.AIDailyMax = 1
	svc := NewService(cfg, st)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	res, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, nil)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	if res.Cached {
		t.Errorf("first result should not be cached")
	}
	usage, err := st.TodayUsage(ctx)
	if err != nil {
		t.Fatalf("today usage: %v", err)
	}
	if usage.Calls != 1 || usage.Tokens != 7 {
		t.Errorf("usage = %+v, want calls=1 tokens=7", usage)
	}

	// Cache hits are allowed even after the daily limit is reached.
	resCached, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, nil)
	if err != nil {
		t.Fatalf("cached generate at limit: %v", err)
	}
	if !resCached.Cached || resCached.ID != res.ID {
		t.Errorf("expected cache hit at limit, got cached=%v id=%d", resCached.Cached, resCached.ID)
	}

	// A forced regeneration is a new upstream call and hits the limit.
	_, err = svc.Generate(ctx, bookID, 1, "summary", "zh", true, nil)
	expectServiceError(t, err, 429, "上限")
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("upstream calls = %d, want 1", got)
	}
}

func TestServiceStreaming(t *testing.T) {
	st, bookID := setupTestStore(t)
	streamReqCh := make(chan any, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		streamReqCh <- body["stream"]
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		flusher, _ := w.(http.Flusher)
		emit := func(v any) {
			b, _ := json.Marshal(v)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			if flusher != nil {
				flusher.Flush()
			}
		}
		emit(map[string]any{
			"choices": []map[string]any{{"delta": map[string]any{"content": "流式 [^1]"}}},
		})
		emit(map[string]any{
			"choices":   []map[string]any{{"delta": map[string]any{"content": "\n\n---\n\n[^1] 脚注"}}},
			"citations": []model.Citation{{DocumentTitle: "流式文献", SourceURL: "https://example.com/s"}},
			"usage":     map[string]any{"total_tokens": 23},
		})
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	svc := NewService(testConfig(srv.URL, true), st)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var deltas []string
	res, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, func(s string) {
		deltas = append(deltas, s)
	})
	if err != nil {
		t.Fatalf("stream generate: %v", err)
	}
	if stream := <-streamReqCh; stream != true {
		t.Errorf("upstream request stream = %v, want true", stream)
	}
	if got, want := strings.Join(deltas, ""), "流式 [^1]\n\n---\n\n[^1] 脚注"; got != want {
		t.Errorf("deltas joined = %q, want %q", got, want)
	}
	if res.ContentMD != "流式 [^1]" {
		t.Errorf("ContentMD = %q", res.ContentMD)
	}
	if !strings.Contains(res.ContentHTML, `href="#cite-1"`) || !strings.Contains(res.ContentHTML, "流式文献") {
		t.Errorf("ContentHTML missing citation: %q", res.ContentHTML)
	}
	if res.TokensUsed != 23 {
		t.Errorf("tokens = %d, want 23", res.TokensUsed)
	}
	if res.ID <= 0 {
		t.Errorf("expected saved row id, got %d", res.ID)
	}
	row, err := st.AIResponseByID(ctx, res.ID)
	if err != nil {
		t.Fatalf("load saved row: %v", err)
	}
	var stored struct {
		Stream  bool              `json:"stream"`
		Chunks  []json.RawMessage `json:"chunks"`
		Content string            `json:"content"`
	}
	if err := json.Unmarshal([]byte(row.APIResponseJSON), &stored); err != nil {
		t.Fatalf("stored stream API response invalid: %v", err)
	}
	if !stored.Stream || len(stored.Chunks) != 2 || stored.Content != "流式 [^1]\n\n---\n\n[^1] 脚注" {
		t.Errorf("stored stream response = %+v", stored)
	}
}

func TestResultCloning(t *testing.T) {
	orig := &Result{ID: 1, Citations: []model.Citation{{DocumentTitle: "A"}}}
	cp := cloneResult(orig)
	if cp == orig || cp.ID != 1 || len(cp.Citations) != 1 {
		t.Fatalf("clone mismatch: %+v", cp)
	}
	cp.Citations[0].DocumentTitle = "B"
	if orig.Citations[0].DocumentTitle != "A" {
		t.Errorf("clone shares citations slice")
	}
	if cloneResult(nil) != nil {
		t.Errorf("cloneResult(nil) should be nil")
	}
}

func TestServiceDailyLimitConcurrent(t *testing.T) {
	st, bookID := setupTestStore(t)
	ctx := context.Background()
	var transID int64
	if err := st.DB().QueryRowContext(ctx, `SELECT id FROM translations LIMIT 1`).Scan(&transID); err != nil {
		t.Fatalf("translation id: %v", err)
	}
	if _, err := st.DB().ExecContext(ctx, `INSERT INTO verses (translation_id, book_id, chapter, verse_ref, line_index, type, text) VALUES (?, ?, 2, '1', 0, 'verse', '第二章经文')`, transID, bookID); err != nil {
		t.Fatalf("insert chapter 2: %v", err)
	}
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		time.Sleep(100 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"并发限量答案"}}],"usage":{"total_tokens":7}}`)
	}))
	defer srv.Close()

	cfg := testConfig(srv.URL, false)
	cfg.AIDailyMax = 1
	cfg.AIMaxConcurrency = 4
	svc := NewService(cfg, st)
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	type out struct {
		res *Result
		err error
	}
	results := make(chan out, 2)
	for _, chapter := range []int{1, 2} {
		chapter := chapter
		go func() {
			res, err := svc.Generate(runCtx, bookID, chapter, "summary", "zh", false, nil)
			results <- out{res, err}
		}()
	}
	var successCount, limitCount int
	for i := 0; i < 2; i++ {
		o := <-results
		if o.err == nil {
			successCount++
			continue
		}
		var se *ServiceError
		if errors.As(o.err, &se) && se.Status == 429 {
			limitCount++
			continue
		}
		t.Fatalf("unexpected error: %v", o.err)
	}
	if successCount != 1 || limitCount != 1 {
		t.Fatalf("success=%d limit=%d, want 1/1", successCount, limitCount)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("upstream calls = %d, want 1 under daily limit 1", got)
	}
	usage, err := st.TodayUsage(ctx)
	if err != nil {
		t.Fatalf("usage: %v", err)
	}
	if usage.Calls != 1 || usage.Tokens != 7 {
		t.Fatalf("usage = %+v, want calls=1 tokens=7", usage)
	}
}

func TestServiceSingleflightLeaderCancelKeepsWaiter(t *testing.T) {
	st, bookID := setupTestStore(t)
	var calls int32
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		once.Do(func() { close(started) })
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"等待者仍可取得答案"}}],"usage":{"total_tokens":5}}`)
	}))
	defer srv.Close()

	svc := NewService(testConfig(srv.URL, false), st)
	leaderCtx, cancelLeader := context.WithCancel(context.Background())
	leaderOut := make(chan error, 1)
	go func() {
		_, err := svc.Generate(leaderCtx, bookID, 1, "summary", "zh", false, nil)
		leaderOut <- err
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("upstream call did not start")
	}

	waiterCtx, cancelWaiter := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWaiter()
	waiterOut := make(chan struct {
		res *Result
		err error
	}, 1)
	go func() {
		r, err := svc.Generate(waiterCtx, bookID, 1, "summary", "zh", false, nil)
		waiterOut <- struct {
			res *Result
			err error
		}{r, err}
	}()

	// Wait until the waiter is registered on the inflight call.
	deadline := time.Now().Add(2 * time.Second)
	joined := false
	for time.Now().Before(deadline) {
		svc.mu.Lock()
		waiters := 0
		for _, c := range svc.inflight {
			if c.waiters > waiters {
				waiters = c.waiters
			}
		}
		svc.mu.Unlock()
		if waiters >= 2 {
			joined = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !joined {
		t.Fatal("waiter did not join inflight call")
	}

	cancelLeader()
	select {
	case err := <-leaderOut:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("leader err = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("leader did not return after cancel")
	}
	close(release)

	select {
	case out := <-waiterOut:
		if out.err != nil {
			t.Fatalf("waiter failed after leader disconnect: %v", out.err)
		}
		if out.res == nil || out.res.ContentMD != "等待者仍可取得答案" {
			t.Fatalf("waiter unexpected result: %+v", out.res)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("waiter did not finish")
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("upstream calls = %d, want 1", got)
	}
}

func TestServiceDisconnectKeepsGenerationAndCaches(t *testing.T) {
	st, bookID := setupTestStore(t)
	var calls int32
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		once.Do(func() { close(started) })
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"界面关闭后后台仍完成"}}],"usage":{"total_tokens":5}}`)
	}))
	defer srv.Close()

	svc := NewService(testConfig(srv.URL, false), st)
	leaderCtx, cancelLeader := context.WithCancel(context.Background())
	leaderOut := make(chan error, 1)
	go func() {
		_, err := svc.Generate(leaderCtx, bookID, 1, "summary", "zh", false, nil)
		leaderOut <- err
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("upstream call did not start")
	}
	cancelLeader()
	select {
	case err := <-leaderOut:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("leader err = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("leader did not return after cancel")
	}

	// Release the upstream response even though no client is waiting. The
	// detached generation must still finish and persist its cache row.
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		svc.mu.Lock()
		inflight := len(svc.inflight)
		svc.mu.Unlock()
		if inflight == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("upstream calls = %d, want 1", got)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, nil)
	if err != nil {
		t.Fatalf("cached generate: %v", err)
	}
	if !res.Cached {
		t.Errorf("result after background completion should be cached, got %+v", res)
	}
	if res.ContentMD != "界面关闭后后台仍完成" {
		t.Errorf("unexpected content: %q", res.ContentMD)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("upstream calls after cache hit = %d, want 1", got)
	}
}

func TestRenderMarkdownResidualBold(t *testing.T) {
	out := RenderMarkdown("- **第一至第五节：**天主创造天地，命光出现。\n- **第六至第十三节：**天主安排穹苍。", 0)
	if strings.Contains(out, "**") {
		t.Errorf("residual bold markers remain: %q", out)
	}
	if !strings.Contains(out, "<strong>第一至第五节：</strong>天主创造天地") {
		t.Errorf("bold label not repaired: %q", out)
	}
	if strings.HasPrefix(strings.TrimSpace(out), "<html") {
		t.Errorf("RenderMarkdown returned a full document: %q", out)
	}
	code := RenderMarkdown("`**代码**`\n\n```\n**代码块**\n```", 0)
	if !strings.Contains(code, "<code>**代码**</code>") || !strings.Contains(code, "**代码块**") {
		t.Errorf("code/pre markers should be preserved: %q", code)
	}
	unpaired := RenderMarkdown("前文 **未闭合", 0)
	if strings.Contains(unpaired, "**") {
		t.Errorf("unpaired marker should be removed: %q", unpaired)
	}
	normal := RenderMarkdown("**正常粗体**正文", 0)
	if !strings.Contains(normal, "<strong>正常粗体</strong>正文") {
		t.Errorf("normal bold changed: %q", normal)
	}
}

func TestServiceCacheHitRerendersLegacyHTML(t *testing.T) {
	st, bookID := setupTestStore(t)
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"**旧标记：**正文"}}],"usage":{"total_tokens":5}}`)
	}))
	defer srv.Close()
	svc := NewService(testConfig(srv.URL, false), st)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	first, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, nil)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	// Simulate a legacy cached row whose stored HTML had unresolved markers.
	if _, err := st.DB().ExecContext(ctx, `UPDATE ai_responses SET content_html = ? WHERE id = ?`, "<p>**旧标记：**正文</p>", first.ID); err != nil {
		t.Fatalf("update legacy html: %v", err)
	}
	cached, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, nil)
	if err != nil {
		t.Fatalf("cache hit: %v", err)
	}
	if !cached.Cached {
		t.Fatalf("expected cache hit, got %+v", cached)
	}
	if strings.Contains(cached.ContentHTML, "**") || !strings.Contains(cached.ContentHTML, "<strong>旧标记：</strong>正文") {
		t.Errorf("cache hit did not re-render legacy HTML: %q", cached.ContentHTML)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("upstream calls = %d, want 1", got)
	}
}

func TestServicePrependsDefaultSystemPromptForUpstream(t *testing.T) {
	st, bookID := setupTestStore(t)
	reqCh := make(chan map[string]any, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		reqCh <- body
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"总结内容"}}],"usage":{"total_tokens":5}}`)
	}))
	defer srv.Close()
	svc := NewService(testConfig(srv.URL, false), st)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, nil); err != nil {
		t.Fatalf("generate: %v", err)
	}
	body := <-reqCh
	raw, ok := body["messages"].([]any)
	if !ok || len(raw) != 1 {
		t.Fatalf("messages = %#v, want one combined user message", body["messages"])
	}
	m, _ := raw[0].(map[string]any)
	role, content := fmt.Sprint(m["role"]), fmt.Sprint(m["content"])
	if role != "user" {
		t.Errorf("role = %q, want user (upstream ignores system role)", role)
	}
	if !strings.Contains(content, "你是一位熟悉天主教教理与思高圣经") || !strings.Contains(content, "严禁混用和合本") || !strings.Contains(content, "【思高用语参考】") || !strings.Contains(content, "不使用表格") {
		t.Errorf("combined user message missing shared default: %q", content)
	}
	if strings.Contains(content, "固定开头由系统添加") || strings.Contains(content, "各卷引言") || strings.Contains(content, "若没有可引用资料，就明确依据经文作概括") {
		t.Errorf("combined user message still contains removed prompt lines: %q", content)
	}
	if !strings.Contains(content, "请用 2 至 3 段概括以下经文") {
		t.Errorf("combined user message missing task: %q", content)
	}
	if strings.Count(content, "你是一位熟悉天主教教理与思高圣经") != 1 {
		t.Errorf("shared persona should appear exactly once: %q", content)
	}
}

func TestEnsureAnswerOpening(t *testing.T) {
	body := "## 阅读\n\n正文内容。"
	out := EnsureAnswerOpening(body)
	if !strings.HasPrefix(out, FixedAnswerOpening+"\n\n") || strings.Count(out, FixedAnswerOpening) != 1 {
		t.Errorf("opening not prepended once: %q", out)
	}
	if out2 := EnsureAnswerOpening(out); out2 != out {
		t.Errorf("opening not idempotent: %q", out2)
	}
	withOld := FixedAnswerOpening + "\n\n" + body
	if got := EnsureAnswerOpening(withOld); strings.Count(got, FixedAnswerOpening) != 1 {
		t.Errorf("old opening not deduplicated: %q", got)
	}
	withBold := "**" + FixedAnswerOpening + "**\n\n" + body
	if got := EnsureAnswerOpening(withBold); strings.Count(got, FixedAnswerOpening) != 1 {
		t.Errorf("bold opening not deduplicated: %q", got)
	}
	if got := EnsureAnswerOpening(""); got != FixedAnswerOpening {
		t.Errorf("empty answer opening = %q", got)
	}
}

func TestRenderAnswerHTMLDisclaimerStyle(t *testing.T) {
	out := RenderAnswerHTML("## 标题\n\n正文内容。[^1]", 1)
	wantOpening := `<p class="ai-disclaimer">` + html.EscapeString(FixedAnswerOpening) + `</p>`
	if !strings.HasPrefix(out, wantOpening) {
		t.Errorf("disclaimer not rendered as styled first element: %q", out)
	}
	if strings.Count(out, FixedAnswerOpening) != 1 {
		t.Errorf("fixed opening should appear once, got %q", out)
	}
	if !strings.Contains(out, "<h2>标题</h2>") || !strings.Contains(out, `href="#cite-1"`) {
		t.Errorf("answer body missing or markers not rendered: %q", out)
	}
	if strings.Contains(out, "<p>"+FixedAnswerOpening) {
		t.Errorf("fixed opening rendered as plain body paragraph: %q", out)
	}
	// Empty answer still yields one styled disclaimer.
	empty := RenderAnswerHTML("", 0)
	if empty != wantOpening {
		t.Errorf("empty answer = %q want %q", empty, wantOpening)
	}
}

func TestServiceContentHTMLHasFixedOpening(t *testing.T) {
	st, bookID := setupTestStore(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"正文内容"}}],"usage":{"total_tokens":5}}`)
	}))
	defer srv.Close()
	svc := NewService(testConfig(srv.URL, false), st)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, nil)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !strings.Contains(res.ContentHTML, FixedAnswerOpening) || strings.Count(res.ContentHTML, FixedAnswerOpening) != 1 {
		t.Errorf("fixed opening missing/duplicated in HTML: %q", res.ContentHTML)
	}
	cached, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, nil)
	if err != nil {
		t.Fatalf("cache hit: %v", err)
	}
	if !cached.Cached || strings.Count(cached.ContentHTML, FixedAnswerOpening) != 1 {
		t.Errorf("cached fixed opening mismatch: cached=%v html=%q", cached.Cached, cached.ContentHTML)
	}
}

func TestEnsureAnswerOpeningEdgeCases(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"opening only", FixedAnswerOpening, FixedAnswerOpening},
		{"opening and body same line", FixedAnswerOpening + "正文内容", FixedAnswerOpening + "\n\n正文内容"},
		{"repeated opening", FixedAnswerOpening + "\n\n" + FixedAnswerOpening + "\n\n正文", FixedAnswerOpening + "\n\n正文"},
		{"partial opening", "以下回答由", FixedAnswerOpening},
		{"partial opening sentence", "以下回答由 Magisterium AI 提供，嚴格", FixedAnswerOpening},
		{"substantive mention", "Magisterium AI 是本次回答使用的工具，下面介绍约纳。\n\n正文内容", FixedAnswerOpening + "\n\nMagisterium AI 是本次回答使用的工具，下面介绍约纳。\n\n正文内容"},
		{"opening punctuation then body", "以下回答由 Magisterium AI 提供。正文", FixedAnswerOpening + "\n\n正文"},
	}
	for _, tc := range cases {
		if got := EnsureAnswerOpening(tc.in); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}

func TestEnsureAnswerOpeningTwoSentenceVariant(t *testing.T) {
	legacy := "以下回答由 Magisterium AI 提供，依據《天主教教理》及教會權威文件與傳統詮釋；但不能取代神父的牧靈指導或教會訓導權。如有疑問，請諮詢教會牧者。\n\n以下按人物列出內容。"
	got := EnsureAnswerOpening(legacy)
	if strings.Count(got, FixedAnswerOpening) != 1 || strings.Contains(got, "如有疑問，請諮詢教會牧者") {
		t.Errorf("two-sentence opening not fully stripped: %q", got)
	}
	if !strings.HasSuffix(got, "\n\n以下按人物列出內容。") {
		t.Errorf("body lost after two-sentence opening: %q", got)
	}
}

func TestBasisPromptNoteAndNormalize(t *testing.T) {
	if normalizeBasis("") != "" || normalizeBasis("all") != "" || normalizeBasis("scripture") != "scripture" || normalizeBasis("church") != "church" {
		t.Error("basis normalization failed")
	}
	if basisPromptNote("scripture") == "" || !strings.Contains(basisPromptNote("scripture"), "仅依据以下提供的思高圣经经文") {
		t.Error("scripture basis note missing")
	}
	if basisPromptNote("church") == "" || basisPromptNote("all") != "" {
		t.Error("church/all basis note unexpected")
	}
}

func TestServiceBasisScriptureStripsCitationsAndIsolatesCache(t *testing.T) {
	st, bookID := setupTestStore(t)
	var calls int32
	var lastPrompt string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		lastPrompt = string(body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"按经文回答 [^1]。"}}],"citations":[{"document_title":"文献一","document_year":"2020","source_url":"https://example.com/a"}],"usage":{"total_tokens":12}}`)
	}))
	defer srv.Close()
	svc := NewService(testConfig(srv.URL, false), st)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	sc, err := svc.GenerateWithBasis(ctx, bookID, 1, "summary", "zh", false, "scripture", nil)
	if err != nil {
		t.Fatalf("scripture generate: %v", err)
	}
	if sc.ContentMD != "按经文回答。" || strings.Contains(sc.ContentHTML, "[^1]") || strings.Contains(sc.ContentHTML, `<sup`) || strings.Contains(sc.ContentHTML, "引用资料") {
		t.Errorf("scripture answer must not keep citation markers: md=%q html=%q", sc.ContentMD, sc.ContentHTML)
	}
	if len(sc.Citations) != 0 {
		t.Errorf("scripture citations = %#v, want empty", sc.Citations)
	}
	mu.Lock()
	prompt := lastPrompt
	mu.Unlock()
	if !strings.Contains(prompt, "仅依据以下提供的思高圣经经文") {
		t.Errorf("scripture prompt missing basis note: %s", prompt)
	}
	row, err := st.AIResponseByID(ctx, sc.ID)
	if err != nil {
		t.Fatalf("load saved scripture row: %v", err)
	}
	if row.ContentMD != "按经文回答。" || strings.Contains(row.CitationsJSON, "文献一") {
		t.Errorf("saved scripture row kept citations: md=%q citations=%q", row.ContentMD, row.CitationsJSON)
	}

	// Cached scripture call returns the already-cleaned empty-citation result.
	sc2, err := svc.GenerateWithBasis(ctx, bookID, 1, "summary", "zh", false, "scripture", nil)
	if err != nil {
		t.Fatalf("scripture cached: %v", err)
	}
	if !sc2.Cached || sc2.ID != sc.ID || len(sc2.Citations) != 0 || strings.Contains(sc2.ContentMD, "[^1]") {
		t.Errorf("scripture cache mismatch: cached=%v id=%d citations=%d md=%q", sc2.Cached, sc2.ID, len(sc2.Citations), sc2.ContentMD)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("upstream calls after scripture cache hit = %d, want 1", got)
	}

	// Default basis must not reuse the scripture cache row and keeps citations.
	all, err := svc.Generate(ctx, bookID, 1, "summary", "zh", false, nil)
	if err != nil {
		t.Fatalf("default generate: %v", err)
	}
	if all.Cached || all.ID == sc.ID || len(all.Citations) != 1 || !strings.Contains(all.ContentHTML, `href="#cite-1"`) {
		t.Errorf("default basis should miss scripture cache and keep citations: cached=%v id=%d citations=%d html=%q", all.Cached, all.ID, len(all.Citations), all.ContentHTML)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Errorf("upstream calls after default generate = %d, want 2", got)
	}
}
