package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/7310C7310C/sigao-ai/internal/model"
)

// PromptSets lists saved prompt sets in creation order.
func (s *Store) PromptSets(ctx context.Context) ([]model.PromptSet, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, set_key, set_name, system_template, summary_template,
		history_template, saints_template, prayer_template, created_at, updated_at
		FROM ai_prompt_sets ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.PromptSet
	for rows.Next() {
		var p model.PromptSet
		var created, updated string
		if err := rows.Scan(&p.ID, &p.Key, &p.Name, &p.SystemTemplate, &p.SummaryTemplate,
			&p.HistoryTemplate, &p.SaintsTemplate, &p.PrayerTemplate, &created, &updated); err != nil {
			return nil, err
		}
		p.CreatedAt = parseTime(created)
		p.UpdatedAt = parseTime(updated)
		out = append(out, p)
	}
	return out, rows.Err()
}

// ApplyPromptSet makes the named set active for the system prompt and all four
// functions. It creates/updates deterministic prompt rows for the set (never
// deleting user-created prompts) and deactivates other prompts in each group.
func (s *Store) ApplyPromptSet(ctx context.Context, key string) (*model.PromptSet, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var set model.PromptSet
	var created, updated string
	err = tx.QueryRowContext(ctx, `SELECT id, set_key, set_name, system_template, summary_template,
		history_template, saints_template, prayer_template, created_at, updated_at
		FROM ai_prompt_sets WHERE set_key = ?`, key).Scan(
		&set.ID, &set.Key, &set.Name, &set.SystemTemplate, &set.SummaryTemplate,
		&set.HistoryTemplate, &set.SaintsTemplate, &set.PrayerTemplate, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	set.CreatedAt = parseTime(created)
	set.UpdatedAt = parseTime(updated)

	sysKey := "set_" + set.Key + "_system"
	sysName := "默认系统提示词 · " + set.Name
	if err := upsertSetPrompt(ctx, tx, sysKey, sysName, "system", "", set.SystemTemplate); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ai_prompts SET is_active = 0, updated_at = datetime('now')
		WHERE prompt_type = 'system' AND lang = 'zh' AND prompt_key <> ?`, sysKey); err != nil {
		return nil, err
	}

	functions := []struct {
		fn   string
		tmpl string
	}{
		{"summary", set.SummaryTemplate},
		{"history", set.HistoryTemplate},
		{"saints", set.SaintsTemplate},
		{"prayer", set.PrayerTemplate},
	}
	for _, f := range functions {
		pKey := "set_" + set.Key + "_" + f.fn
		pName := model.FunctionName(f.fn) + " · " + set.Name
		if err := upsertSetPrompt(ctx, tx, pKey, pName, "function", f.fn, f.tmpl); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ai_prompts SET is_active = 0, updated_at = datetime('now')
			WHERE prompt_type = 'function' AND function_type = ? AND lang = 'zh' AND prompt_key <> ?`, f.fn, pKey); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &set, nil
}

func upsertSetPrompt(ctx context.Context, tx *sql.Tx, key, name, promptType, functionType, template string) error {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM ai_prompts WHERE prompt_key = ?`, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = tx.ExecContext(ctx, `INSERT INTO ai_prompts
			(prompt_key, prompt_name, prompt_type, prompt_template, function_type, lang, is_active, order_index, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 'zh', 1, 0, datetime('now'), datetime('now'))`,
			key, name, promptType, template, functionType)
		return err
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE ai_prompts
		SET prompt_name = ?, prompt_type = ?, prompt_template = ?, function_type = ?, lang = 'zh', is_active = 1, updated_at = datetime('now')
		WHERE id = ?`, name, promptType, template, functionType, id)
	if err != nil {
		return fmt.Errorf("update set prompt %s: %w", key, err)
	}
	return nil
}
