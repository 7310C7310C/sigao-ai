package web

import (
	"encoding/json"
	"testing"
	"unicode/utf8"
)

type zhS2T struct {
	C map[string]string   `json:"c"`
	P map[string][]string `json:"p"`
}

func convertWithDict(d zhS2T, input string) string {
	runes := []rune(input)
	out := make([]rune, 0, len(runes))
	for i := 0; i < len(runes); {
		r := runes[i]
		key := string(r)
		matched := false
		if list, ok := d.P[key]; ok {
			off := i + 1
			for j := 0; j+1 < len(list); j += 2 {
				suffix := []rune(list[j])
				if off+len(suffix) <= len(runes) {
					same := true
					for k := range suffix {
						if runes[off+k] != suffix[k] {
							same = false
							break
						}
					}
					if same {
						out = append(out, []rune(list[j+1])...)
						i = off + len(suffix)
						matched = true
						break
					}
				}
			}
		}
		if matched {
			continue
		}
		if mapped, ok := d.C[key]; ok {
			out = append(out, []rune(mapped)...)
		} else {
			out = append(out, r)
		}
		i++
	}
	return string(out)
}

func TestZhS2TDictionaryShapeAndOrder(t *testing.T) {
	raw, err := FS.ReadFile("static/zh-s2t.json")
	if err != nil {
		t.Fatalf("read zh-s2t.json: %v", err)
	}
	var d zhS2T
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("decode zh-s2t.json: %v", err)
	}
	if len(d.C) < 3000 || len(d.P) < 1000 {
		t.Fatalf("dictionary unexpectedly small: c=%d p=%d", len(d.C), len(d.P))
	}
	for k, v := range d.C {
		if utf8.RuneCountInString(k) != 1 || v == "" {
			t.Fatalf("invalid chars entry %q -> %q", k, v)
		}
	}
	total := 0
	for first, list := range d.P {
		if utf8.RuneCountInString(first) != 1 {
			t.Fatalf("phrase group key %q is not one character", first)
		}
		if len(list) == 0 || len(list)%2 != 0 {
			t.Fatalf("phrase group %q has invalid flat list length %d", first, len(list))
		}
		lastLen := int(^uint(0) >> 1)
		seen := map[string]bool{}
		for j := 0; j < len(list); j += 2 {
			suffix, val := list[j], list[j+1]
			if suffix == "" || val == "" {
				t.Fatalf("phrase group %q has empty suffix/value at %d", first, j)
			}
			if seen[suffix] {
				t.Fatalf("phrase group %q has duplicate suffix %q", first, suffix)
			}
			seen[suffix] = true
			n := utf8.RuneCountInString(suffix)
			if n > lastLen {
				t.Fatalf("phrase group %q not sorted by suffix length descending: %q", first, suffix)
			}
			lastLen = n
			total++
		}
	}
	if total < 9000 {
		t.Fatalf("phrase count unexpectedly small: %d", total)
	}
	samples := map[string]string{
		"万里长征": "萬里長征", "头发": "頭髮", "后来": "後來", "里面": "裏面",
		"天主创造天地": "天主創造天地", "皇后": "皇后", "发现": "發現",
		"坛𬴃": "罈騞", "𣗊溪": "樠谿", "𣲘溪": "潕谿",
	}
	for in, want := range samples {
		if got := convertWithDict(d, in); got != want {
			t.Errorf("convert(%q) = %q, want %q", in, got, want)
		}
	}
}
