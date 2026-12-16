package db

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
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

var legacyOriginalPromptKeys = []string{
	"system_default_zh_original",
	"summary_zh_original",
	"history_zh_original",
	"saints_zh_original",
	"prayer_zh_original",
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

func hasMigration(ctx context.Context, sqlDB *sql.DB, name string) (bool, error) {
	var n int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE name = ?`, name).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// migrateLegacyPrompts inserts the user's original prompt (the four full
// function prompts plus the original short system prompt) once as ordinary
// inactive prompt variants, and removes the intermediate split version
// ("原版/精简前") that was mistakenly added as a separate preserved set.
func migrateLegacyPrompts(ctx context.Context, sqlDB *sql.DB) error {
	doneV1, err := hasMigration(ctx, sqlDB, "legacy_prompts_v1")
	if err != nil {
		return fmt.Errorf("check legacy prompt migration: %w", err)
	}
	doneV2, err := hasMigration(ctx, sqlDB, "legacy_prompts_cleanup_v2")
	if err != nil {
		return fmt.Errorf("check legacy prompt cleanup: %w", err)
	}
	if doneV1 && doneV2 {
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
	if !doneV1 {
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
	}
	if !doneV2 {
		for _, key := range legacyOriginalPromptKeys {
			if _, err := tx.ExecContext(ctx, `DELETE FROM ai_prompts WHERE prompt_key = ?`, key); err != nil {
				return fmt.Errorf("remove intermediate prompt %s: %w", key, err)
			}
		}
		// Repair any already-inserted initial variants that an earlier migration
		// stripped back to body-only templates; preserve their active state.
		for _, p := range prompts {
			var id int64
			err := tx.QueryRowContext(ctx, `SELECT id FROM ai_prompts WHERE prompt_key = ?`, p.PromptKey).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				if _, err := tx.ExecContext(ctx, `INSERT INTO ai_prompts
					(prompt_key, prompt_name, prompt_type, prompt_template, function_type, lang, is_active, order_index, created_at, updated_at)
					VALUES (?, ?, ?, ?, ?, 'zh', 0, ?, datetime('now'), datetime('now'))`,
					p.PromptKey, p.PromptName, p.PromptType, p.Template, p.FunctionType, p.OrderIndex); err != nil {
					return fmt.Errorf("insert legacy prompt %s: %w", p.PromptKey, err)
				}
				continue
			}
			if err != nil {
				return fmt.Errorf("load legacy prompt %s: %w", p.PromptKey, err)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE ai_prompts
				SET prompt_name = ?, prompt_type = ?, prompt_template = ?, function_type = ?, lang = 'zh', order_index = ?, updated_at = datetime('now')
				WHERE id = ?`,
				p.PromptName, p.PromptType, p.Template, p.FunctionType, p.OrderIndex, id); err != nil {
				return fmt.Errorf("repair legacy prompt %s: %w", p.PromptKey, err)
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES ('legacy_prompts_cleanup_v2')`); err != nil {
			return fmt.Errorf("record legacy prompt cleanup: %w", err)
		}
	}
	return tx.Commit()
}
