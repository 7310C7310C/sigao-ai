package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/internal/model"
)

const (
	upstreamTimeout  = 120 * time.Second
	maxErrorBody     = 64 << 10 // 64KB of an error response is enough to drain
	maxSuccessBody   = 32 << 20 // 32MB cap for non-streaming JSON responses
	maxStoredJSON    = 2 << 20  // 2MB cap for api_response_json stored in SQLite
	maxSSEScanLine   = 1 << 20  // 1MB per SSE line
	maxStreamContent = 2 << 20  // cap accumulated streamed content
	maxStreamRaw     = 4 << 20  // cap accumulated raw SSE chunks kept in memory
	maxUpstreamError = 300      // runes of an upstream error message kept in Err
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model                  string        `json:"model"`
	Messages               []chatMessage `json:"messages"`
	Stream                 bool          `json:"stream"`
	ReturnRelatedQuestions bool          `json:"return_related_questions"`
	Temperature            float64       `json:"temperature"`
	TopP                   float64       `json:"top_p"`
}

type contentPart struct {
	Content string `json:"content"`
}

type streamChoice struct {
	Delta   *contentPart `json:"delta"`
	Message *contentPart `json:"message"`
}

type streamChunk struct {
	Model     string           `json:"model"`
	Choices   []streamChoice   `json:"choices"`
	Citations []model.Citation `json:"citations"`
	Usage     *usageInfo       `json:"usage"`
	Error     json.RawMessage  `json:"error"`
}

type usageInfo struct {
	TotalTokens int `json:"total_tokens"`
}

type nonStreamChoice struct {
	Message contentPart `json:"message"`
}

type nonStreamResponse struct {
	Model     string            `json:"model"`
	Choices   []nonStreamChoice `json:"choices"`
	Citations []model.Citation  `json:"citations"`
	Usage     *usageInfo        `json:"usage"`
	Error     json.RawMessage   `json:"error"`
}

type storedNonStreamSummary struct {
	Model     string           `json:"model,omitempty"`
	Content   string           `json:"content"`
	Citations []model.Citation `json:"citations"`
	Usage     *usageInfo       `json:"usage,omitempty"`
	Truncated bool             `json:"truncated"`
}

type storedStreamResponse struct {
	Model     string            `json:"model"`
	Stream    bool              `json:"stream"`
	Chunks    []json.RawMessage `json:"chunks"`
	Citations []model.Citation  `json:"citations"`
	Content   string            `json:"content"`
	Truncated bool              `json:"truncated,omitempty"`
}

type upstreamResult struct {
	Content         string
	Citations       []model.Citation
	TokensUsed      int
	APIRequestJSON  string
	APIResponseJSON string
}

type upstreamClient struct {
	cfg        *config.Config
	httpClient *http.Client
}

func newUpstreamClient(cfg *config.Config) *upstreamClient {
	if cfg == nil {
		cfg = &config.Config{}
	}
	return &upstreamClient{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: upstreamTimeout},
	}
}

func (c *upstreamClient) endpoint() (string, error) {
	raw := strings.TrimSpace(c.cfg.MagisteriumURL)
	if raw == "" {
		return "", &ServiceError{Status: 500, Message: "服务器内部错误", Err: errors.New("upstream api url is empty")}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", &ServiceError{Status: 500, Message: "服务器内部错误", Err: fmt.Errorf("parse upstream api url: %w", err)}
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Host == "" {
		return "", &ServiceError{Status: 500, Message: "服务器内部错误", Err: fmt.Errorf("unsupported upstream api url %q", raw)}
	}
	if scheme == "http" {
		host := strings.ToLower(u.Hostname())
		if host != "localhost" && host != "127.0.0.1" && host != "::1" {
			return "", &ServiceError{Status: 500, Message: "服务器内部错误", Err: errors.New("upstream api url must use https")}
		}
	}
	return u.String(), nil
}

// chat calls the upstream chat completions API and returns the accumulated
// content, latest citations and token usage. onDelta is called for each content
// fragment (or once with the entire content for a non-streaming response).
func (c *upstreamClient) chat(ctx context.Context, messages []chatMessage, onDelta func(string)) (*upstreamResult, error) {
	key := strings.TrimSpace(c.cfg.MagisteriumKey)
	if key == "" {
		return nil, &ServiceError{Status: 503, Message: "AI 服务未配置"}
	}
	endpoint, err := c.endpoint()
	if err != nil {
		return nil, err
	}

	payload := chatRequest{
		Model:                  modelName(c.cfg),
		Messages:               messages,
		Stream:                 c.cfg.MagisteriumStream,
		ReturnRelatedQuestions: false,
		Temperature:            c.cfg.Temperature,
		TopP:                   c.cfg.TopP,
	}
	rawReq, err := json.Marshal(payload)
	if err != nil {
		return nil, &ServiceError{Status: 500, Message: "服务器内部错误", Err: err}
	}
	apiRequestJSON := string(rawReq)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawReq))
	if err != nil {
		return nil, &ServiceError{Status: 500, Message: "服务器内部错误", Err: err}
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+key)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		log.Printf("ai: upstream request failed: %v", err)
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, &ServiceError{Status: 502, Message: "AI 服务请求超时，请稍后重试", Err: err}
		}
		return nil, &ServiceError{Status: 502, Message: "AI 服务暂时不可用", Err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Drain a bounded amount so the connection can be reused; never log or
		// surface the response body (it could echo sensitive request data).
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBody))
		log.Printf("ai: upstream returned status=%d", resp.StatusCode)
		se := &ServiceError{Status: 502, Err: fmt.Errorf("upstream HTTP %d", resp.StatusCode)}
		switch resp.StatusCode {
		case 429:
			se.Status = 429
			se.Message = "请求过于频繁，请稍后再试"
		case 401, 403:
			se.Message = "AI 服务认证失败，请联系管理员"
		default:
			se.Message = fmt.Sprintf("AI 服务暂时不可用（HTTP %d）", resp.StatusCode)
		}
		return nil, se
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	switch {
	case strings.Contains(contentType, "text/event-stream"):
		return c.parseSSE(ctx, resp.Body, onDelta, apiRequestJSON)
	case strings.Contains(contentType, "json"):
		return c.parseJSON(ctx, resp.Body, onDelta, apiRequestJSON)
	default:
		body, err := readLimited(resp.Body, maxSuccessBody)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, &ServiceError{Status: 502, Message: "AI 服务暂时不可用", Err: err}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		trimmed := bytes.TrimSpace(body)
		if len(trimmed) > 0 && trimmed[0] != '{' && trimmed[0] != '[' && bytes.Contains(trimmed, []byte("data:")) {
			return c.parseSSE(ctx, bytes.NewReader(body), onDelta, apiRequestJSON)
		}
		return parseNonStreamJSON(body, onDelta, apiRequestJSON)
	}
}

func (c *upstreamClient) parseJSON(ctx context.Context, r io.Reader, onDelta func(string), apiRequestJSON string) (*upstreamResult, error) {
	body, err := readLimited(r, maxSuccessBody)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &ServiceError{Status: 502, Message: "AI 服务暂时不可用", Err: err}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return parseNonStreamJSON(body, onDelta, apiRequestJSON)
}

func parseNonStreamJSON(body []byte, onDelta func(string), apiRequestJSON string) (*upstreamResult, error) {
	var parsed nonStreamResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, &ServiceError{Status: 502, Message: "AI 服务暂时不可用", Err: fmt.Errorf("decode upstream response: %w", err)}
	}
	if isErrorField(parsed.Error) {
		return nil, &ServiceError{Status: 502, Message: "AI 服务暂时不可用", Err: upstreamError(parsed.Error)}
	}
	content := ""
	if len(parsed.Choices) > 0 {
		content = parsed.Choices[0].Message.Content
	}
	if content == "" {
		return nil, &ServiceError{Status: 502, Message: "AI 服务暂时不可用（空响应）", Err: errors.New("upstream returned empty content")}
	}
	if onDelta != nil {
		onDelta(content)
	}
	citations := parsed.Citations
	if citations == nil {
		citations = []model.Citation{}
	}
	tokens := 0
	if parsed.Usage != nil {
		tokens = parsed.Usage.TotalTokens
	}
	return &upstreamResult{
		Content:         content,
		Citations:       citations,
		TokensUsed:      tokens,
		APIRequestJSON:  apiRequestJSON,
		APIResponseJSON: storedNonStreamJSON(body, parsed, content, citations),
	}, nil
}

func (c *upstreamClient) parseSSE(ctx context.Context, r io.Reader, onDelta func(string), apiRequestJSON string) (*upstreamResult, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), maxSSEScanLine)

	var content strings.Builder
	var citations []model.Citation
	tokens := 0
	rawChunks := make([]json.RawMessage, 0, 16)
	rawBytes := 0

	for scanner.Scan() {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var chunk streamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			// Heartbeats or non-JSON comments should not abort the stream.
			log.Printf("ai: skipping malformed SSE data: %v", err)
			continue
		}
		if rawBytes+len(data) <= maxStreamRaw && len(rawChunks) < 4096 {
			rawChunks = append(rawChunks, json.RawMessage(append([]byte(nil), data...)))
			rawBytes += len(data)
		}
		if isErrorField(chunk.Error) {
			return nil, &ServiceError{Status: 502, Message: "AI 服务暂时不可用", Err: upstreamError(chunk.Error)}
		}
		if len(chunk.Citations) > 0 {
			citations = chunk.Citations
		}
		if chunk.Usage != nil {
			tokens = chunk.Usage.TotalTokens
		}
		delta := ""
		if len(chunk.Choices) > 0 {
			choice := chunk.Choices[0]
			if choice.Delta != nil {
				delta = choice.Delta.Content
			} else if choice.Message != nil {
				delta = choice.Message.Content
			}
		}
		if delta != "" {
			if content.Len()+len(delta) > maxStreamContent {
				return nil, &ServiceError{Status: 502, Message: "AI 响应过大，已中止", Err: errors.New("streamed content exceeds limit")}
			}
			content.WriteString(delta)
			if onDelta != nil {
				onDelta(delta)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &ServiceError{Status: 502, Message: "AI 服务暂时不可用", Err: err}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	full := content.String()
	if full == "" {
		return nil, &ServiceError{Status: 502, Message: "AI 服务暂时不可用（空响应）", Err: errors.New("upstream stream returned empty content")}
	}
	if citations == nil {
		citations = []model.Citation{}
	}
	return &upstreamResult{
		Content:         full,
		Citations:       citations,
		TokensUsed:      tokens,
		APIRequestJSON:  apiRequestJSON,
		APIResponseJSON: storedStreamJSON(modelName(c.cfg), rawChunks, citations, full),
	}, nil
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errors.New("upstream response too large")
	}
	return body, nil
}

func isErrorField(raw json.RawMessage) bool {
	t := strings.TrimSpace(string(raw))
	return t != "" && t != "null" && t != "false" && t != `""` && t != "{}" && t != "[]"
}

func upstreamError(raw json.RawMessage) error {
	msg := ""
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		msg = s
	} else {
		var obj struct {
			Message string `json:"message"`
			Type    string `json:"type"`
		}
		if err := json.Unmarshal(raw, &obj); err == nil {
			if obj.Message != "" {
				msg = obj.Message
			} else {
				msg = obj.Type
			}
		}
	}
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return errors.New("upstream returned an error")
	}
	return fmt.Errorf("upstream error: %s", truncateRunes(msg, maxUpstreamError))
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "..."
}

func storedNonStreamJSON(raw []byte, parsed nonStreamResponse, content string, citations []model.Citation) string {
	if len(raw) <= maxStoredJSON {
		return string(raw)
	}
	summary := storedNonStreamSummary{
		Model:     parsed.Model,
		Content:   content,
		Citations: citations,
		Usage:     parsed.Usage,
		Truncated: true,
	}
	b, err := json.Marshal(summary)
	if err == nil && len(b) <= maxStoredJSON {
		return string(b)
	}
	// The content itself may be responsible for exceeding the cap. Keep the
	// stored copy valid JSON and bounded without touching the returned content.
	runes := []rune(content)
	lo, hi := 0, len(runes)
	var best []byte
	for lo <= hi {
		mid := (lo + hi) / 2
		summary.Content = string(runes[:mid])
		if b, err := json.Marshal(summary); err == nil && len(b) <= maxStoredJSON {
			best = b
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	if best != nil {
		return string(best)
	}
	fallback, _ := json.Marshal(storedNonStreamSummary{Content: "", Citations: []model.Citation{}, Truncated: true})
	return string(fallback)
}

func storedStreamJSON(mname string, chunks []json.RawMessage, citations []model.Citation, content string) string {
	if citations == nil {
		citations = []model.Citation{}
	}
	if chunks == nil {
		chunks = []json.RawMessage{}
	}
	build := func(useChunks []json.RawMessage, contentVal string, truncated bool) ([]byte, bool) {
		v := storedStreamResponse{
			Model:     mname,
			Stream:    true,
			Chunks:    useChunks,
			Citations: citations,
			Content:   contentVal,
			Truncated: truncated,
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, false
		}
		return b, len(b) <= maxStoredJSON
	}
	if b, ok := build(chunks, content, false); ok {
		return string(b)
	}
	// Too large: keep content and citations, drop trailing raw chunks until
	// the stored JSON fits within the cap.
	lo, hi := 0, len(chunks)-1
	var best []byte
	for lo <= hi {
		mid := (lo + hi) / 2
		if b, ok := build(chunks[:mid], content, true); ok {
			best = b
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	if best != nil {
		return string(best)
	}
	// Even zero chunks plus the full content is too large; store a bounded
	// prefix of the content (storage only, the answer itself is unchanged).
	runes := []rune(content)
	lo, hi = 0, len(runes)
	best = nil
	for lo <= hi {
		mid := (lo + hi) / 2
		if b, ok := build([]json.RawMessage{}, string(runes[:mid]), true); ok {
			best = b
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	if best != nil {
		return string(best)
	}
	fallback, _ := json.Marshal(storedStreamResponse{
		Model:     mname,
		Stream:    true,
		Chunks:    []json.RawMessage{},
		Citations: []model.Citation{},
		Content:   "",
		Truncated: true,
	})
	return string(fallback)
}
