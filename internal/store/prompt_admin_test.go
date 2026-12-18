package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/7310C7310C/sigao-ai/internal/db"
	"github.com/7310C7310C/sigao-ai/internal/model"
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

func TestListAIResponsesOmitsHeavyColumns(t *testing.T) {
	st := newPromptTestStore(t)
	ctx := context.Background()
	res, err := st.DB().ExecContext(ctx, `INSERT INTO books (slug, code, name, testament, category, order_index, chapter_count)
		VALUES ('genesis', 'genesis', '创世纪', '旧约', '律法', 1, 1)`)
	if err != nil {
		t.Fatalf("insert book: %v", err)
	}
	bookID, _ := res.LastInsertId()
	if _, err := st.SaveAIResponse(ctx, &model.AIResponse{
		BookID: bookID, Chapter: 1, FunctionType: "summary", Lang: "zh",
		InputHash: "in", PromptHash: "pr", Model: "m", ContentMD: "short answer",
		ContentHTML: "<p>short answer</p>", CitationsJSON: "[]", TokensUsed: 12,
		APIRequestJSON: `{"big":"request"}`, APIResponseJSON: `{"big":"response"}`,
	}); err != nil {
		t.Fatalf("save response: %v", err)
	}
	rows, total, err := st.ListAIResponses(ctx, "", "", 1, 50)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 1 || len(rows) != 1 {
		t.Fatalf("total=%d rows=%d, want 1/1", total, len(rows))
	}
	r := rows[0]
	if r.BookName != "创世纪" || r.BookSlug != "genesis" || r.FunctionType != "summary" || r.Model != "m" || r.TokensUsed != 12 {
		t.Errorf("list metadata lost: %+v", r)
	}
	if r.ContentMD != "" || r.ContentHTML != "" || r.CitationsJSON != "" || r.APIRequestJSON != "" || r.APIResponseJSON != "" {
		t.Errorf("list query should not load heavy columns: %+v", r)
	}
}

func TestCreateSystemPrompt(t *testing.T) {
	st := newPromptTestStore(t)
	ctx := context.Background()
	initial, err := st.SystemPrompt(ctx, "zh")
	if err != nil {
		t.Fatalf("initial system prompt: %v", err)
	}
	if !strings.Contains(initial.Template, "思高用语参考") {
		t.Errorf("initial active system prompt is not the sigao terms version: %q", initial.Name)
	}
	newID, err := st.CreateSystemPrompt(ctx, "系统测试版", "系统测试模板", true)
	if err != nil {
		t.Fatalf("create active system prompt: %v", err)
	}
	active, err := st.SystemPrompt(ctx, "zh")
	if err != nil {
		t.Fatalf("get active system prompt: %v", err)
	}
	if active.ID != newID || active.Name != "系统测试版" || active.Template != "系统测试模板" || !active.IsActive {
		t.Fatalf("active system prompt = %+v, want new id=%d", active, newID)
	}
	old, _ := st.PromptByID(ctx, initial.ID)
	if old.IsActive {
		t.Error("old system prompt should be inactive after creating new active one")
	}
	altID, err := st.CreateSystemPrompt(ctx, "系统备用版", "系统备用模板", false)
	if err != nil {
		t.Fatalf("create inactive system prompt: %v", err)
	}
	if active, _ := st.SystemPrompt(ctx, "zh"); active.ID != newID {
		t.Errorf("active system prompt changed unexpectedly: %+v", active)
	}
	if err := st.SetPromptActive(ctx, altID); err != nil {
		t.Fatalf("activate alt system prompt: %v", err)
	}
	if active, _ := st.SystemPrompt(ctx, "zh"); active.ID != altID {
		t.Errorf("active system prompt = %d, want %d", active.ID, altID)
	}
}
