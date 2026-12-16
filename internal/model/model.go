// Package model contains shared data types used across the application.
package model

import "time"

// Book is a Bible book.
type Book struct {
	ID           int64  `json:"id"`
	Slug         string `json:"slug"`
	Code         string `json:"code"`
	Name         string `json:"name"`
	Testament    string `json:"testament"` // 旧约 or 新约
	Category     string `json:"category"`
	OrderIndex   int    `json:"order_index"`
	ChapterCount int    `json:"chapter_count"`
}

// Verse is one line in a chapter. Type is "verse" (numbered) or "note".
type Verse struct {
	ID         int64  `json:"id"`
	BookID     int64  `json:"book_id"`
	Chapter    int    `json:"chapter"`
	VerseRef   string `json:"verse_ref"`
	LineIndex  int    `json:"line_index"`
	Type       string `json:"type"`
	Text       string `json:"text"`
	BookSlug   string `json:"book_slug,omitempty"`
	BookName   string `json:"book_name,omitempty"`
	Testament  string `json:"testament,omitempty"`
	OrderIndex int    `json:"order_index,omitempty"`
}

// SearchVerse is the lightweight verse document used for the in-memory search index.
type SearchVerse struct {
	ID        int64  `json:"id"`
	BookID    int64  `json:"book_id"`
	BookSlug  string `json:"book_slug"`
	BookName  string `json:"book_name"`
	Testament string `json:"testament"`
	BookOrder int    `json:"book_order"`
	Chapter   int    `json:"chapter"`
	VerseRef  string `json:"verse_ref"`
	LineIndex int    `json:"line_index"`
	Text      string `json:"text"`
}

// Prompt is an AI prompt template (system or function).
type Prompt struct {
	ID           int64     `json:"id"`
	Key          string    `json:"prompt_key"`
	Name         string    `json:"prompt_name"`
	Type         string    `json:"prompt_type"` // system | function
	Template     string    `json:"prompt_template"`
	FunctionType string    `json:"function_type"`
	Lang         string    `json:"lang"`
	IsActive     bool      `json:"is_active"`
	OrderIndex   int       `json:"order_index"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Citation is one reference returned by the upstream AI API.
type Citation struct {
	DocumentTitle     string `json:"document_title,omitempty"`
	DocumentReference string `json:"document_reference,omitempty"`
	DocumentAuthor    string `json:"document_author,omitempty"`
	DocumentYear      string `json:"document_year,omitempty"`
	SourceURL         string `json:"source_url,omitempty"`
	CitedText         string `json:"cited_text,omitempty"`
	DocumentIndex     any    `json:"document_index,omitempty"`
}

// AIResponse is a stored AI response row.
type AIResponse struct {
	ID              int64     `json:"id"`
	BookID          int64     `json:"book_id"`
	BookName        string    `json:"book_name,omitempty"`
	BookSlug        string    `json:"book_slug,omitempty"`
	Chapter         int       `json:"chapter"`
	FunctionType    string    `json:"function_type"`
	Lang            string    `json:"lang"`
	InputHash       string    `json:"input_hash"`
	PromptHash      string    `json:"prompt_hash"`
	Model           string    `json:"model"`
	ContentMD       string    `json:"content_md"`
	ContentHTML     string    `json:"content_html"`
	CitationsJSON   string    `json:"citations_json"`
	TokensUsed      int       `json:"tokens_used"`
	APIRequestJSON  string    `json:"api_request_json"`
	APIResponseJSON string    `json:"api_response_json"`
	CreatedAt       time.Time `json:"created_at"`
}

// NavTarget is a previous/next chapter target.
type NavTarget struct {
	BookID   int64  `json:"book_id"`
	BookSlug string `json:"book_slug"`
	BookName string `json:"book_name"`
	Chapter  int    `json:"chapter"`
}

// AIStats holds aggregate counts for the admin page.
type AIStats struct {
	Total   int `json:"total"`
	Summary int `json:"summary"`
	History int `json:"history"`
	Saints  int `json:"saints"`
	Prayer  int `json:"prayer"`
}

// UsageStats holds today's AI usage.
type UsageStats struct {
	Day    string `json:"day"`
	Calls  int    `json:"calls"`
	Tokens int    `json:"tokens"`
}

// FunctionName returns the fixed public display name for one of the four AI
// reading functions. Prompt management can rename prompt variants internally
// without changing the four public button labels.
func FunctionName(fn string) string {
	switch fn {
	case "summary":
		return "经文总结"
	case "history":
		return "历史背景"
	case "saints":
		return "圣人诠释"
	case "prayer":
		return "祈祷指引"
	default:
		return fn
	}
}

// FunctionLabel returns a display label for admin prompt lists.
func (p Prompt) FunctionLabel() string {
	if p.Type == "system" {
		return "系统提示词"
	}
	return FunctionName(p.FunctionType)
}

// PromptSet is a named snapshot of the system prompt and four function prompts.
type PromptSet struct {
	ID              int64     `json:"id"`
	Key             string    `json:"set_key"`
	Name            string    `json:"set_name"`
	SystemTemplate  string    `json:"system_template"`
	SummaryTemplate string    `json:"summary_template"`
	HistoryTemplate string    `json:"history_template"`
	SaintsTemplate  string    `json:"saints_template"`
	PrayerTemplate  string    `json:"prayer_template"`
	Active          bool      `json:"active,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}
