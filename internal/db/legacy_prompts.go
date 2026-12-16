package db

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed legacy_prompts.jsonl
var legacyPromptsJSONL string

type legacyPrompt struct {
	PromptKey    string `json:"prompt_key"`
	PromptName   string `json:"prompt_name"`
	PromptType   string `json:"prompt_type"`
	FunctionType string `json:"function_type"`
	Template     string `json:"template"`
	OrderIndex   int    `json:"order_index"`
}

func parseLegacyPrompts() ([]legacyPrompt, error) {
	var out []legacyPrompt
	for _, line := range splitPromptLines(legacyPromptsJSONL) {
		var p legacyPrompt
		if err := json.Unmarshal([]byte(line), &p); err != nil {
			return nil, fmt.Errorf("parse legacy prompt: %w", err)
		}
		out = append(out, p)
	}
	return out, nil
}

func splitPromptLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == '\n' {
			line := s[start:i]
			if len(line) > 0 && line[len(line)-1] == '\r' {
				line = line[:len(line)-1]
			}
			if len(line) > 0 {
				out = append(out, line)
			}
			start = i + 1
		}
	}
	return out
}

// migrateLegacyPrompts adds the preserved original prompt variants as ordinary
// inactive prompts once, converts/drops the temporary prompt-set table if it
// exists, and records a migration marker so later deletions are not undone on
// restart.
func migrateLegacyPrompts(ctx context.Context, sqlDB *sql.DB) error {
	var done int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE name = 'legacy_prompts_v1'`).Scan(&done); err != nil {
		return fmt.Errorf("check legacy prompt migration: %w", err)
	}
	if done > 0 {
		return nil
	}
	prompts, err := parseLegacyPrompts()
	if err != nil {
		return err
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, p := range prompts {
		if _, err := tx.ExecContext(ctx, `INSERT INTO ai_prompts
			(prompt_key, prompt_name, prompt_type, prompt_template, function_type, lang, is_active, order_index, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 'zh', 0, ?, datetime('now'), datetime('now'))
			ON CONFLICT(prompt_key) DO NOTHING`,
			p.PromptKey, p.PromptName, p.PromptType, p.Template, p.FunctionType, p.OrderIndex); err != nil {
			return fmt.Errorf("insert legacy prompt %s: %w", p.PromptKey, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS ai_prompt_sets`); err != nil {
		return fmt.Errorf("drop temporary prompt sets table: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES ('legacy_prompts_v1')`); err != nil {
		return fmt.Errorf("record legacy prompt migration: %w", err)
	}
	return tx.Commit()
}
