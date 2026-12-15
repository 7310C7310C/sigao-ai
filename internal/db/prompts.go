package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// seedPrompt is one row from seed_prompts.jsonl.
type seedPrompt struct {
	PromptKey      string  `json:"prompt_key"`
	PromptName     string  `json:"prompt_name"`
	PromptType     string  `json:"prompt_type"`
	PromptTemplate string  `json:"prompt_template"`
	FunctionType   *string `json:"function_type"`
	Lang           string  `json:"lang"`
	IsActive       int     `json:"is_active"`
	OrderIndex     int     `json:"order_index"`
}

func (p seedPrompt) functionType() string {
	if p.FunctionType == nil {
		return ""
	}
	return *p.FunctionType
}

func parseSeedPrompts() ([]seedPrompt, error) {
	var out []seedPrompt
	for _, line := range strings.Split(seedPromptsJSONL, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var p seedPrompt
		if err := json.Unmarshal([]byte(line), &p); err != nil {
			return nil, fmt.Errorf("parse seed prompt: %w", err)
		}
		out = append(out, p)
	}
	return out, nil
}

const legacySystemPrompt = "你是一位精通天主教教理和思高圣经的灵修导师。"

func normalizePromptText(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

// migratePromptDefaults upgrades the original seed where the default system
// prompt was inactive and the shared persona/rules were duplicated inside each
// of the four function prompts. It only strips the exact shared prefix, leaves
// custom prompts and bodies intact, activates the default system prompt, and is
// idempotent. New databases are seeded in the correct split form and pass
// through unchanged.
func migratePromptDefaults(ctx context.Context, sqlDB *sql.DB) error {
	seeds, err := parseSeedPrompts()
	if err != nil {
		return err
	}
	desired := make(map[string]seedPrompt, len(seeds))
	for _, p := range seeds {
		desired[p.PromptKey] = p
	}
	sysSeed, ok := desired["system_default_zh"]
	if !ok {
		return nil
	}
	shared := normalizePromptText(sysSeed.PromptTemplate)

	var sysID int64
	var sysTemplate string
	var sysActive int
	err = sqlDB.QueryRowContext(ctx, `SELECT id, prompt_template, is_active FROM ai_prompts
		WHERE prompt_type = 'system' AND lang = ? ORDER BY order_index, id LIMIT 1`, sysSeed.Lang).Scan(&sysID, &sysTemplate, &sysActive)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = sqlDB.ExecContext(ctx, `INSERT INTO ai_prompts
			(prompt_key, prompt_name, prompt_type, prompt_template, function_type, lang, is_active, order_index, created_at, updated_at)
			VALUES (?, ?, 'system', ?, '', ?, 1, ?, datetime('now'), datetime('now'))`,
			sysSeed.PromptKey, sysSeed.PromptName, shared, sysSeed.Lang, sysSeed.OrderIndex)
		if err != nil {
			return fmt.Errorf("insert default system prompt: %w", err)
		}
	case err != nil:
		return fmt.Errorf("load default system prompt: %w", err)
	default:
		existing := normalizePromptText(sysTemplate)
		next := existing
		if strings.TrimSpace(existing) == "" || strings.TrimSpace(existing) == legacySystemPrompt {
			next = shared
		}
		if next != existing || sysActive != 1 {
			if _, err := sqlDB.ExecContext(ctx, `UPDATE ai_prompts
				SET prompt_template = ?, is_active = 1, updated_at = datetime('now') WHERE id = ?`, next, sysID); err != nil {
				return fmt.Errorf("activate default system prompt: %w", err)
			}
		}
	}

	rows, err := sqlDB.QueryContext(ctx, `SELECT id, prompt_key, prompt_template FROM ai_prompts
		WHERE prompt_type = 'function' AND lang = ?`, sysSeed.Lang)
	if err != nil {
		return fmt.Errorf("load function prompts: %w", err)
	}
	defer rows.Close()
	type update struct {
		id      int64
		key     string
		content string
	}
	var updates []update
	for rows.Next() {
		var id int64
		var key, template string
		if err := rows.Scan(&id, &key, &template); err != nil {
			return fmt.Errorf("scan function prompt: %w", err)
		}
		norm := normalizePromptText(template)
		if !strings.HasPrefix(norm, shared) {
			continue
		}
		body := strings.TrimSpace(strings.TrimPrefix(norm, shared))
		if body == "" || body == norm {
			continue
		}
		updates = append(updates, update{id: id, key: key, content: body})
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate function prompts: %w", err)
	}
	for _, u := range updates {
		if _, err := sqlDB.ExecContext(ctx, `UPDATE ai_prompts
			SET prompt_template = ?, updated_at = datetime('now') WHERE id = ?`, u.content, u.id); err != nil {
			return fmt.Errorf("split legacy prompt %s: %w", u.key, err)
		}
	}
	return nil
}
