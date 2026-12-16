package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/7310C7310C/sigao-ai/internal/db"
)

func newPromptTestStore(t *testing.T) *Store {
	t.Helper()
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "prompt-test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Migrate(context.Background(), sqlDB); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return New(sqlDB)
}

func TestPromptCRUDAndSelection(t *testing.T) {
	st := newPromptTestStore(t)
	ctx := context.Background()
	initial, err := st.FunctionPrompt(ctx, "summary", "zh")
	if err != nil {
		t.Fatalf("initial summary prompt: %v", err)
	}
	// Create an active prompt: old one becomes inactive.
	newID, err := st.CreateFunctionPrompt(ctx, "summary", "经文总结 · 测试", "自定义模板：\n\n{verses}", true)
	if err != nil {
		t.Fatalf("create active: %v", err)
	}
	active, err := st.FunctionPrompt(ctx, "summary", "zh")
	if err != nil {
		t.Fatalf("get active: %v", err)
	}
	if active.ID != newID || active.Name != "经文总结 · 测试" {
		t.Fatalf("active = %+v, want new id=%d", active, newID)
	}
	old, _ := st.PromptByID(ctx, initial.ID)
	if old.IsActive {
		t.Error("old prompt should be inactive after selecting new one")
	}
	// Create inactive variant; active stays new.
	altID, err := st.CreateFunctionPrompt(ctx, "summary", "经文总结 · 备用", "备用模板：\n\n{verses}", false)
	if err != nil {
		t.Fatalf("create inactive: %v", err)
	}
	if active, _ := st.FunctionPrompt(ctx, "summary", "zh"); active.ID != newID {
		t.Errorf("active changed unexpectedly: %+v", active)
	}
	// Select old prompt explicitly.
	if err := st.SetPromptActive(ctx, initial.ID); err != nil {
		t.Fatalf("activate old: %v", err)
	}
	if active, _ := st.FunctionPrompt(ctx, "summary", "zh"); active.ID != initial.ID {
		t.Errorf("active after switch = %d, want %d", active.ID, initial.ID)
	}
	// Edit alt and mark active.
	if err := st.UpdatePrompt(ctx, altID, "经文总结 · 备用改", "备用模板改：\n\n{verses}", true); err != nil {
		t.Fatalf("update alt: %v", err)
	}
	active, _ = st.FunctionPrompt(ctx, "summary", "zh")
	if active.ID != altID || active.Template != "备用模板改：\n\n{verses}" {
		t.Errorf("updated active = %+v", active)
	}
	// Delete active alt -> another prompt becomes active, never zero.
	if err := st.DeletePrompt(ctx, altID); err != nil {
		t.Fatalf("delete active alt: %v", err)
	}
	active, err = st.FunctionPrompt(ctx, "summary", "zh")
	if err != nil {
		t.Fatalf("active after delete: %v", err)
	}
	if active.ID == altID {
		t.Error("deleted prompt still active")
	}
	// Delete down to the last prompt should fail.
	all, _ := st.AllPrompts(ctx)
	var summaryIDs []int64
	for _, p := range all {
		if p.Type == "function" && p.FunctionType == "summary" {
			summaryIDs = append(summaryIDs, p.ID)
		}
	}
	for len(summaryIDs) > 1 {
		id := summaryIDs[0]
		if err := st.DeletePrompt(ctx, id); err != nil {
			t.Fatalf("delete %d: %v", id, err)
		}
		summaryIDs = summaryIDs[1:]
	}
	if err := st.DeletePrompt(ctx, summaryIDs[0]); !errors.Is(err, ErrLastPrompt) {
		t.Errorf("delete last prompt err = %v, want ErrLastPrompt", err)
	}
	if _, err := st.FunctionPrompt(ctx, "summary", "zh"); err != nil {
		t.Errorf("last prompt should remain active: %v", err)
	}
}

func TestPromptSetsApplyAndPreserveCustom(t *testing.T) {
	st := newPromptTestStore(t)
	ctx := context.Background()
	sets, err := st.PromptSets(ctx)
	if err != nil {
		t.Fatalf("list prompt sets: %v", err)
	}
	byKey := map[string]string{}
	for _, s := range sets {
		byKey[s.Key] = s.Name
	}
	for _, key := range []string{"initial_zh", "original_zh", "lean_zh"} {
		if _, ok := byKey[key]; !ok {
			t.Errorf("missing seeded prompt set %s", key)
		}
	}
	customID, err := st.CreateFunctionPrompt(ctx, "summary", "自定义总结", "自定义模板：\n\n{verses}", true)
	if err != nil {
		t.Fatalf("create custom: %v", err)
	}
	// Switch to original (pre-lean) set.
	if _, err := st.ApplyPromptSet(ctx, "original_zh"); err != nil {
		t.Fatalf("apply original: %v", err)
	}
	sys, err := st.SystemPrompt(ctx, "zh")
	if err != nil || !strings.Contains(sys.Template, "你的回答的开头总是") {
		t.Errorf("original system prompt not active: %+v err=%v", sys, err)
	}
	summary, err := st.FunctionPrompt(ctx, "summary", "zh")
	if err != nil || !strings.HasPrefix(summary.Template, "三百字以下总结以下经文") {
		t.Errorf("original summary prompt not active: %+v err=%v", summary, err)
	}
	custom, err := st.PromptByID(ctx, customID)
	if err != nil || custom.IsActive {
		t.Errorf("custom prompt should remain stored but inactive: %+v err=%v", custom, err)
	}
	// Switch to initial original (full duplicated prompts) set.
	if _, err := st.ApplyPromptSet(ctx, "initial_zh"); err != nil {
		t.Fatalf("apply initial: %v", err)
	}
	sys, _ = st.SystemPrompt(ctx, "zh")
	if sys == nil || strings.TrimSpace(sys.Template) != "你是一位精通天主教教理和思高圣经的灵修导师。" {
		t.Errorf("initial system prompt mismatch: %+v", sys)
	}
	summary, _ = st.FunctionPrompt(ctx, "summary", "zh")
	if summary == nil || !strings.Contains(summary.Template, "1. 你的回答的开头总是") {
		t.Errorf("initial summary prompt mismatch: %+v", summary)
	}
	// Switch back to lean.
	if _, err := st.ApplyPromptSet(ctx, "lean_zh"); err != nil {
		t.Fatalf("apply lean: %v", err)
	}
	summary, _ = st.FunctionPrompt(ctx, "summary", "zh")
	if summary == nil || !strings.HasPrefix(summary.Template, "请用 2 至 3 段概括以下经文") {
		t.Errorf("lean summary prompt not active: %+v", summary)
	}
	// Applying an unknown set returns ErrNotFound.
	if _, err := st.ApplyPromptSet(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing set err = %v, want ErrNotFound", err)
	}
}
