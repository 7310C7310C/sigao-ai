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
	if !strings.HasPrefix(got, answerPreface) || !strings.Contains(got, "天主创造天地。") {
		t.Fatalf("answer lost: %q", got)
	}
}

func TestStripUpstreamArtifactsNoSeparator(t *testing.T) {
	// Verified block with a single newline and no separator: fail closed.
	const noBoundary = "[Verified Bible text — Si'gao]\n創世紀 1:1: x\nanswer"
	if got := StripUpstreamArtifacts(noBoundary); got != "" {
		t.Fatalf("no-separator artifact not failed closed: %q", got)
	}
	// The known answer preface is a safe boundary even without '---'.
	const withPreface = "[Verified Bible text — Si'gao]\n創世紀 1:1: x\n" + answerPreface + "\n\nanswer"
	got := StripUpstreamArtifacts(withPreface)
	if strings.Contains(got, "創世紀 1:1") || !strings.Contains(got, answerPreface) {
		t.Fatalf("preface boundary failed: %q", got)
	}
}

func TestStripUpstreamArtifactsWhitespaceMarker(t *testing.T) {
	const sample = "[ Verified  Bible text — Si'gao ]\n創世紀 1:1: x\n\n---\n\n真正的回答"
	got := StripUpstreamArtifacts(sample)
	if strings.Contains(got, "創世紀") || !strings.Contains(got, "真正的回答") {
		t.Fatalf("whitespace marker not stripped: %q", got)
	}
}

func TestStripUpstreamArtifactsDoesNotOverStripNormalAnswer(t *testing.T) {
	const normal = "以下回答由 Magisterium AI 提供。\n\n天主创造天地。\n\n---\n\n脚注"
	if got := StripUpstreamArtifacts(normal); got != normal {
		t.Fatalf("normal content changed: got %q want %q", got, normal)
	}
	const markerOnly = "[Verified Bible text — Si'gao] 这只是一个标题，不是经文块。"
	if got := StripUpstreamArtifacts(markerOnly); got != markerOnly {
		t.Fatalf("marker-only normal answer over-stripped: %q", got)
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
		{"[ Verified  Bible text — Si'gao", true},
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
