package render

import (
	"html/template"
	"regexp"
	"strings"
)

const cssMarker = "/*__SIGAO_INLINE_CSS__*/"

var (
	cssClassAttrRe = regexp.MustCompile(`class="([^"]*)"`)
	cssIDAttrRe    = regexp.MustCompile(`id="([^"]*)"`)
	cssSelectorCls = regexp.MustCompile(`\.([A-Za-z_][A-Za-z0-9_-]*)`)
	cssSelectorID  = regexp.MustCompile(`#([A-Za-z_][A-Za-z0-9_-]*)`)
)

type cssRule struct {
	selector string
	raw      string
}

type cssBlock struct {
	kind    string // "rule", "media", "keyframes"
	prelude string // selector, @media query, or @keyframes prelude
	raw     string
	rules   []cssRule // children of @media blocks
}

type cssAsset struct {
	full   template.CSS
	blocks []cssBlock
}

var dynamicPageClasses = map[string][]string{
	"home.html":    {"reading-card-link", "reading-kicker", "reading-title"},
	"chapter.html": {"note", "ref", "ai-refs", "is-bookmarked", "is-pressing", "is-mark-active", "verse-mark-popover", "verse-mark-action", "is-below"},
	"book.html":    {"is-error"},
	"offline.html": {
		"is-error", "offline-book-item", "offline-book-item-copy", "offline-book-link",
		"offline-book-meta", "offline-book-item-actions",
	},
	"recent.html":    {"recent-list", "recent-item", "recent-title", "recent-time", "recent-empty"},
	"bookmarks.html": {"bookmarks-list", "bookmark-item", "bookmark-main", "bookmark-link", "bookmark-cite", "bookmark-text", "bookmark-meta", "bookmark-remove", "recent-empty"},
	"offline_search.html": {
		"book-hits", "book-hit", "book-hit-link", "book-hit-name", "book-hit-meta",
		"result-section", "section-title", "verse-hits", "search-hit",
		"hit-link", "hit-cite", "hit-text", "search-summary", "pagination",
		"page-info", "btn", "btn-ghost", "disabled", "empty-state", "empty-title", "muted",
	},
}

func newCSSAsset(css []byte) *cssAsset {
	return &cssAsset{
		full:   template.CSS(css),
		blocks: parseCSSBlocks(string(css)),
	}
}

func parseCSSBlocks(s string) []cssBlock {
	var out []cssBlock
	i := 0
	for i < len(s) {
		for i < len(s) && isCSSSpace(s[i]) {
			i++
		}
		if i >= len(s) {
			break
		}
		start := i
		if strings.HasPrefix(s[i:], "/*") {
			if end := strings.Index(s[i+2:], "*/"); end >= 0 {
				i += end + 4
				continue
			}
		}
		open := findUnquoted(s, i, '{')
		if open < 0 {
			break
		}
		prelude := strings.TrimSpace(s[start:open])
		closeIdx := matchBrace(s, open)
		if closeIdx < 0 {
			break
		}
		raw := s[start : closeIdx+1]
		switch {
		case strings.HasPrefix(prelude, "@media"):
			inner := parseCSSBlocks(s[open+1 : closeIdx])
			var rules []cssRule
			for _, b := range inner {
				if b.kind == "rule" {
					rules = append(rules, cssRule{selector: b.prelude, raw: b.raw})
				}
			}
			out = append(out, cssBlock{kind: "media", prelude: prelude, raw: raw, rules: rules})
		case strings.HasPrefix(prelude, "@keyframes"):
			out = append(out, cssBlock{kind: "keyframes", prelude: prelude, raw: raw})
		default:
			out = append(out, cssBlock{kind: "rule", prelude: prelude, raw: raw})
		}
		i = closeIdx + 1
	}
	return out
}

func isCSSSpace(b byte) bool {
	return b == ' ' || b == '\n' || b == '\r' || b == '\t'
}

func findUnquoted(s string, from int, target byte) int {
	var quote byte
	for i := from; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == target {
			return i
		}
	}
	return -1
}

func matchBrace(s string, open int) int {
	depth := 0
	var quote byte
	for i := open; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func selectorMatches(selector string, classes map[string]struct{}) bool {
	for _, part := range strings.Split(selector, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		classMatches := cssSelectorCls.FindAllStringSubmatch(part, -1)
		idMatches := cssSelectorID.FindAllStringSubmatch(part, -1)
		if len(classMatches) == 0 && len(idMatches) == 0 {
			return true
		}
		ok := true
		for _, m := range classMatches {
			if _, exists := classes[m[1]]; !exists {
				ok = false
				break
			}
		}
		if ok {
			for _, m := range idMatches {
				if _, exists := classes["#"+m[1]]; !exists {
					ok = false
					break
				}
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func collectPageClasses(html []byte, templateName string) map[string]struct{} {
	classes := make(map[string]struct{}, 64)
	for _, m := range cssClassAttrRe.FindAllSubmatch(html, -1) {
		for _, c := range strings.Fields(string(m[1])) {
			classes[c] = struct{}{}
		}
	}
	for _, m := range cssIDAttrRe.FindAllSubmatch(html, -1) {
		if id := strings.TrimSpace(string(m[1])); id != "" {
			classes["#"+id] = struct{}{}
		}
	}
	// Settings active state and other classes toggled by app.js/ai.js after load.
	classes["is-active"] = struct{}{}
	classes["is-open"] = struct{}{}
	classes["is-visible"] = struct{}{}
	for _, c := range dynamicPageClasses[templateName] {
		classes[c] = struct{}{}
	}
	return classes
}

// subsetCSS returns the embedded app.css filtered to rules whose selectors can
// match the rendered page (plus runtime-generated classes for that template).
func (c *cssAsset) subsetCSS(templateName string, html []byte) string {
	classes := collectPageClasses(html, templateName)
	selected := make([]string, len(c.blocks))
	var flow strings.Builder
	for i, b := range c.blocks {
		switch b.kind {
		case "rule":
			if selectorMatches(b.prelude, classes) {
				selected[i] = b.raw
				flow.WriteString(b.raw)
			}
		case "media":
			var inner []string
			for _, r := range b.rules {
				if selectorMatches(r.selector, classes) {
					inner = append(inner, r.raw)
				}
			}
			if len(inner) > 0 {
				selected[i] = b.prelude + "{" + strings.Join(inner, "") + "}"
				flow.WriteString(selected[i])
			}
		}
	}
	flowCSS := flow.String()
	for i, b := range c.blocks {
		if b.kind != "keyframes" {
			continue
		}
		name := strings.TrimSpace(strings.TrimPrefix(b.prelude, "@keyframes"))
		if name != "" && strings.Contains(flowCSS, name) {
			selected[i] = b.raw
		}
	}
	var out strings.Builder
	for _, block := range selected {
		out.WriteString(block)
	}
	return out.String()
}
