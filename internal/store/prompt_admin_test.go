package store

import (
	"context"
	"errors"
	"path/filepath"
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
