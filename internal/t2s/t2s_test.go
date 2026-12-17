package t2s

import "testing"

func TestConvert(t *testing.T) {
	cases := map[string]string{
		"創世紀":     "创世纪",
		"创世紀":     "创世纪",
		"創世紀 1:1": "创世纪 1:1",
		"瑪竇福音":    "玛窦福音",
		"聖詠集":     "圣咏集",
		"瑪利亞":     "玛利亚",
		"梅瑟":      "梅瑟",
		"後":       "后",
		"裡":       "里",
		"":        "",
		"ABC 123": "ABC 123",
		"未知字𠀀保留":  "未知字𠀀保留",
	}
	for in, want := range cases {
		if got := Convert(in); got != want {
			t.Errorf("Convert(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestConvertPhrase(t *testing.T) {
	// TSPhrases entry: 後梁乾化 -> 后梁乾化
	if got := Convert("後梁乾化"); got != "后梁乾化" {
		t.Errorf("phrase conversion = %q", got)
	}
}

func TestDictionariesReturnsCopies(t *testing.T) {
	chars, phrases := Dictionaries()
	if chars["傳"] != "传" || len(phrases) == 0 {
		t.Fatalf("unexpected dictionaries: 傳=%q phrases=%d", chars["傳"], len(phrases))
	}
	chars["傳"] = "x"
	if got := Convert("傳"); got != "传" {
		t.Errorf("Dictionaries mutation leaked into converter: %q", got)
	}
}
