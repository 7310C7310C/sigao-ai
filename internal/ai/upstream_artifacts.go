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
)

const verifiedMarker = "[verified bible text"

// StripUpstreamArtifacts removes a leading "Verified Bible text" block from an
// upstream answer. If the block has no separator, it drops the header and the
// first paragraph as a best-effort fallback.
func StripUpstreamArtifacts(content string) string {
	loc := verifiedPrefixRE.FindStringIndex(content)
	if loc == nil {
		return content
	}
	rest := content[loc[1]:]
	if m := horizontalRuleRE.FindStringIndex(rest); m != nil {
		rest = rest[m[1]:]
	} else if i := strings.Index(rest, "\n\n"); i >= 0 {
		rest = rest[i+2:]
	}
	return strings.TrimLeft(rest, " \t\r\n")
}

// UpstreamArtifactPending reports whether the accumulated streamed text starts
// like a verified-Scripture block but has not yet reached the separator. The
// server should keep showing a loading state instead of rendering the block.
func UpstreamArtifactPending(content string) bool {
	trimmed := strings.TrimLeft(content, " \t\r\n")
	if trimmed == "" {
		return false
	}
	low := strings.ToLower(trimmed)
	if len(trimmed) < len(verifiedMarker) {
		return strings.HasPrefix(verifiedMarker, low)
	}
	if !strings.HasPrefix(low, verifiedMarker) {
		return false
	}
	if !strings.Contains(trimmed, "]") {
		return true
	}
	loc := verifiedPrefixRE.FindStringIndex(content)
	if loc == nil {
		return true
	}
	return horizontalRuleRE.FindStringIndex(content[loc[1]:]) == nil
}
