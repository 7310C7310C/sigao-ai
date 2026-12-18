package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrLastPrompt is returned when an operation would leave a prompt group with
// no active/remaining prompt.
var ErrLastPrompt = errors.New("每个功能至少保留一个提示词")

// SetPromptActive selects id as the active prompt for its type/function/lang
// group and deactivates the other prompts in that group atomically.
func (s *Store) SetPromptActive(ctx context.Context, id int64) error {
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
	if _, err := tx.ExecContext(ctx, `UPDATE ai_prompts SET is_active = 0, updated_at = datetime('now')
		WHERE id <> ? AND prompt_type = ? AND function_type = ? AND lang = ?`, id, typ, fn, lang); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ai_prompts SET is_active = 1, updated_at = datetime('now') WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateFunctionPrompt inserts a new prompt variant for one of the four AI
// functions. When active is true it becomes the single active prompt for that
// function/language.
func (s *Store) CreateFunctionPrompt(ctx context.Context, functionType, name, template string, active bool) (int64, error) {
	return s.createPrompt(ctx, "function", functionType, name, template, active)
}

// CreateSystemPrompt inserts a new system prompt variant shared by all four AI
// functions. When active is true it becomes the single active system prompt.
func (s *Store) CreateSystemPrompt(ctx context.Context, name, template string, active bool) (int64, error) {
	return s.createPrompt(ctx, "system", "", name, template, active)
}

func (s *Store) createPrompt(ctx context.Context, promptType, functionType, name, template string, active bool) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if active {
		if _, err := tx.ExecContext(ctx, `UPDATE ai_prompts SET is_active = 0, updated_at = datetime('now')
			WHERE prompt_type = ? AND function_type = ? AND lang = 'zh'`, promptType, functionType); err != nil {
			return 0, err
		}
	}
	var order int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(order_index), 0) + 1 FROM ai_prompts
		WHERE prompt_type = ? AND function_type = ? AND lang = 'zh'`, promptType, functionType).Scan(&order); err != nil {
		return 0, err
	}
	keyPrefix := functionType
	if promptType == "system" {
		keyPrefix = "system"
	}
	key := fmt.Sprintf("%s_zh_%d", keyPrefix, time.Now().UnixNano())
	res, err := tx.ExecContext(ctx, `INSERT INTO ai_prompts
		(prompt_key, prompt_name, prompt_type, prompt_template, function_type, lang, is_active, order_index, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 'zh', ?, ?, datetime('now'), datetime('now'))`,
		key, name, promptType, template, functionType, boolInt(active), order)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// DeletePrompt removes a prompt. At least one prompt must remain in its group;
// if it was active, another prompt in the group is selected automatically.
func (s *Store) DeletePrompt(ctx context.Context, id int64) error {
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
	var total int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_prompts WHERE prompt_type = ? AND function_type = ? AND lang = ?`, typ, fn, lang).Scan(&total); err != nil {
		return err
	}
	if total <= 1 {
		return ErrLastPrompt
	}
	if active != 0 {
		var nextID int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM ai_prompts
			WHERE prompt_type = ? AND function_type = ? AND lang = ? AND id <> ?
			ORDER BY order_index, id LIMIT 1`, typ, fn, lang, id).Scan(&nextID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrLastPrompt
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ai_prompts SET is_active = 1, updated_at = datetime('now') WHERE id = ?`, nextID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM ai_prompts WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}
