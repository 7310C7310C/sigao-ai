package ai

import (
	"strings"
	"testing"
)

func TestStripUpstreamArtifacts(t *testing.T) {
	const sample = `[Verified Bible text — Si'gao]
創世紀 1:1-31: 1:1. 在起初天主創造了天地。 1:2. 大地還是混沌空虛。

---

以下回答由 Magisterium AI 提供。

天主创造天地。`
	got := StripUpstreamArtifacts(sample)
	if strings.Contains(got, "Verified Bible") || strings.Contains(got, "創世紀 1:1") || strings.Contains(got, "---") {
		t.Fatalf("artifact not stripped: %q", got)
	}
	if !strings.HasPrefix(got, "以下回答由") || !strings.Contains(got, "天主创造天地。") {
		t.Fatalf("answer lost: %q", got)
	}
}

func TestStripUpstreamArtifactsLeavesNormalAnswer(t *testing.T) {
	const normal = "以下回答由 Magisterium AI 提供。\n\n天主创造天地。\n\n---\n\n脚注"
	if got := StripUpstreamArtifacts(normal); got != normal {
		t.Fatalf("normal content changed: got %q want %q", got, normal)
	}
}

func TestUpstreamArtifactPending(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"", false},
		{"以下回答", false},
		{"[Veri", true},
		{"[Verified Bible text — Si'gao", true},
		{"[Verified Bible text — Si'gao]\n創世紀 1:1", true},
		{"[Verified Bible text — Si'gao]\n創世紀 1:1\n\n---\n\n回答", false},
		{"[Something else]", false},
	}
	for _, tc := range cases {
		if got := UpstreamArtifactPending(tc.text); got != tc.want {
			t.Errorf("UpstreamArtifactPending(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}
