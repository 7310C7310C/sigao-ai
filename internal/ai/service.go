// Package ai builds prompts, calls the Magisterium chat completions API,
// sanitizes Markdown answers, caches results and enforces upstream guardrails.
package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/internal/model"
	"github.com/7310C7310C/sigao-ai/internal/store"
)

// ServiceError is an error with a safe, user-facing Chinese Message and the
// HTTP status code the server should return. Err is kept for internal logs and
// must never be exposed to clients.
type ServiceError struct {
	Status  int
	Message string
	Err     error
}

func (e *ServiceError) Error() string {
	if e == nil {
		return "ai: <nil>"
	}
	if e.Err != nil {
		return fmt.Sprintf("ai service: %s (status %d): %v", e.Message, e.Status, e.Err)
	}
	return fmt.Sprintf("ai service: %s (status %d)", e.Message, e.Status)
}

func (e *ServiceError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Result is one generated (or cached) AI answer.
type Result struct {
	ID        int64
	ContentMD string
	// ContentHTML is sanitized HTML (goldmark + bluemonday, with trusted
	// citation markup added afterwards). Server templates/JS may trust it.
	ContentHTML string
	Citations   []model.Citation
	Cached      bool
	Model       string
	InputHash   string
	PromptHash  string
	TokensUsed  int
}

// Service coordinates prompt building, cache lookup, request coalescing,
// concurrency/daily limits and upstream calls.
type Service struct {
	cfg      *config.Config
	st       *store.Store
	client   *upstreamClient
	sem      chan struct{}
	mu       sync.Mutex
	inflight map[string]*inflightCall
}

type inflightCall struct {
	done    chan struct{}
	result  *Result
	err     error
	waiters int
}

type generationParams struct {
	bookID       int64
	chapter      int
	functionType string
	lang         string
	model        string
	inputHash    string
	promptHash   string
	basis        string
	messages     []chatMessage
}

func normalizeBasis(basis string) string {
	switch strings.ToLower(strings.TrimSpace(basis)) {
	case "scripture", "church":
		return strings.ToLower(strings.TrimSpace(basis))
	default:
		return ""
	}
}

func basisPromptNote(basis string) string {
	switch normalizeBasis(basis) {
	case "scripture":
		return "【回答依据】仅依据以下提供的思高圣经经文回答，不引用教会文献或其他检索资料，不要输出 [^N] 引用标记。"
	case "church":
		return "【回答依据】优先依据检索到的教会文献与教会训导回答，经文作为对照；请按检索到的文献编号标注引用。"
	default:
		return ""
	}
}

// NewService creates a Service. cfg.AIMaxConcurrency controls how many
// upstream calls may run at once (minimum 1).
func NewService(cfg *config.Config, st *store.Store) *Service {
	if cfg == nil {
		cfg = &config.Config{}
	}
	concurrency := cfg.AIMaxConcurrency
	if concurrency < 1 {
		concurrency = 1
	}
	return &Service{
		cfg:      cfg,
		st:       st,
		client:   newUpstreamClient(cfg),
		sem:      make(chan struct{}, concurrency),
		inflight: make(map[string]*inflightCall),
	}
}

var functionTypeRE = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

func validFunctionType(fn string) bool {
	return functionTypeRE.MatchString(fn)
}

func modelName(cfg *config.Config) string {
	if cfg != nil {
		if m := strings.TrimSpace(cfg.MagisteriumModel); m != "" {
			return m
		}
	}
	return "magisterium-1"
}

func buildVersesText(verses []model.Verse) string {
	var b strings.Builder
	for i := range verses {
		if i > 0 {
			b.WriteByte('\n')
		}
		if verses[i].VerseRef != "" {
			b.WriteString(verses[i].VerseRef)
			b.WriteByte(' ')
		}
		b.WriteString(verses[i].Text)
	}
	return b.String()
}

func renderPromptTemplate(tmpl, versesText, bookName string, chapter int) string {
	chapterLabel := fmt.Sprintf("%s 第 %d 章", bookName, chapter)
	out := strings.ReplaceAll(tmpl, "{verses}", versesText)
	out = strings.ReplaceAll(out, "{chapter}", chapterLabel)
	out = strings.ReplaceAll(out, "{book}", bookName)
	out = strings.ReplaceAll(out, "{chapter_num}", strconv.Itoa(chapter))
	return out
}

func computeInputHash(versesText string) string {
	sum := sha256.Sum256([]byte(versesText))
	return hex.EncodeToString(sum[:])
}

func computePromptHash(model string, temperature, topP float64, systemTemplate, functionTemplate string) string {
	payload := fmt.Sprintf("sigao-ai-prompt-v2\x00%s\x00%g\x00%g\x00%s\x00%s",
		model, temperature, topP, systemTemplate, functionTemplate)
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func cloneResult(r *Result) *Result {
	if r == nil {
		return nil
	}
	cp := *r
	if r.Citations != nil {
		cp.Citations = append([]model.Citation(nil), r.Citations...)
	}
	return &cp
}

// Generate returns the AI answer for a chapter/function, using the exact
// input+prompt+model cache unless force is true. Concurrent identical requests
// share one upstream call. onDelta, when non-nil, receives streamed content
// fragments from a fresh upstream call (never for cache hits).
func (s *Service) Generate(ctx context.Context, bookID int64, chapter int, functionType, lang string, force bool, onDelta func(string)) (*Result, error) {
	return s.GenerateWithBasis(ctx, bookID, chapter, functionType, lang, force, "", onDelta)
}

// GenerateWithBasis is Generate with an optional answer-basis instruction:
// "scripture" answers only from the supplied verses (no citation markers),
// "church" prioritizes retrieved Church documents, and ""/"all" is default.
func (s *Service) GenerateWithBasis(ctx context.Context, bookID int64, chapter int, functionType, lang string, force bool, basis string, onDelta func(string)) (*Result, error) {
	if lang == "" {
		lang = "zh"
	}
	if !validFunctionType(functionType) {
		return nil, &ServiceError{Status: 400, Message: "无效的功能类型"}
	}
	if bookID <= 0 || chapter <= 0 {
		return nil, &ServiceError{Status: 404, Message: "未找到该章节的经文"}
	}

	book, err := s.st.BookByID(ctx, bookID)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, store.ErrNotFound) {
			return nil, &ServiceError{Status: 404, Message: "未找到该章节的经文", Err: err}
		}
		log.Printf("ai: load book failed book=%d chapter=%d: %v", bookID, chapter, err)
		return nil, &ServiceError{Status: 500, Message: "服务器内部错误", Err: err}
	}
	verses, err := s.st.Verses(ctx, bookID, chapter)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		log.Printf("ai: load verses failed book=%d chapter=%d: %v", bookID, chapter, err)
		return nil, &ServiceError{Status: 500, Message: "服务器内部错误", Err: err}
	}
	if len(verses) == 0 {
		return nil, &ServiceError{Status: 404, Message: "未找到该章节的经文"}
	}
	versesText := buildVersesText(verses)

	systemTemplate, functionTemplate, err := s.loadPrompts(ctx, functionType, lang)
	if err != nil {
		return nil, err
	}

	mname := modelName(s.cfg)
	basisNote := basisPromptNote(basis)
	hashInput := versesText
	if basisNote != "" {
		hashInput = versesText + "\x00basis:" + basisNote
	}
	inputHash := computeInputHash(hashInput)
	promptHash := computePromptHash(mname, s.cfg.Temperature, s.cfg.TopP, systemTemplate, functionTemplate)

	if !force {
		cached, err := s.st.FindAIResponse(ctx, bookID, chapter, functionType, lang, inputHash, promptHash, mname)
		if err == nil && cached != nil {
			if StripUpstreamArtifacts(cached.ContentMD) != cached.ContentMD {
				// Legacy cache rows may contain the upstream verified-Scripture
				// preamble. Ignore them and generate a clean answer.
				log.Printf("ai: ignoring cached response with upstream artifact id=%d", cached.ID)
			} else {
				citations := store.ParseCitations(cached.CitationsJSON)
				if citations == nil {
					citations = []model.Citation{}
				}
				log.Printf("ai: cache hit book=%d chapter=%d fn=%s lang=%s id=%d", bookID, chapter, functionType, lang, cached.ID)
				// Re-render cached Markdown so renderer fixes apply to older rows
				// (and stored HTML can never lag behind the current sanitizer).
				cachedMD := StripFootnoteDefinitions(cached.ContentMD)
				contentHTML := RenderAnswerHTML(cachedMD, len(citations)) + RenderCitationsHTML(cachedMD, citations)
				return &Result{
					ID:          cached.ID,
					ContentMD:   cachedMD,
					ContentHTML: contentHTML,
					Citations:   citations,
					Cached:      true,
					Model:       cached.Model,
					InputHash:   cached.InputHash,
					PromptHash:  cached.PromptHash,
					TokensUsed:  cached.TokensUsed,
				}, nil
			}
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// Cache lookup failures should not prevent generating a fresh answer.
			log.Printf("ai: cache lookup failed book=%d chapter=%d fn=%s: %v", bookID, chapter, functionType, err)
		}
	}

	// Magisterium's OpenAI-compatible endpoint ignores the system role (verified
	// with a marker probe; system tokens are not honored as instructions). Apply
	// the editable default system prompt by prepending it to the single user
	// message so persona/rules actually take effect while function prompts stay
	// clean and free of duplicated text.
	userContent := renderPromptTemplate(functionTemplate, versesText, book.Name, chapter)
	if basisNote != "" {
		userContent = basisNote + "\n\n" + userContent
	}
	if strings.TrimSpace(systemTemplate) != "" {
		userContent = systemTemplate + "\n\n" + userContent
	}
	messages := []chatMessage{{Role: "user", Content: userContent}}

	key := fmt.Sprintf("%d:%d:%s:%s:%s:%s", bookID, chapter, functionType, lang, inputHash, promptHash)

	params := generationParams{
		bookID:       bookID,
		chapter:      chapter,
		functionType: functionType,
		lang:         lang,
		model:        mname,
		inputHash:    inputHash,
		promptHash:   promptHash,
		basis:        normalizeBasis(basis),
		messages:     messages,
	}

	s.mu.Lock()
	if call, ok := s.inflight[key]; ok {
		call.waiters++
		s.mu.Unlock()
		select {
		case <-call.done:
			if call.err != nil {
				return nil, call.err
			}
			return cloneResult(call.result), nil
		case <-ctx.Done():
			s.leaveInflight(call)
			return nil, ctx.Err()
		}
	}
	// Generation runs with a detached context. Closing the AI panel (or a
	// browser navigation) must not cancel an in-flight answer: it keeps
	// running in the background and is cached for the next request, even when
	// no client is currently waiting on it.
	genCtx, genCancel := context.WithTimeout(context.WithoutCancel(ctx), 150*time.Second)
	call := &inflightCall{done: make(chan struct{}), waiters: 1}
	s.inflight[key] = call
	s.mu.Unlock()

	delta := func(text string) {
		if onDelta != nil && ctx.Err() == nil {
			onDelta(text)
		}
	}
	go func() {
		res, genErr := s.runGeneration(genCtx, params, delta)
		s.mu.Lock()
		if res != nil {
			call.result = cloneResult(res)
		}
		call.err = genErr
		if s.inflight[key] == call {
			delete(s.inflight, key)
		}
		close(call.done)
		s.mu.Unlock()
		genCancel()
	}()

	select {
	case <-call.done:
		if call.err != nil {
			return nil, call.err
		}
		return cloneResult(call.result), nil
	case <-ctx.Done():
		s.leaveInflight(call)
		return nil, ctx.Err()
	}
}

func (s *Service) leaveInflight(call *inflightCall) {
	s.mu.Lock()
	if call.waiters > 0 {
		call.waiters--
	}
	// Do not cancel the generation when the last waiter disconnects. The
	// result is saved to the cache and later clicks can reuse it.
	s.mu.Unlock()
}

func (s *Service) loadPrompts(ctx context.Context, functionType, lang string) (string, string, error) {
	systemTemplate := ""
	sys, err := s.st.SystemPrompt(ctx, lang)
	switch {
	case err == nil:
		if sys != nil && sys.IsActive {
			systemTemplate = sys.Template
		}
	case errors.Is(err, store.ErrNotFound):
		// Legacy system prompt is inactive; proceed with the user message only.
	default:
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		log.Printf("ai: load system prompt failed lang=%s: %v", lang, err)
		return "", "", &ServiceError{Status: 500, Message: "服务器内部错误", Err: err}
	}

	fp, err := s.st.FunctionPrompt(ctx, functionType, lang)
	if err != nil {
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		if errors.Is(err, store.ErrNotFound) {
			return "", "", &ServiceError{Status: 400, Message: "该功能暂未开放", Err: err}
		}
		log.Printf("ai: load function prompt failed fn=%s lang=%s: %v", functionType, lang, err)
		return "", "", &ServiceError{Status: 500, Message: "服务器内部错误", Err: err}
	}
	if fp == nil || !fp.IsActive || strings.TrimSpace(fp.Template) == "" {
		return "", "", &ServiceError{Status: 400, Message: "该功能暂未开放"}
	}
	return systemTemplate, fp.Template, nil
}

func (s *Service) runGeneration(ctx context.Context, p generationParams, onDelta func(string)) (*Result, error) {
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	// Atomically reserve a daily call slot while holding the concurrency slot.
	// Reservations are released with a detached context if the upstream call
	// fails, so cancelled requests cannot leak quota.
	day := time.Now().Format("2006-01-02")
	reserved, err := s.st.ReserveAIUsage(ctx, day, s.cfg.AIDailyMax)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		log.Printf("ai: reserve usage failed book=%d chapter=%d fn=%s: %v", p.bookID, p.chapter, p.functionType, err)
		return nil, &ServiceError{Status: 500, Message: "服务器内部错误", Err: err}
	}
	if !reserved {
		return nil, &ServiceError{Status: 429, Message: "今日 AI 生成次数已达上限，请明天再试"}
	}
	keepReservation := false
	defer func() {
		if keepReservation {
			return
		}
		rctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if relErr := s.st.ReleaseAIUsage(rctx, day); relErr != nil {
			log.Printf("ai: release usage failed day=%s: %v", day, relErr)
		}
	}()

	start := time.Now()
	up, err := s.client.chat(ctx, p.messages, onDelta)
	if err != nil {
		return nil, err
	}

	cleanedMD := StripUpstreamArtifacts(up.Content)
	if strings.TrimSpace(cleanedMD) == "" {
		return nil, &ServiceError{Status: 502, Message: "AI 服务返回内容为空，请稍后重试", Err: errors.New("upstream content was only a verified Scripture artifact")}
	}
	cleanedMD = StripFootnoteDefinitions(cleanedMD)
	citations := up.Citations
	if citations == nil {
		citations = []model.Citation{}
	}
	contentHTML := RenderAnswerHTML(cleanedMD, len(citations)) + RenderCitationsHTML(cleanedMD, citations)
	if p.basis == "scripture" {
		citations = []model.Citation{}
		cleanedMD = citeMarkerSpaceRE.ReplaceAllString(cleanedMD, "")
		contentHTML = RenderAnswerHTML(cleanedMD, 0)
	}

	row := &model.AIResponse{
		BookID:          p.bookID,
		Chapter:         p.chapter,
		FunctionType:    p.functionType,
		Lang:            p.lang,
		InputHash:       p.inputHash,
		PromptHash:      p.promptHash,
		Model:           p.model,
		ContentMD:       cleanedMD,
		ContentHTML:     contentHTML,
		CitationsJSON:   store.CitationJSON(citations),
		TokensUsed:      up.TokensUsed,
		APIRequestJSON:  up.APIRequestJSON,
		APIResponseJSON: up.APIResponseJSON,
	}
	var id int64
	if savedID, saveErr := s.st.SaveAIResponse(ctx, row); saveErr != nil {
		// A cache write failure must not discard a successfully generated answer.
		log.Printf("ai: save response failed book=%d chapter=%d fn=%s: %v", p.bookID, p.chapter, p.functionType, saveErr)
	} else {
		id = savedID
	}
	keepReservation = true
	uctx, ucancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer ucancel()
	if usageErr := s.st.AddAITokens(uctx, day, up.TokensUsed); usageErr != nil {
		log.Printf("ai: record usage failed book=%d chapter=%d fn=%s: %v", p.bookID, p.chapter, p.functionType, usageErr)
	}
	log.Printf("ai: generated book=%d chapter=%d fn=%s lang=%s tokens=%d duration=%s",
		p.bookID, p.chapter, p.functionType, p.lang, up.TokensUsed, time.Since(start).Round(time.Millisecond))

	return &Result{
		ID:          id,
		ContentMD:   cleanedMD,
		ContentHTML: contentHTML,
		Citations:   citations,
		Cached:      false,
		Model:       p.model,
		InputHash:   p.inputHash,
		PromptHash:  p.promptHash,
		TokensUsed:  up.TokensUsed,
	}, nil
}
