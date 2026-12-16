package db

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed seed_prompt_sets.jsonl
var seedPromptSetsJSONL string

type seedPromptSet struct {
	SetKey          string `json:"set_key"`
	SetName         string `json:"set_name"`
	SystemTemplate  string `json:"system_template"`
	SummaryTemplate string `json:"summary_template"`
	HistoryTemplate string `json:"history_template"`
	SaintsTemplate  string `json:"saints_template"`
	PrayerTemplate  string `json:"prayer_template"`
}

func parseSeedPromptSets() ([]seedPromptSet, error) {
	var out []seedPromptSet
	for _, line := range splitNonEmptyLines(seedPromptSetsJSONL) {
		var s seedPromptSet
		if err := json.Unmarshal([]byte(line), &s); err != nil {
			return nil, fmt.Errorf("parse seed prompt set: %w", err)
		}
		out = append(out, s)
	}
	return out, nil
}

func splitNonEmptyLines(s string) []string {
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

func seedDefaultPromptSets(ctx context.Context, sqlDB *sql.DB) error {
	sets, err := parseSeedPromptSets()
	if err != nil {
		return err
	}
	for _, s := range sets {
		_, err := sqlDB.ExecContext(ctx, `INSERT INTO ai_prompt_sets
			(set_key, set_name, system_template, summary_template, history_template, saints_template, prayer_template, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, datetime('now'), datetime('now'))
			ON CONFLICT(set_key) DO NOTHING`,
			s.SetKey, s.SetName, s.SystemTemplate, s.SummaryTemplate, s.HistoryTemplate, s.SaintsTemplate, s.PrayerTemplate)
		if err != nil {
			return fmt.Errorf("seed prompt set %s: %w", s.SetKey, err)
		}
	}
	return nil
}
