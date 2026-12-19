package site

import "bytes"

var blockTags = map[string]bool{
	"div": true, "section": true, "article": true, "ul": true, "ol": true,
	"li": true, "nav": true, "header": true, "footer": true, "main": true,
	"details": true, "summary": true, "p": true, "h1": true, "h2": true,
	"h3": true, "h4": true, "h5": true, "h6": true, "figure": true,
	"figcaption": true, "table": true, "thead": true, "tbody": true,
	"tr": true, "td": true, "th": true, "form": true, "aside": true,
	"blockquote": true, "dl": true, "dt": true, "dd": true,
}

var rawTextTags = []string{"pre", "textarea", "script", "style"}

type htmlToken struct {
	raw    []byte
	isTag  bool
	isText bool
}

func isSpaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

func isWhitespaceOnly(b []byte) bool {
	for _, c := range b {
		if !isSpaceByte(c) {
			return false
		}
	}
	return true
}

// trimIndent strips indentation after newlines while keeping the newline and
// all other bytes intact (equivalent to replacing \n[ \t]+ with \n).
func trimIndent(b []byte) []byte {
	if bytes.IndexByte(b, '\n') < 0 {
		return b
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); {
		c := b[i]
		out = append(out, c)
		i++
		if c == '\n' {
			for i < len(b) && (b[i] == ' ' || b[i] == '\t') {
				i++
			}
		}
	}
	return out
}

func findSequence(b []byte, start int, seq string) int {
	if start > len(b) {
		return -1
	}
	idx := bytes.Index(b[start:], []byte(seq))
	if idx < 0 {
		return -1
	}
	return start + idx
}

// tagEnd returns the index just past the closing '>' of the tag starting at
// '<', respecting quoted attribute values. It returns ok=false for a '<' that
// does not begin an HTML tag.
func tagEnd(in []byte, start int) (int, bool) {
	if start >= len(in) || in[start] != '<' || start+1 >= len(in) {
		return 0, false
	}
	c := in[start+1]
	if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '/' || c == '!' || c == '?') {
		return 0, false
	}
	var quote byte
	for i := start + 1; i < len(in); i++ {
		switch in[i] {
		case '"', '\'':
			if quote == 0 {
				quote = in[i]
			} else if quote == in[i] {
				quote = 0
			}
		case '>':
			if quote == 0 {
				return i + 1, true
			}
		}
	}
	return 0, false
}

// rawBlockEnd returns the end of a raw-text element (pre/textarea/script/
// style) starting at start, including its closing tag. Unclosed raw blocks
// extend to the end of the document so their bytes are preserved verbatim.
func rawBlockEnd(in []byte, start int) (int, bool) {
	for _, tag := range rawTextTags {
		if start+1+len(tag) > len(in) || !bytes.EqualFold(in[start+1:start+1+len(tag)], []byte(tag)) {
			continue
		}
		nameEnd := start + 1 + len(tag)
		if nameEnd >= len(in) {
			continue
		}
		next := in[nameEnd]
		if !(isSpaceByte(next) || next == '>' || next == '/') {
			continue
		}
		closeTag := []byte("</" + tag)
		pos := nameEnd
		for {
			idx := bytes.IndexByte(in[pos:], '<')
			if idx < 0 {
				return len(in), true
			}
			p := pos + idx
			if p+len(closeTag) > len(in) || !bytes.EqualFold(in[p:p+len(closeTag)], closeTag) {
				pos = p + 1
				continue
			}
			after := p + len(closeTag)
			if after >= len(in) || !(isSpaceByte(in[after]) || in[after] == '>') {
				pos = p + 1
				continue
			}
			gt := bytes.IndexByte(in[after:], '>')
			if gt < 0 {
				return len(in), true
			}
			return after + gt + 1, true
		}
	}
	return 0, false
}

func isClosingBlockTag(raw []byte) bool {
	if len(raw) < 4 || raw[0] != '<' || raw[1] != '/' || raw[len(raw)-1] != '>' {
		return false
	}
	return blockTags[string(raw[2:len(raw)-1])]
}

func isBlockTagToken(raw []byte) bool {
	if len(raw) < 3 || raw[0] != '<' {
		return false
	}
	i := 1
	if raw[i] == '/' {
		i++
	}
	start := i
	for i < len(raw) && (raw[i] >= 'a' && raw[i] <= 'z' || raw[i] >= 'A' && raw[i] <= 'Z' || raw[i] >= '0' && raw[i] <= '9') {
		i++
	}
	if i == start || i >= len(raw) {
		return false
	}
	if !(isSpaceByte(raw[i]) || raw[i] == '>') {
		return false
	}
	return blockTags[string(bytes.ToLower(raw[start:i]))]
}

// minifyHTML removes template pretty-printing whitespace without changing
// rendered text or raw-text elements: indentation after newlines is collapsed
// and whitespace-only text nodes between adjacent block-level tags are
// dropped. Raw elements (pre/textarea/script/style), comments, tags and
// quoted attribute values are preserved verbatim.
func minifyHTML(in []byte) []byte {
	tokens := make([]htmlToken, 0, 128)
	n := len(in)
	textStart := 0
	flushText := func(end int) {
		if end > textStart {
			tokens = append(tokens, htmlToken{raw: in[textStart:end], isText: true})
		}
	}
	for i := 0; i < n; {
		if in[i] != '<' {
			i++
			continue
		}
		if i+4 <= n && string(in[i:i+4]) == "<!--" {
			end := findSequence(in, i+4, "-->")
			if end < 0 {
				end = n
			} else {
				end += 3
			}
			flushText(i)
			tokens = append(tokens, htmlToken{raw: in[i:end]})
			i = end
			textStart = i
			continue
		}
		if end, ok := rawBlockEnd(in, i); ok {
			flushText(i)
			tokens = append(tokens, htmlToken{raw: in[i:end]})
			i = end
			textStart = i
			continue
		}
		if end, ok := tagEnd(in, i); ok {
			flushText(i)
			tokens = append(tokens, htmlToken{raw: in[i:end], isTag: true})
			i = end
			textStart = i
			continue
		}
		i++
	}
	flushText(n)

	out := make([]byte, 0, len(in))
	for idx, tok := range tokens {
		if !tok.isText {
			out = append(out, tok.raw...)
			continue
		}
		text := trimIndent(tok.raw)
		if len(text) > 0 && isWhitespaceOnly(text) && idx > 0 && idx+1 < len(tokens) {
			prev, next := tokens[idx-1], tokens[idx+1]
			if prev.isTag && isClosingBlockTag(prev.raw) && next.isTag && isBlockTagToken(next.raw) {
				continue
			}
		}
		out = append(out, text...)
	}
	return out
}
