// Package store provides all SQLite queries used by the application.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/7310C7310C/sigao-ai/internal/model"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// Store wraps the SQLite database.
type Store struct {
	db *sql.DB
}

// New creates a Store.
func New(db *sql.DB) *Store { return &Store{db: db} }

// DB exposes the underlying connection for transactional operations (import).
func (s *Store) DB() *sql.DB { return s.db }

// Books returns all books in canonical order (order_index).
func (s *Store) Books(ctx context.Context) ([]model.Book, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, slug, code, name, testament, category, order_index, chapter_count FROM books ORDER BY order_index, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Book
	for rows.Next() {
		var b model.Book
		if err := rows.Scan(&b.ID, &b.Slug, &b.Code, &b.Name, &b.Testament, &b.Category, &b.OrderIndex, &b.ChapterCount); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func scanBook(row interface{ Scan(...any) error }) (*model.Book, error) {
	var b model.Book
	err := row.Scan(&b.ID, &b.Slug, &b.Code, &b.Name, &b.Testament, &b.Category, &b.OrderIndex, &b.ChapterCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// BookBySlug finds a book by URL slug.
func (s *Store) BookBySlug(ctx context.Context, slug string) (*model.Book, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, slug, code, name, testament, category, order_index, chapter_count FROM books WHERE slug = ?`, slug)
	return scanBook(row)
}

// BookByID finds a book by id.
func (s *Store) BookByID(ctx context.Context, id int64) (*model.Book, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, slug, code, name, testament, category, order_index, chapter_count FROM books WHERE id = ?`, id)
	return scanBook(row)
}

// Chapters returns the existing chapter numbers of a book in ascending order.
func (s *Store) Chapters(ctx context.Context, bookID int64) ([]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT chapter FROM verses WHERE book_id = ? ORDER BY chapter`, bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var ch int
		if err := rows.Scan(&ch); err != nil {
			return nil, err
		}
		out = append(out, ch)
	}
	return out, rows.Err()
}

// Verses returns all lines of a chapter in display order.
func (s *Store) Verses(ctx context.Context, bookID int64, chapter int) ([]model.Verse, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT v.id, v.book_id, v.chapter, v.verse_ref, v.line_index, v.type, v.text,
		b.slug, b.name, b.testament, b.order_index
		FROM verses v JOIN books b ON b.id = v.book_id
		WHERE v.book_id = ? AND v.chapter = ? ORDER BY v.line_index, v.id`, bookID, chapter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Verse
	for rows.Next() {
		var v model.Verse
		if err := rows.Scan(&v.ID, &v.BookID, &v.Chapter, &v.VerseRef, &v.LineIndex, &v.Type, &v.Text,
			&v.BookSlug, &v.BookName, &v.Testament, &v.OrderIndex); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Navigation returns the previous and next existing chapter targets.
func (s *Store) Navigation(ctx context.Context, bookID int64, chapter int) (*model.NavTarget, *model.NavTarget, error) {
	books, err := s.Books(ctx)
	if err != nil {
		return nil, nil, err
	}
	idx := -1
	for i := range books {
		if books[i].ID == bookID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return nil, nil, ErrNotFound
	}
	chapters, err := s.Chapters(ctx, bookID)
	if err != nil {
		return nil, nil, err
	}
	var prev, next *model.NavTarget
	// Find greatest existing chapter < chapter
	for i := len(chapters) - 1; i >= 0; i-- {
		if chapters[i] < chapter {
			b := books[idx]
			prev = &model.NavTarget{BookID: b.ID, BookSlug: b.Slug, BookName: b.Name, Chapter: chapters[i]}
			break
		}
	}
	if prev == nil && idx > 0 {
		for i := idx - 1; i >= 0; i-- {
			pchs, err := s.Chapters(ctx, books[i].ID)
			if err != nil {
				return nil, nil, err
			}
			if len(pchs) > 0 {
				b := books[i]
				prev = &model.NavTarget{BookID: b.ID, BookSlug: b.Slug, BookName: b.Name, Chapter: pchs[len(pchs)-1]}
				break
			}
		}
	}
	// Find smallest existing chapter > chapter
	for i := 0; i < len(chapters); i++ {
		if chapters[i] > chapter {
			b := books[idx]
			next = &model.NavTarget{BookID: b.ID, BookSlug: b.Slug, BookName: b.Name, Chapter: chapters[i]}
			break
		}
	}
	if next == nil && idx < len(books)-1 {
		for i := idx + 1; i < len(books); i++ {
			nchs, err := s.Chapters(ctx, books[i].ID)
			if err != nil {
				return nil, nil, err
			}
			if len(nchs) > 0 {
				b := books[i]
				next = &model.NavTarget{BookID: b.ID, BookSlug: b.Slug, BookName: b.Name, Chapter: nchs[0]}
				break
			}
		}
	}
	return prev, next, nil
}

// SearchData returns books and numbered verses for building the search index.
func (s *Store) SearchData(ctx context.Context) ([]model.Book, []model.SearchVerse, error) {
	books, err := s.Books(ctx)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT v.id, v.book_id, b.slug, b.name, b.testament, b.order_index,
		v.chapter, v.verse_ref, v.line_index, v.text
		FROM verses v JOIN books b ON b.id = v.book_id
		WHERE v.type = 'verse' ORDER BY b.order_index, v.chapter, v.line_index`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out []model.SearchVerse
	for rows.Next() {
		var v model.SearchVerse
		if err := rows.Scan(&v.ID, &v.BookID, &v.BookSlug, &v.BookName, &v.Testament, &v.BookOrder,
			&v.Chapter, &v.VerseRef, &v.LineIndex, &v.Text); err != nil {
			return nil, nil, err
		}
		out = append(out, v)
	}
	return books, out, rows.Err()
}

// AllPrompts returns all prompts ordered for admin display.
func (s *Store) AllPrompts(ctx context.Context) ([]model.Prompt, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, prompt_key, prompt_name, prompt_type, prompt_template,
		function_type, lang, is_active, order_index, created_at, updated_at
		FROM ai_prompts ORDER BY CASE prompt_type WHEN 'system' THEN 0 ELSE 1 END,
			CASE function_type WHEN 'summary' THEN 0 WHEN 'history' THEN 1 WHEN 'saints' THEN 2 WHEN 'prayer' THEN 3 ELSE 9 END,
			is_active DESC, order_index, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Prompt
	for rows.Next() {
		p, err := scanPrompt(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func scanPrompt(row interface{ Scan(...any) error }) (*model.Prompt, error) {
	var p model.Prompt
	var active int
	var created, updated string
	err := row.Scan(&p.ID, &p.Key, &p.Name, &p.Type, &p.Template, &p.FunctionType, &p.Lang, &active, &p.OrderIndex, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.IsActive = active != 0
	p.CreatedAt = parseTime(created)
	p.UpdatedAt = parseTime(updated)
	return &p, nil
}

func parseTime(s string) time.Time {
	// SQLite datetime('now') returns UTC without a timezone suffix.
	for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339} {
		if layout == time.RFC3339 {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				return t.In(time.Local)
			}
			continue
		}
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.In(time.Local)
		}
	}
	return time.Time{}
}

// PromptByID returns a prompt.
func (s *Store) PromptByID(ctx context.Context, id int64) (*model.Prompt, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, prompt_key, prompt_name, prompt_type, prompt_template,
		function_type, lang, is_active, order_index, created_at, updated_at FROM ai_prompts WHERE id = ?`, id)
	return scanPrompt(row)
}

// ActiveFunctionPrompts returns active function prompts ordered for display.
func (s *Store) ActiveFunctionPrompts(ctx context.Context, lang string) ([]model.Prompt, error) {
	if lang == "" {
		lang = "zh"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, prompt_key, prompt_name, prompt_type, prompt_template,
		function_type, lang, is_active, order_index, created_at, updated_at
		FROM ai_prompts WHERE prompt_type = 'function' AND lang = ? AND is_active = 1 ORDER BY order_index, id`, lang)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Prompt
	for rows.Next() {
		p, err := scanPrompt(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// SystemPrompt returns the first active system prompt for lang.
func (s *Store) SystemPrompt(ctx context.Context, lang string) (*model.Prompt, error) {
	if lang == "" {
		lang = "zh"
	}
	row := s.db.QueryRowContext(ctx, `SELECT id, prompt_key, prompt_name, prompt_type, prompt_template,
		function_type, lang, is_active, order_index, created_at, updated_at
		FROM ai_prompts WHERE prompt_type = 'system' AND lang = ? AND is_active = 1 ORDER BY order_index, id LIMIT 1`, lang)
	return scanPrompt(row)
}

// FunctionPrompt returns the active function prompt for fn and lang.
func (s *Store) FunctionPrompt(ctx context.Context, fn, lang string) (*model.Prompt, error) {
	if lang == "" {
		lang = "zh"
	}
	row := s.db.QueryRowContext(ctx, `SELECT id, prompt_key, prompt_name, prompt_type, prompt_template,
		function_type, lang, is_active, order_index, created_at, updated_at
		FROM ai_prompts WHERE prompt_type = 'function' AND function_type = ? AND lang = ? AND is_active = 1 ORDER BY order_index, id LIMIT 1`, fn, lang)
	return scanPrompt(row)
}

// UpdatePrompt updates name, template and active flag. Selecting a prompt
// active deactivates other prompts in the same type/function/language group.
func (s *Store) UpdatePrompt(ctx context.Context, id int64, name, template string, active bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var typ, fn, lang string
	err = tx.QueryRowContext(ctx, `SELECT prompt_type, function_type, lang FROM ai_prompts WHERE id = ?`, id).Scan(&typ, &fn, &lang)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if active {
		if _, err := tx.ExecContext(ctx, `UPDATE ai_prompts SET is_active = 0, updated_at = datetime('now')
			WHERE id <> ? AND prompt_type = ? AND function_type = ? AND lang = ?`, id, typ, fn, lang); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `UPDATE ai_prompts SET prompt_name = ?, prompt_template = ?, is_active = ?, updated_at = datetime('now') WHERE id = ?`,
		name, template, boolInt(active), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// TogglePrompt flips the active flag, keeping at most one active prompt per
// group and refusing to disable the last active prompt of a group.
func (s *Store) TogglePrompt(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var typ, fn, lang string
	var active int
	err = tx.QueryRowContext(ctx, `SELECT prompt_type, function_type, lang, is_active FROM ai_prompts WHERE id = ?`, id).Scan(&typ, &fn, &lang, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if active == 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE ai_prompts SET is_active = 0, updated_at = datetime('now')
			WHERE id <> ? AND prompt_type = ? AND function_type = ? AND lang = ?`, id, typ, fn, lang); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ai_prompts SET is_active = 1, updated_at = datetime('now') WHERE id = ?`, id); err != nil {
			return err
		}
	} else {
		var others int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_prompts WHERE id <> ? AND prompt_type = ? AND function_type = ? AND lang = ? AND is_active = 1`, id, typ, fn, lang).Scan(&others); err != nil {
			return err
		}
		if others == 0 {
			return ErrLastPrompt
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ai_prompts SET is_active = 0, updated_at = datetime('now') WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// FindAIResponse looks up the newest valid cached answer for exact hashes.
func (s *Store) FindAIResponse(ctx context.Context, bookID int64, chapter int, fn, lang, inputHash, promptHash, modelName string) (*model.AIResponse, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, book_id, chapter, function_type, lang, input_hash, prompt_hash, model,
		content_md, content_html, citations_json, tokens_used, api_request_json, api_response_json, created_at
		FROM ai_responses
		WHERE book_id = ? AND chapter = ? AND function_type = ? AND lang = ? AND input_hash = ? AND prompt_hash = ? AND model = ?
		ORDER BY created_at DESC, id DESC LIMIT 1`,
		bookID, chapter, fn, lang, inputHash, promptHash, modelName)
	return scanAIResponse(row)
}

func scanAIResponse(row interface{ Scan(...any) error }) (*model.AIResponse, error) {
	var r model.AIResponse
	var created string
	err := row.Scan(&r.ID, &r.BookID, &r.Chapter, &r.FunctionType, &r.Lang, &r.InputHash, &r.PromptHash, &r.Model,
		&r.ContentMD, &r.ContentHTML, &r.CitationsJSON, &r.TokensUsed, &r.APIRequestJSON, &r.APIResponseJSON, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.CreatedAt = parseTime(created)
	return &r, nil
}

// SaveAIResponse inserts a generated response and returns its id.
func (s *Store) SaveAIResponse(ctx context.Context, r *model.AIResponse) (int64, error) {
	if r.Lang == "" {
		r.Lang = "zh"
	}
	if r.CitationsJSON == "" {
		r.CitationsJSON = "[]"
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO ai_responses
		(book_id, chapter, function_type, lang, input_hash, prompt_hash, model, content_md, content_html, citations_json, tokens_used, api_request_json, api_response_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, datetime('now'))`,
		r.BookID, r.Chapter, r.FunctionType, r.Lang, r.InputHash, r.PromptHash, r.Model, r.ContentMD, r.ContentHTML,
		r.CitationsJSON, r.TokensUsed, r.APIRequestJSON, r.APIResponseJSON)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// AIResponseByID returns one response with book metadata.
func (s *Store) AIResponseByID(ctx context.Context, id int64) (*model.AIResponse, error) {
	row := s.db.QueryRowContext(ctx, `SELECT r.id, r.book_id, r.chapter, r.function_type, r.lang, r.input_hash, r.prompt_hash, r.model,
		r.content_md, r.content_html, r.citations_json, r.tokens_used, r.api_request_json, r.api_response_json, r.created_at,
		COALESCE(b.name, ''), COALESCE(b.slug, '')
		FROM ai_responses r LEFT JOIN books b ON b.id = r.book_id WHERE r.id = ?`, id)
	var r model.AIResponse
	var created string
	err := row.Scan(&r.ID, &r.BookID, &r.Chapter, &r.FunctionType, &r.Lang, &r.InputHash, &r.PromptHash, &r.Model,
		&r.ContentMD, &r.ContentHTML, &r.CitationsJSON, &r.TokensUsed, &r.APIRequestJSON, &r.APIResponseJSON, &created,
		&r.BookName, &r.BookSlug)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.CreatedAt = parseTime(created)
	return &r, nil
}

// ListAIResponses returns paginated responses and total count, optionally
// filtered by function type and/or book slug.
func (s *Store) ListAIResponses(ctx context.Context, fn, bookSlug string, page, perPage int) ([]model.AIResponse, int, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 50
	}
	from := " FROM ai_responses r LEFT JOIN books b ON b.id = r.book_id"
	var conds []string
	var args []any
	if fn != "" {
		conds = append(conds, "r.function_type = ?")
		args = append(args, fn)
	}
	if bookSlug != "" {
		conds = append(conds, "b.slug = ?")
		args = append(args, bookSlug)
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*)"+from+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	// The admin list only renders metadata; avoid selecting the potentially
	// multi-megabyte content, citations and raw API JSON columns.
	query := `SELECT r.id, r.book_id, r.chapter, r.function_type, r.lang, r.model, r.tokens_used, r.created_at,
		COALESCE(b.name, ''), COALESCE(b.slug, '')
		` + from + where +
		` ORDER BY r.created_at DESC, r.id DESC LIMIT ? OFFSET ?`
	args = append(args, perPage, (page-1)*perPage)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []model.AIResponse
	for rows.Next() {
		var r model.AIResponse
		var created string
		if err := rows.Scan(&r.ID, &r.BookID, &r.Chapter, &r.FunctionType, &r.Lang, &r.Model, &r.TokensUsed, &created,
			&r.BookName, &r.BookSlug); err != nil {
			return nil, 0, err
		}
		r.CreatedAt = parseTime(created)
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// DeleteAIResponse deletes one row.
func (s *Store) DeleteAIResponse(ctx context.Context, id int64) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ai_responses WHERE id = ?`, id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ClearAIResponses deletes all cached responses.
func (s *Store) ClearAIResponses(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ai_responses`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// AIStats returns counts by function type.
func (s *Store) AIStats(ctx context.Context) (model.AIStats, error) {
	var st model.AIStats
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*),
		COALESCE(SUM(CASE WHEN function_type='summary' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN function_type='history' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN function_type='saints' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN function_type='prayer' THEN 1 ELSE 0 END),0)
		FROM ai_responses`).Scan(&st.Total, &st.Summary, &st.History, &st.Saints, &st.Prayer)
	return st, err
}

// AddAIUsage increments today's call count and token count.
// Deprecated: prefer ReserveAIUsage/AddAITokens for an atomic daily limit.
func (s *Store) AddAIUsage(ctx context.Context, tokens int) error {
	day := time.Now().Format("2006-01-02")
	_, err := s.db.ExecContext(ctx, `INSERT INTO ai_usage(day, calls, tokens, updated_at) VALUES (?, 1, ?, datetime('now'))
		ON CONFLICT(day) DO UPDATE SET calls = calls + 1, tokens = tokens + excluded.tokens, updated_at = datetime('now')`, day, tokens)
	return err
}

// ReserveAIUsage atomically increments the call counter for day only if it is
// below limit. A limit <= 0 means unlimited. Returns false when the limit is
// reached (no row change).
func (s *Store) ReserveAIUsage(ctx context.Context, day string, limit int) (bool, error) {
	if limit <= 0 {
		limit = 1 << 30
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO ai_usage(day, calls, tokens, updated_at)
		VALUES (?, 1, 0, datetime('now'))
		ON CONFLICT(day) DO UPDATE SET calls = calls + 1, updated_at = datetime('now')
		WHERE ai_usage.calls < ?`, day, limit)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// ReleaseAIUsage returns a previously reserved call slot (used when an upstream
// request fails before succeeding).
func (s *Store) ReleaseAIUsage(ctx context.Context, day string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE ai_usage SET calls = CASE WHEN calls > 0 THEN calls - 1 ELSE 0 END, updated_at = datetime('now') WHERE day = ?`, day)
	return err
}

// AddAITokens records token usage for day (calls are tracked by ReserveAIUsage).
func (s *Store) AddAITokens(ctx context.Context, day string, tokens int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE ai_usage SET tokens = tokens + ?, updated_at = datetime('now') WHERE day = ?`, tokens, day)
	return err
}

// BackupTo writes a consistent online SQLite backup to dest.
func (s *Store) BackupTo(ctx context.Context, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return err
	}
	if err := os.Remove(dest); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if dest == "" || strings.ContainsAny(dest, "'\x00") {
		return errors.New("invalid backup path")
	}
	_, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, dest)
	if err == nil {
		_ = os.Chmod(dest, 0o600)
	}
	return err
}

// TodayUsage returns today's AI usage, or zeros.
func (s *Store) TodayUsage(ctx context.Context) (model.UsageStats, error) {
	day := time.Now().Format("2006-01-02")
	u := model.UsageStats{Day: day}
	err := s.db.QueryRowContext(ctx, `SELECT calls, tokens FROM ai_usage WHERE day = ?`, day).Scan(&u.Calls, &u.Tokens)
	if errors.Is(err, sql.ErrNoRows) {
		return u, nil
	}
	return u, err
}

// Audit logs an admin action.
func (s *Store) Audit(ctx context.Context, action, detail, ip string) {
	_, _ = s.db.ExecContext(ctx, `INSERT INTO audit_log(action, detail, ip) VALUES (?, ?, ?)`, action, truncate(detail, 1000), ip)
}

// ListAuditLog returns paginated audit entries, newest first.
func (s *Store) ListAuditLog(ctx context.Context, page, perPage int) ([]model.AuditEntry, int, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 200 {
		perPage = 50
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_log`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, at, action, detail, ip FROM audit_log ORDER BY id DESC LIMIT ? OFFSET ?`, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.AuditEntry, 0, perPage)
	for rows.Next() {
		var e model.AuditEntry
		var at string
		if err := rows.Scan(&e.ID, &at, &e.Action, &e.Detail, &e.IP); err != nil {
			return nil, 0, err
		}
		e.At = parseTime(at)
		out = append(out, e)
	}
	return out, total, rows.Err()
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ParseCitations decodes citations_json.
func ParseCitations(s string) []model.Citation {
	var out []model.Citation
	if strings.TrimSpace(s) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(s), &out)
	return out
}

// CitationJSON encodes citations.
func CitationJSON(c []model.Citation) string {
	if c == nil {
		c = []model.Citation{}
	}
	b, _ := json.Marshal(c)
	return string(b)
}
