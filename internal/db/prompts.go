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

const (
	sigaoTermsPromptKey       = "system_sigao_terms_zh"
	sigaoTermsPromptMigration = "sigao_terms_system_prompt_v1"
)

// previousLeanSystemPrompt is the first lean prompt (239 chars) before the
// citation instruction was added.
const previousLeanSystemPrompt = `你是一位熟悉天主教教理与思高圣经（中国译本）的平信徒读经陪伴者。语气温和、克制、清楚，不居高临下，也不说教。
1. 只依据所给经文、天主教教理与可靠的教会传统回答；不确定或教会没有明确教导时直接说明，不编造圣人语录、文献或历史细节。
2. 人名、地名、书名使用思高圣经译名，并先沿用所给经文中的称呼。
3. 使用简体中文，段落简短，适合手机阅读；不使用表格。
4. 不以权威口吻替读者作良心判断；遇到伦理或牧灵疑虑时，建议咨询神父或教会牧者。
固定开头由系统添加，不要自行输出。`

// legacySharedSystemPrompt is the original common block that used to be
// duplicated at the top of all four function prompts.
const legacySharedSystemPrompt = `你是一位精通天主教教理和思高圣经（中国译本）的灵修导师。
1. 你的回答的开头总是：以下回答由 Magisterium AI 提供，严格依据《天主教教理》和教会权威文件，但不能取代神父或教会训导权，如有疑问请咨询教会牧者。
2. 在讲述任何人名、地名、书名时，请先取自于我给出的经文，保持其原文中的称呼。原文以外的任何人名、地名、书名请务必检查是不是中国天主教、思高圣经的正规译词！即你的措辞务必要基于中国天主教、思高圣经的译词，如：玛利亚（天主教的译词，正确），马利亚（新教的译词，错误）、梅瑟（天主教的译词，正确），摩西（新教的译词，错误），等等。
3. 不以表格形式展示内容。`

var legacyDefaultFunctionBodies = map[string]string{
	"history_zh": `请介绍以下经文的历史背景：

{verses}

包括：
- 当时的地理、社会、政治、宗教环境（如适用）
- 经文中出现的所有人物的人物背景和人物关系（如适用）
- 写作年代和作者背景（如适用，100 字以内）`,
	"prayer_zh": `基于以下经文，请提供祈祷指引：

{verses}

风格：
- 提供结构化的“阅读、默想、祈祷、默观”指引`,
	"saints_zh": `请引用教父、圣人、圣师、教宗等对以下经文的诠释或相关教导，按不同人物列出：

{verses}`,
	"summary_zh": `三百字以下总结以下经文：

{verses}`,
}

func normalizePromptText(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

// migratePromptDefaults upgrades known legacy default prompt templates (the
// original default system prompt and the duplicated persona in the four
// function prompts) without changing any prompt's active state or touching
// custom prompts. It is idempotent and must run after seedPrompts.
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
	err = sqlDB.QueryRowContext(ctx, `SELECT id, prompt_template FROM ai_prompts
		WHERE prompt_key = 'system_default_zh' AND prompt_type = 'system' AND lang = ? LIMIT 1`, sysSeed.Lang).Scan(&sysID, &sysTemplate)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// The legacy default row may have been intentionally deleted; do not
		// resurrect it now that a newer system prompt version exists.
	case err != nil:
		return fmt.Errorf("load default system prompt: %w", err)
	default:
		existing := normalizePromptText(sysTemplate)
		next := existing
		trimmed := strings.TrimSpace(existing)
		if trimmed == "" || trimmed == legacySystemPrompt || trimmed == strings.TrimSpace(legacySharedSystemPrompt) || trimmed == strings.TrimSpace(previousLeanSystemPrompt) {
			next = shared
		}
		if next != existing {
			if _, err := sqlDB.ExecContext(ctx, `UPDATE ai_prompts
				SET prompt_template = ?, updated_at = datetime('now') WHERE id = ?`, next, sysID); err != nil {
				return fmt.Errorf("upgrade legacy default system prompt: %w", err)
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
		want, isDefault := desired[key]
		if !isDefault {
			// Preserve user/custom prompts (including preserved original variants)
			// exactly as stored; this migration only upgrades the default prompts.
			continue
		}
		norm := normalizePromptText(template)
		body := norm
		if strings.HasPrefix(norm, legacySharedSystemPrompt) {
			body = strings.TrimSpace(strings.TrimPrefix(norm, legacySharedSystemPrompt))
		}
		next := body
		if body == legacyDefaultFunctionBodies[key] {
			next = normalizePromptText(want.PromptTemplate)
		}
		if next != norm {
			updates = append(updates, update{id: id, key: key, content: next})
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate function prompts: %w", err)
	}
	for _, u := range updates {
		if _, err := sqlDB.ExecContext(ctx, `UPDATE ai_prompts
			SET prompt_template = ?, updated_at = datetime('now') WHERE id = ?`, u.content, u.id); err != nil {
			return fmt.Errorf("migrate prompt %s: %w", u.key, err)
		}
	}
	return nil
}

// migrateSigaoTermsSystemPrompt adds the new 思高用语 system prompt version
// once and activates it, leaving the previous system prompt row preserved but
// inactive. A schema_migrations marker ensures later admin changes (editing,
// switching, deactivating, or deleting the new prompt) are never overwritten
// on restart/build.
func migrateSigaoTermsSystemPrompt(ctx context.Context, sqlDB *sql.DB) error {
	done, err := hasMigration(ctx, sqlDB, sigaoTermsPromptMigration)
	if err != nil {
		return fmt.Errorf("check sigao terms prompt migration: %w", err)
	}
	if done {
		return nil
	}
	seeds, err := parseSeedPrompts()
	if err != nil {
		return err
	}
	var target *seedPrompt
	for i := range seeds {
		if seeds[i].PromptKey == sigaoTermsPromptKey {
			target = &seeds[i]
			break
		}
	}
	if target == nil || target.PromptType != "system" {
		return fmt.Errorf("seed prompt %s missing or not system", sigaoTermsPromptKey)
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE ai_prompts
		SET is_active = 0, updated_at = datetime('now')
		WHERE prompt_type = 'system' AND lang = ? AND prompt_key <> ?`, target.Lang, target.PromptKey); err != nil {
		return fmt.Errorf("deactivate old system prompts: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ai_prompts
		(prompt_key, prompt_name, prompt_type, prompt_template, function_type, lang, is_active, order_index, created_at, updated_at)
		VALUES (?, ?, 'system', ?, '', ?, 1, ?, datetime('now'), datetime('now'))
		ON CONFLICT(prompt_key) DO UPDATE SET
			prompt_name = excluded.prompt_name,
			prompt_type = 'system',
			prompt_template = excluded.prompt_template,
			function_type = '',
			lang = excluded.lang,
			is_active = 1,
			order_index = excluded.order_index,
			updated_at = datetime('now')`,
		target.PromptKey, target.PromptName, normalizePromptText(target.PromptTemplate), target.Lang, target.OrderIndex); err != nil {
		return fmt.Errorf("activate sigao terms system prompt: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES (?)`, sigaoTermsPromptMigration); err != nil {
		return fmt.Errorf("record sigao terms prompt migration: %w", err)
	}
	return tx.Commit()
}
