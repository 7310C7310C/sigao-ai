// Package t2s converts Traditional Chinese text to Simplified Chinese using
// the OpenCC TSCharacters/TSPhrases dictionaries (Apache-2.0, see
// LICENSE-OpenCC). It is used to make search queries match the Simplified
// Chinese Scripture corpus regardless of the user's input script.
package t2s

import (
	"bufio"
	"embed"
	"strings"
)

//go:embed TSCharacters.txt TSPhrases.txt
var dictFS embed.FS

var (
	charMap   = map[rune]string{}
	phraseMap = map[string]string{}
	maxPhrase int
)

func init() {
	loadChars()
	loadPhrases()
}

func firstValue(raw string) string {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func loadChars() {
	f, err := dictFS.Open("TSCharacters.txt")
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		keyRunes := []rune(key)
		if len(keyRunes) != 1 {
			continue
		}
		v := firstValue(val)
		if v != "" {
			charMap[keyRunes[0]] = v
		}
	}
}

func loadPhrases() {
	f, err := dictFS.Open("TSPhrases.txt")
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		v := firstValue(val)
		if key == "" || v == "" {
			continue
		}
		phraseMap[key] = v
		if n := len([]rune(key)); n > maxPhrase {
			maxPhrase = n
		}
	}
}

// Dictionaries returns copies of the OpenCC Traditional-to-Simplified
// character and phrase maps. Callers may read the returned maps without
// mutating the converter used by the server.
func Dictionaries() (chars map[string]string, phrases map[string]string) {
	chars = make(map[string]string, len(charMap))
	for k, v := range charMap {
		chars[string(k)] = v
	}
	phrases = make(map[string]string, len(phraseMap))
	for k, v := range phraseMap {
		phrases[k] = v
	}
	return chars, phrases
}

// Convert returns s with Traditional Chinese characters/phrases converted to
// Simplified Chinese. Unknown characters are preserved unchanged.
func Convert(s string) string {
	if s == "" {
		return ""
	}
	runes := []rune(s)
	var out strings.Builder
	out.Grow(len(s))
	for i := 0; i < len(runes); {
		matched := false
		if maxPhrase > 1 {
			maxLen := maxPhrase
			if remaining := len(runes) - i; remaining < maxLen {
				maxLen = remaining
			}
			for n := maxLen; n >= 2; n-- {
				if repl, ok := phraseMap[string(runes[i:i+n])]; ok {
					out.WriteString(repl)
					i += n
					matched = true
					break
				}
			}
		}
		if matched {
			continue
		}
		ch := runes[i]
		if repl, ok := charMap[ch]; ok {
			out.WriteString(repl)
		} else {
			out.WriteRune(ch)
		}
		i++
	}
	return out.String()
}
