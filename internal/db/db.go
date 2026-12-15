// Package db opens the SQLite database and applies the embedded schema.
package db

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed seed_prompts.jsonl
var seedPromptsJSONL string

// Open opens (and creates if needed) the SQLite database at path.
func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	dsn := path + "?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_txlock=immediate"
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	sqlDB.SetMaxOpenConns(4)
	sqlDB.SetMaxIdleConns(4)
	sqlDB.SetConnMaxLifetime(0)
	if err := sqlDB.Ping(); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	return sqlDB, nil
}

// Migrate creates the schema if needed and seeds the default prompts.
// It is safe to call repeatedly.
func Migrate(ctx context.Context, sqlDB *sql.DB) error {
	for _, stmt := range schemaStatements {
		if _, err := sqlDB.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate: %w\nstatement: %s", err, stmt)
		}
	}
	return seedPrompts(ctx, sqlDB)
}

func seedPrompts(ctx context.Context, sqlDB *sql.DB) error {
	var n int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_prompts`).Scan(&n); err != nil {
		return fmt.Errorf("count prompts: %w", err)
	}
	if n > 0 {
		return nil
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, line := range strings.Split(seedPromptsJSONL, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var p struct {
			ID             int64   `json:"id"`
			PromptKey      string  `json:"prompt_key"`
			PromptName     string  `json:"prompt_name"`
			PromptType     string  `json:"prompt_type"`
			PromptTemplate string  `json:"prompt_template"`
			FunctionType   *string `json:"function_type"`
			Lang           string  `json:"lang"`
			IsActive       int     `json:"is_active"`
			OrderIndex     int     `json:"order_index"`
		}
		if err := json.Unmarshal([]byte(line), &p); err != nil {
			return fmt.Errorf("parse seed prompt: %w", err)
		}
		fn := ""
		if p.FunctionType != nil {
			fn = *p.FunctionType
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO ai_prompts
			(prompt_key, prompt_name, prompt_type, prompt_template, function_type, lang, is_active, order_index, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, datetime('now'), datetime('now'))`,
			p.PromptKey, p.PromptName, p.PromptType, p.PromptTemplate, fn, p.Lang, p.IsActive, p.OrderIndex)
		if err != nil {
			return fmt.Errorf("insert seed prompt %s: %w", p.PromptKey, err)
		}
	}
	return tx.Commit()
}

var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS translations (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		code TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		lang TEXT NOT NULL DEFAULT 'zh',
		copyright_holder TEXT NOT NULL DEFAULT '',
		license TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT (datetime('now'))
	)`,
	`CREATE TABLE IF NOT EXISTS books (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		slug TEXT NOT NULL UNIQUE,
		code TEXT NOT NULL DEFAULT '',
		name TEXT NOT NULL,
		testament TEXT NOT NULL CHECK (testament IN ('旧约','新约')),
		category TEXT NOT NULL DEFAULT '',
		order_index INTEGER NOT NULL DEFAULT 0,
		chapter_count INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL DEFAULT (datetime('now'))
	)`,
	`CREATE TABLE IF NOT EXISTS verses (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		translation_id INTEGER NOT NULL REFERENCES translations(id) ON DELETE CASCADE,
		book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
		chapter INTEGER NOT NULL,
		verse_ref TEXT NOT NULL DEFAULT '',
		line_index INTEGER NOT NULL,
		type TEXT NOT NULL DEFAULT 'verse' CHECK (type IN ('verse','note')),
		text TEXT NOT NULL,
		content_hash TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT (datetime('now')),
		UNIQUE (translation_id, book_id, chapter, line_index)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_verses_book_chapter ON verses(book_id, chapter, line_index)`,
	`CREATE TABLE IF NOT EXISTS ai_prompts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		prompt_key TEXT NOT NULL UNIQUE,
		prompt_name TEXT NOT NULL,
		prompt_type TEXT NOT NULL CHECK (prompt_type IN ('system','function')),
		prompt_template TEXT NOT NULL,
		function_type TEXT NOT NULL DEFAULT '',
		lang TEXT NOT NULL DEFAULT 'zh',
		is_active INTEGER NOT NULL DEFAULT 1,
		order_index INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL DEFAULT (datetime('now')),
		updated_at TEXT NOT NULL DEFAULT (datetime('now'))
	)`,
	`CREATE INDEX IF NOT EXISTS idx_ai_prompts_lookup ON ai_prompts(prompt_type, function_type, lang, is_active)`,
	`CREATE TABLE IF NOT EXISTS ai_responses (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		book_id INTEGER NOT NULL,
		chapter INTEGER NOT NULL,
		function_type TEXT NOT NULL,
		lang TEXT NOT NULL DEFAULT 'zh',
		input_hash TEXT NOT NULL,
		prompt_hash TEXT NOT NULL,
		model TEXT NOT NULL,
		content_md TEXT NOT NULL,
		content_html TEXT NOT NULL,
		citations_json TEXT NOT NULL DEFAULT '[]',
		tokens_used INTEGER NOT NULL DEFAULT 0,
		api_request_json TEXT NOT NULL DEFAULT '',
		api_response_json TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT (datetime('now'))
	)`,
	`CREATE INDEX IF NOT EXISTS idx_ai_responses_lookup ON ai_responses(book_id, chapter, function_type, lang, input_hash, prompt_hash, created_at)`,
	`CREATE INDEX IF NOT EXISTS idx_ai_responses_created ON ai_responses(created_at DESC)`,
	`CREATE TABLE IF NOT EXISTS ai_usage (
		day TEXT PRIMARY KEY,
		calls INTEGER NOT NULL DEFAULT 0,
		tokens INTEGER NOT NULL DEFAULT 0,
		updated_at TEXT NOT NULL DEFAULT (datetime('now'))
	)`,
	`CREATE TABLE IF NOT EXISTS audit_log (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		at TEXT NOT NULL DEFAULT (datetime('now')),
		action TEXT NOT NULL,
		detail TEXT NOT NULL DEFAULT '',
		ip TEXT NOT NULL DEFAULT ''
	)`,
}
