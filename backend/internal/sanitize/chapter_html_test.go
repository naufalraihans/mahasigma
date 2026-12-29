package sanitize

import (
	"strings"
	"testing"
)

func TestChapterHTMLPreservesAllowedMarkupAndSafeAbsoluteLinks(t *testing.T) {
	got := ChapterHTML(`<p class="intro" style="color:red">Pakai <strong>rumus</strong> <a href="https://example.test/path">tautan</a>.</p>`)
	for _, want := range []string{"<p>", "<strong>rumus</strong>", `<a href="https://example.test/path">tautan</a>`, "</p>"} {
		if !strings.Contains(got, want) {
			t.Errorf("sanitized HTML %q does not contain %q", got, want)
		}
	}
	for _, forbidden := range []string{"class=", "style=", "color:red"} {
		if strings.Contains(got, forbidden) {
			t.Errorf("sanitized HTML retained forbidden value %q: %s", forbidden, got)
		}
	}
}

func TestChapterHTMLRemovesScriptsEventsAndUnsafeLinks(t *testing.T) {
	got := ChapterHTML(`<p onclick="alert(1)">aman</p><script>alert(2)</script><a href="javascript:alert(3)">js</a><a href="data:text/html,evil">data</a><a href="//evil.test/path">relative</a><img src="https://evil.test/a">`)
	for _, forbidden := range []string{"onclick", "alert(1)", "<script", "alert(2)", "javascript:", "data:", "//evil.test", "<img"} {
		if strings.Contains(strings.ToLower(got), strings.ToLower(forbidden)) {
			t.Errorf("sanitized HTML retained %q: %s", forbidden, got)
		}
	}
	if !strings.Contains(got, "aman") || !strings.Contains(got, "js") {
		t.Errorf("sanitized HTML did not preserve safe text: %s", got)
	}
}

func TestChapterHTMLAllowsOnlySupportedElementsAndNoOtherAttributes(t *testing.T) {
	got := ChapterHTML(`<div id="x"><p data-test="x">teks</p><table><tr><td>isi</td></tr></table><a href="http://example.test" target="_blank" rel="noreferrer">web</a></div>`)
	for _, forbidden := range []string{"<div", "id=", "data-test", "<table", "<tr", "<td", "target=", "rel="} {
		if strings.Contains(got, forbidden) {
			t.Errorf("sanitized HTML retained unsupported markup %q: %s", forbidden, got)
		}
	}
	if !strings.Contains(got, "<p>teks</p>") || !strings.Contains(got, `<a href="http://example.test">web</a>`) {
		t.Errorf("sanitized HTML lost allowed markup: %s", got)
	}
}
