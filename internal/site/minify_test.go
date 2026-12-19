package site

import (
	"strings"
	"testing"
)

func TestMinifyHTMLKeepsInlineSpaceAndDropsBlockGaps(t *testing.T) {
	in := []byte("<section>\n        <span>a</span> <span>b</span>\n        </section>\n        <div>\n          <p>x</p>\n        </div>\n")
	got := string(minifyHTML(in))
	want := "<section>\n<span>a</span> <span>b</span>\n</section><div>\n<p>x</p></div>\n"
	if got != want {
		t.Fatalf("minifyHTML = %q, want %q", got, want)
	}
}

func TestMinifyHTMLIdempotent(t *testing.T) {
	in := []byte("<div>\n        <span>a</span>\n        </div>\n        <div>b</div>\n")
	once := minifyHTML(in)
	twice := minifyHTML(once)
	if string(once) != string(twice) {
		t.Fatalf("minifyHTML not idempotent: %q vs %q", once, twice)
	}
}

func TestMinifyHTMLPreservesRawTextCommentsAndAttributes(t *testing.T) {
	in := []byte("<div>\n        <pre>  a\n    b\n</pre><textarea>\n    x\n</textarea></div>\n" +
		"<script>\n  var x = \"</div> <div>\";\n</script>\n<style>\n  .a { color: red; }\n</style>\n" +
		"<!-- </div>\n        <div> -->\n" +
		"<div title=\"</div> <div>\">x</div>\n        <div>y</div>\n" +
		"<script>unclosed <div>  raw</script")
	got := string(minifyHTML(in))
	for _, want := range []string{
		"<pre>  a\n    b\n</pre>",
		"<textarea>\n    x\n</textarea>",
		"<script>\n  var x = \"</div> <div>\";\n</script>",
		"<style>\n  .a { color: red; }\n</style>",
		"<!-- </div>\n        <div> -->",
		`<div title="</div> <div>">x</div>`,
		"<script>unclosed <div>  raw</script",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("minifyHTML altered raw/comment/attribute content; missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "</div>\n        <div>y</div>") {
		t.Errorf("block gap before <div>y was not removed: %q", got)
	}
	if string(minifyHTML([]byte(got))) != got {
		t.Errorf("minifyHTML not idempotent on raw-text fixture")
	}
}

func TestMinifyHTMLUnclosedRawBlockProtected(t *testing.T) {
	in := []byte("<div>\n        <script>\n  var a = 1;\n")
	got := string(minifyHTML(in))
	if !strings.Contains(got, "<script>\n  var a = 1;\n") {
		t.Fatalf("unclosed raw block was altered: %q", got)
	}
}
