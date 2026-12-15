package ai

import (
	"regexp"
	"strings"
)

// Magisterium sometimes prepends a verified Scripture block to the model
// answer, e.g.:
//
//	[Verified Bible text — Si'gao]
//	創世紀 1:1-31: 1:1. ...
//
//	---
//
//	以下回答由 ...
//
// This block is not the generated answer and must never be shown, streamed or
// cached as part of the theological response.
var (
	verifiedPrefixRE = regexp.MustCompile(`(?is)^\s*\[\s*verified\s+bible\s+text[^\]]*\]`)
	horizontalRuleRE = regexp.MustCompile(`(?m)^\s*---\s*$`)
	verseCitationRE  = regexp.MustCompile(`\b\d+:\d+\b`)
)

const answerPreface = "以下回答由 Magisterium AI 提供"

// StripUpstreamArtifacts removes a leading "Verified Bible text" block from an
// upstream answer. For malformed blocks without a separator, it uses the known
// answer preface as a boundary; if Scripture citation patterns remain without
// any recognizable boundary, it fails closed (returns empty) instead of leaking
// the Bible text. A normal answer that merely starts with the marker-like text
// but has no Scripture pattern is left untouched.
func StripUpstreamArtifacts(content string) string {
	loc := verifiedPrefixRE.FindStringIndex(content)
	if loc == nil {
		return content
	}
	rest := content[loc[1]:]
	if m := horizontalRuleRE.FindStringIndex(rest); m != nil {
		return strings.TrimLeft(rest[m[1]:], " \t\r\n")
	}
	if i := strings.Index(rest, answerPreface); i >= 0 {
		return strings.TrimLeft(rest[i:], " \t\r\n")
	}
	window := rest
	if len(window) > 2000 {
		window = window[:2000]
	}
	if verseCitationRE.MatchString(window) {
		// A verified Scripture block without a boundary: fail closed rather
		// than risk showing the original text.
		return ""
	}
	return content
}

// UpstreamArtifactPending reports whether accumulated streamed text starts like
// a verified-Scripture block but has not yet reached a separator. While true,
// the server must not emit an HTML snapshot; it would show the Scripture block.
func UpstreamArtifactPending(content string) bool {
	loc := verifiedPrefixRE.FindStringIndex(content)
	if loc != nil {
		return horizontalRuleRE.FindStringIndex(content[loc[1]:]) == nil
	}
	trimmed := strings.TrimLeft(content, " \t\r\n")
	if trimmed == "" || trimmed[0] != '[' || len(trimmed) > 64 {
		return false
	}
	// Be conservative while the marker itself is incomplete/case/space-varied.
	candidate := strings.ToLower(strings.Join(strings.Fields(strings.TrimLeft(trimmed, "[ ")), " "))
	return candidate == "" || strings.HasPrefix("verified bible text", candidate) || strings.HasPrefix(candidate, "verified bible text")
}
