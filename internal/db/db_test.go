package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := Migrate(context.Background(), db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func TestSeedPromptsSplitSystemAndFunctions(t *testing.T) {
	sqlDB := openTestDB(t)
	seeds, err := parseSeedPrompts()
	if err != nil {
		t.Fatalf("parse seeds: %v", err)
	}
	desired := map[string]string{}
	for _, p := range seeds {
		desired[p.PromptKey] = normalizePromptText(p.PromptTemplate)
	}
	var active int
	var system string
	if err := sqlDB.QueryRow(`SELECT is_active, prompt_template FROM ai_prompts WHERE prompt_key = ?`, sigaoTermsPromptKey).Scan(&active, &system); err != nil {
		t.Fatalf("query active system prompt: %v", err)
	}
	if active != 1 {
		t.Errorf("new system prompt active = %d, want 1", active)
	}
	if normalizePromptText(system) != desired[sigaoTermsPromptKey] {
		t.Errorf("new system prompt template mismatch")
	}
	if err := sqlDB.QueryRow(`SELECT is_active, prompt_template FROM ai_prompts WHERE prompt_key = 'system_default_zh'`).Scan(&active, &system); err != nil {
		t.Fatalf("query old system prompt: %v", err)
	}
	if active != 0 {
		t.Errorf("old system prompt active = %d, want 0", active)
	}
	if normalizePromptText(system) != desired["system_default_zh"] {
		t.Errorf("old system prompt template mismatch")
	}
	var activeSystems int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM ai_prompts WHERE prompt_type = 'system' AND lang = 'zh' AND is_active = 1`).Scan(&activeSystems); err != nil {
		t.Fatal(err)
	}
	if activeSystems != 1 {
		t.Errorf("active system prompts = %d, want 1", activeSystems)
	}
	shared := desired["system_default_zh"]
	for _, key := range []string{"summary_zh", "history_zh", "saints_zh", "prayer_zh"} {
		var template string
		if err := sqlDB.QueryRow(`SELECT prompt_template FROM ai_prompts WHERE prompt_key = ?`, key).Scan(&template); err != nil {
			t.Fatalf("query %s: %v", key, err)
		}
		norm := normalizePromptText(template)
		if strings.Contains(norm, shared) || strings.Contains(norm, "你是一位精通天主教教理") {
			t.Errorf("%s still contains shared persona: %q", key, norm)
		}
		if norm != desired[key] {
			t.Errorf("%s template = %q, want %q", key, norm, desired[key])
		}
	}
}

func TestMigrateLegacyPromptDuplication(t *testing.T) {
	sqlDB := openTestDB(t)
	seeds, err := parseSeedPrompts()
	if err != nil {
		t.Fatalf("parse seeds: %v", err)
	}
	desired := map[string]string{}
	for _, p := range seeds {
		desired[p.PromptKey] = normalizePromptText(p.PromptTemplate)
	}
	shared := desired["system_default_zh"]
	if _, err := sqlDB.Exec(`UPDATE ai_prompts SET prompt_template = ?, is_active = 0 WHERE prompt_key = 'system_default_zh'`, legacySharedSystemPrompt); err != nil {
		t.Fatalf("make legacy system prompt: %v", err)
	}
	for _, key := range []string{"summary_zh", "history_zh", "saints_zh", "prayer_zh"} {
		legacy := legacySharedSystemPrompt + "\n\n" + desired[key]
		if _, err := sqlDB.Exec(`UPDATE ai_prompts SET prompt_template = ? WHERE prompt_key = ?`, legacy, key); err != nil {
			t.Fatalf("make legacy %s: %v", key, err)
		}
	}
	if err := Migrate(context.Background(), sqlDB); err != nil {
		t.Fatalf("migrate legacy: %v", err)
	}
	var active int
	var system string
	if err := sqlDB.QueryRow(`SELECT is_active, prompt_template FROM ai_prompts WHERE prompt_key = 'system_default_zh'`).Scan(&active, &system); err != nil {
		t.Fatalf("query old system: %v", err)
	}
	if active != 0 || normalizePromptText(system) != shared {
		t.Errorf("old system not migrated while staying inactive: active=%d template=%q", active, system)
	}
	var newActive int
	if err := sqlDB.QueryRow(`SELECT is_active FROM ai_prompts WHERE prompt_key = ?`, sigaoTermsPromptKey).Scan(&newActive); err != nil || newActive != 1 {
		t.Errorf("new system prompt should stay active after legacy migration: active=%d err=%v", newActive, err)
	}
	for _, key := range []string{"summary_zh", "history_zh", "saints_zh", "prayer_zh"} {
		var template string
		if err := sqlDB.QueryRow(`SELECT prompt_template FROM ai_prompts WHERE prompt_key = ?`, key).Scan(&template); err != nil {
			t.Fatalf("query %s: %v", key, err)
		}
		if normalizePromptText(template) != desired[key] {
			t.Errorf("%s not split: %q", key, template)
		}
	}
	// Idempotent: a second pass must not alter the cleaned templates.
	if err := Migrate(context.Background(), sqlDB); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
}

func TestMigrateCurrentDefaultPromptsToLean(t *testing.T) {
	sqlDB := openTestDB(t)
	seeds, err := parseSeedPrompts()
	if err != nil {
		t.Fatalf("parse seeds: %v", err)
	}
	desired := map[string]string{}
	for _, p := range seeds {
		desired[p.PromptKey] = normalizePromptText(p.PromptTemplate)
	}
	if _, err := sqlDB.Exec(`UPDATE ai_prompts SET prompt_template = ?, is_active = 1 WHERE prompt_key = 'system_default_zh'`, legacySharedSystemPrompt); err != nil {
		t.Fatalf("set old shared system: %v", err)
	}
	for _, key := range []string{"summary_zh", "history_zh", "saints_zh", "prayer_zh"} {
		if _, err := sqlDB.Exec(`UPDATE ai_prompts SET prompt_template = ? WHERE prompt_key = ?`, legacyDefaultFunctionBodies[key], key); err != nil {
			t.Fatalf("set old body %s: %v", key, err)
		}
	}
	// A custom prompt must remain untouched.
	if _, err := sqlDB.Exec(`INSERT INTO ai_prompts (prompt_key, prompt_name, prompt_type, prompt_template, function_type, lang, is_active, order_index) VALUES ('summary_custom', '自定义', 'function', ?, 'summary', 'zh', 0, 99)`, "我的自定义提示 {verses}"); err != nil {
		t.Fatalf("insert custom: %v", err)
	}
	if err := Migrate(context.Background(), sqlDB); err != nil {
		t.Fatalf("migrate current defaults: %v", err)
	}
	var system string
	if err := sqlDB.QueryRow(`SELECT prompt_template FROM ai_prompts WHERE prompt_key = 'system_default_zh'`).Scan(&system); err != nil {
		t.Fatalf("query system: %v", err)
	}
	if normalizePromptText(system) != desired["system_default_zh"] {
		t.Errorf("system prompt not updated to lean version")
	}
	for _, key := range []string{"summary_zh", "history_zh", "saints_zh", "prayer_zh"} {
		var template string
		if err := sqlDB.QueryRow(`SELECT prompt_template FROM ai_prompts WHERE prompt_key = ?`, key).Scan(&template); err != nil {
			t.Fatalf("query %s: %v", key, err)
		}
		if normalizePromptText(template) != desired[key] {
			t.Errorf("%s not updated to lean body: %q", key, template)
		}
	}
	var custom string
	if err := sqlDB.QueryRow(`SELECT prompt_template FROM ai_prompts WHERE prompt_key = 'summary_custom'`).Scan(&custom); err != nil {
		t.Fatalf("query custom: %v", err)
	}
	if custom != "我的自定义提示 {verses}" {
		t.Errorf("custom prompt overwritten: %q", custom)
	}
}

func TestMigrateLegacyPromptRowsOnceAndDropSets(t *testing.T) {
	sqlDB, err := Open(filepath.Join(t.TempDir(), "legacy-prompts.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer sqlDB.Close()
	// Simulate an installation that still has the temporary prompt-sets table.
	if _, err := sqlDB.Exec(`CREATE TABLE ai_prompt_sets (id INTEGER PRIMARY KEY, set_key TEXT)`); err != nil {
		t.Fatalf("create old sets table: %v", err)
	}
	if err := Migrate(context.Background(), sqlDB); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var tableN int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='ai_prompt_sets'`).Scan(&tableN); err != nil {
		t.Fatal(err)
	}
	if tableN != 0 {
		t.Error("old ai_prompt_sets table was not dropped")
	}
	check := func(key, wantPrefix string, wantActive int) {
		t.Helper()
		var tmpl string
		var active int
		if err := sqlDB.QueryRow(`SELECT prompt_template, is_active FROM ai_prompts WHERE prompt_key = ?`, key).Scan(&tmpl, &active); err != nil {
			t.Fatalf("legacy prompt %s missing: %v", key, err)
		}
		if active != wantActive {
			t.Errorf("%s active=%d, want %d", key, active, wantActive)
		}
		if !strings.HasPrefix(tmpl, wantPrefix) {
			t.Errorf("%s template prefix mismatch: %q", key, tmpl[:min(len(tmpl), 60)])
		}
	}
	check("system_default_zh_initial", "你是一位精通天主教教理和思高圣经的灵修导师。", 0)
	check("summary_zh_initial", "你是一位精通天主教教理和思高圣经（中国译本）的灵修导师。", 0)
	check("prayer_zh_initial", "你是一位精通天主教教理和思高圣经（中国译本）的灵修导师。", 0)
	// A second migrate (service startup/build) must not strip the preserved
	// original full function templates back to body-only versions.
	if err := Migrate(context.Background(), sqlDB); err != nil {
		t.Fatalf("second migrate before deletion: %v", err)
	}
	check("summary_zh_initial", "你是一位精通天主教教理和思高圣经（中国译本）的灵修导师。", 0)
	// The intermediate split variant must not exist.
	var originalN int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM ai_prompts WHERE prompt_key LIKE '%\_original' ESCAPE '\'`).Scan(&originalN); err != nil {
		t.Fatal(err)
	}
	if originalN != 0 {
		t.Errorf("intermediate original prompt rows remain: %d", originalN)
	}
	// Deleted legacy prompt must stay deleted after a restart/migrate (marker).
	if _, err := sqlDB.Exec(`DELETE FROM ai_prompts WHERE prompt_key = 'summary_zh_initial'`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), sqlDB); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	var n int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM ai_prompts WHERE prompt_key = 'summary_zh_initial'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Error("legacy prompt was resurrected after deletion")
	}
}

func TestMigrateCleansIntermediateOriginalPrompts(t *testing.T) {
	sqlDB := openTestDB(t)
	// Simulate a DB that had legacy_prompts_v1 applied with the old intermediate rows.
	if _, err := sqlDB.Exec(`DELETE FROM schema_migrations WHERE name = 'legacy_prompts_cleanup_v2'`); err != nil {
		t.Fatal(err)
	}
	for _, key := range legacyOriginalPromptKeys {
		if _, err := sqlDB.Exec(`INSERT INTO ai_prompts (prompt_key, prompt_name, prompt_type, prompt_template, function_type, lang, is_active, order_index) VALUES (?, '旧中间版', 'function', 'x {verses}', 'summary', 'zh', 0, 99)`, key); err != nil {
			t.Fatal(err)
		}
	}
	// Simulate the v1 state where initial rows had been stripped to body-only.
	for _, fn := range []string{"summary", "history", "saints", "prayer"} {
		if _, err := sqlDB.Exec(`UPDATE ai_prompts SET prompt_template = 'body-only ' || ? || ' {verses}' WHERE prompt_key = ?`, fn, fn+"_zh_initial"); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(context.Background(), sqlDB); err != nil {
		t.Fatalf("migrate cleanup: %v", err)
	}
	var n int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM ai_prompts WHERE prompt_key LIKE '%\_original' ESCAPE '\'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("cleanup v2 left intermediate rows: %d", n)
	}
	for _, fn := range []string{"summary", "history", "saints", "prayer"} {
		var tmpl string
		if err := sqlDB.QueryRow(`SELECT prompt_template FROM ai_prompts WHERE prompt_key = ?`, fn+"_zh_initial").Scan(&tmpl); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(tmpl, "你是一位精通天主教教理和思高圣经（中国译本）的灵修导师。") {
			t.Errorf("cleanup v2 did not repair %s_zh_initial: %q", fn, tmpl[:min(len(tmpl), 60)])
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestMigratePreviousLeanSystemPrompt(t *testing.T) {
	sqlDB := openTestDB(t)
	seeds, err := parseSeedPrompts()
	if err != nil {
		t.Fatal(err)
	}
	var want string
	for _, p := range seeds {
		if p.PromptKey == "system_default_zh" {
			want = normalizePromptText(p.PromptTemplate)
		}
	}
	if _, err := sqlDB.Exec(`UPDATE ai_prompts SET prompt_template = ? WHERE prompt_key = 'system_default_zh'`, previousLeanSystemPrompt); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), sqlDB); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := sqlDB.QueryRow(`SELECT prompt_template FROM ai_prompts WHERE prompt_key = 'system_default_zh'`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if normalizePromptText(got) != want || !strings.Contains(got, "引用标记") {
		t.Errorf("previous lean system prompt not upgraded")
	}
}

func TestMigrateSigaoTermsPromptFromPreviousState(t *testing.T) {
	sqlDB := openTestDB(t)
	seeds, err := parseSeedPrompts()
	if err != nil {
		t.Fatal(err)
	}
	var oldSeed, newSeed string
	for _, p := range seeds {
		switch p.PromptKey {
		case "system_default_zh":
			oldSeed = normalizePromptText(p.PromptTemplate)
		case sigaoTermsPromptKey:
			newSeed = normalizePromptText(p.PromptTemplate)
		}
	}
	// Simulate a pre-upgrade database: only the old default system prompt is
	// active, the new row and migration marker do not exist yet.
	if _, err := sqlDB.Exec(`DELETE FROM ai_prompts WHERE prompt_key = ?`, sigaoTermsPromptKey); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`DELETE FROM schema_migrations WHERE name = ?`, sigaoTermsPromptMigration); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`UPDATE ai_prompts SET is_active = 1, prompt_template = ? WHERE prompt_key = 'system_default_zh'`, oldSeed); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`UPDATE ai_prompts SET is_active = 0 WHERE prompt_type = 'system' AND prompt_key <> 'system_default_zh'`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), sqlDB); err != nil {
		t.Fatalf("upgrade migrate: %v", err)
	}
	var active int
	var tmpl, name string
	if err := sqlDB.QueryRow(`SELECT is_active, prompt_template, prompt_name FROM ai_prompts WHERE prompt_key = ?`, sigaoTermsPromptKey).Scan(&active, &tmpl, &name); err != nil {
		t.Fatalf("new prompt missing: %v", err)
	}
	if active != 1 || normalizePromptText(tmpl) != newSeed || name != "默认系统提示词·思高用语版" {
		t.Errorf("new prompt unexpected: active=%d name=%q templateMatch=%v", active, name, normalizePromptText(tmpl) == newSeed)
	}
	var oldActive int
	var oldTmpl string
	if err := sqlDB.QueryRow(`SELECT is_active, prompt_template FROM ai_prompts WHERE prompt_key = 'system_default_zh'`).Scan(&oldActive, &oldTmpl); err != nil {
		t.Fatal(err)
	}
	if oldActive != 0 || normalizePromptText(oldTmpl) != oldSeed {
		t.Errorf("old prompt should be preserved inactive: active=%d templateMatch=%v", oldActive, normalizePromptText(oldTmpl) == oldSeed)
	}
	var activeSystems int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM ai_prompts WHERE prompt_type = 'system' AND lang = 'zh' AND is_active = 1`).Scan(&activeSystems); err != nil {
		t.Fatal(err)
	}
	if activeSystems != 1 {
		t.Errorf("active system prompts = %d, want 1", activeSystems)
	}
	// Idempotent second migrate.
	if err := Migrate(context.Background(), sqlDB); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	var n int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM ai_prompts WHERE prompt_key = ?`, sigaoTermsPromptKey).Scan(&n); err != nil || n != 1 {
		t.Errorf("new prompt count = %d err=%v, want 1", n, err)
	}
}

func TestMigrateDoesNotOverrideSystemPromptChoiceOrEdits(t *testing.T) {
	sqlDB := openTestDB(t)
	// Admin later switches back to the old default and edits it; restart/build
	// migrations must not re-activate the new version or overwrite edits.
	if _, err := sqlDB.Exec(`UPDATE ai_prompts SET is_active = 0 WHERE prompt_type = 'system'`); err != nil {
		t.Fatal(err)
	}
	custom := "管理员自定义系统提示词"
	if _, err := sqlDB.Exec(`UPDATE ai_prompts SET is_active = 1, prompt_template = ? WHERE prompt_key = 'system_default_zh'`, custom); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`UPDATE ai_prompts SET is_active = 1, prompt_template = 'edited new' WHERE prompt_key = ?`, sigaoTermsPromptKey); err != nil {
		t.Fatal(err)
	}
	// Simulate admin choosing exactly one active system prompt (old).
	if _, err := sqlDB.Exec(`UPDATE ai_prompts SET is_active = 0 WHERE prompt_key = ?`, sigaoTermsPromptKey); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := Migrate(context.Background(), sqlDB); err != nil {
			t.Fatalf("migrate %d: %v", i+1, err)
		}
	}
	var oldActive, newActive int
	var oldTmpl string
	if err := sqlDB.QueryRow(`SELECT is_active, prompt_template FROM ai_prompts WHERE prompt_key = 'system_default_zh'`).Scan(&oldActive, &oldTmpl); err != nil {
		t.Fatal(err)
	}
	if oldActive != 1 || oldTmpl != custom {
		t.Errorf("migration overrode admin system choice/edit: active=%d template=%q", oldActive, oldTmpl)
	}
	if err := sqlDB.QueryRow(`SELECT is_active FROM ai_prompts WHERE prompt_key = ?`, sigaoTermsPromptKey).Scan(&newActive); err != nil {
		t.Fatal(err)
	}
	if newActive != 0 {
		t.Errorf("inactive new prompt was reactivated: active=%d", newActive)
	}
	// Deleting the new prompt must not resurrect it after restart/build.
	if _, err := sqlDB.Exec(`DELETE FROM ai_prompts WHERE prompt_key = ?`, sigaoTermsPromptKey); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), sqlDB); err != nil {
		t.Fatalf("migrate after delete: %v", err)
	}
	var n int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM ai_prompts WHERE prompt_key = ?`, sigaoTermsPromptKey).Scan(&n); err != nil || n != 0 {
		t.Errorf("deleted new prompt resurrected: count=%d err=%v", n, err)
	}
}

func TestMigrateDoesNotClobberAdminCreatedSystemPrompt(t *testing.T) {
	sqlDB := openTestDB(t)
	if _, err := sqlDB.Exec(`UPDATE ai_prompts SET is_active = 0 WHERE prompt_type = 'system'`); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`INSERT INTO ai_prompts (prompt_key, prompt_name, prompt_type, prompt_template, function_type, lang, is_active, order_index)
		VALUES ('system_custom_admin', '管理员新建系统提示词', 'system', '自定义内容', '', 'zh', 1, 99)`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), sqlDB); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var active int
	var name string
	if err := sqlDB.QueryRow(`SELECT prompt_name FROM ai_prompts WHERE prompt_key = 'system_custom_admin' AND is_active = 1`).Scan(&name); err != nil {
		t.Fatalf("admin-created active system prompt not preserved: %v", err)
	}
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM ai_prompts WHERE prompt_type = 'system' AND lang = 'zh' AND is_active = 1`).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if active != 1 {
		t.Errorf("active system prompts = %d, want 1", active)
	}
	_ = name
}
