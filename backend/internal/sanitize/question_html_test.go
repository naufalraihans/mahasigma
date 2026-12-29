package sanitize

import (
	"html"
	"strings"
	"testing"
)

func TestQuestionHTMLPreservesSafeEditorMarkup(t *testing.T) {
	got := QuestionHTML(`<h2>Persamaan</h2><p>Pakai <strong>tebal</strong>, <em>miring</em>, <s>coret</s>, dan $x^2 + 1$.</p><ol><li><p>Langkah</p></li></ol><blockquote><p>Kutipan</p></blockquote><pre><code>x &lt; 2</code></pre><table><tbody><tr><th scope="col" rowspan="2">A</th><td colspan="2">B</td></tr></tbody></table><p><a href="https://example.test/path" title="Referensi">tautan</a></p><img src="https://mahasigma.cloud/uploads/diagram-1.webp" alt="Diagram" title="Diagram"><img src="/uploads/diagram-2.png" alt="Grafik">`)

	for _, want := range []string{
		"<h2>Persamaan</h2>", "<strong>tebal</strong>", "<em>miring</em>", "<s>coret</s>", "$x^2 + 1$",
		"<ol><li><p>Langkah</p></li></ol>", "<blockquote><p>Kutipan</p></blockquote>",
		"<pre><code>x &lt; 2</code></pre>", `<th scope="col" rowspan="2">A</th>`, `<td colspan="2">B</td>`,
		`<a href="https://example.test/path" title="Referensi">tautan</a>`,
		`<img src="https://mahasigma.cloud/uploads/diagram-1.webp" alt="Diagram" title="Diagram">`,
		`<img src="/uploads/diagram-2.png" alt="Grafik">`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("sanitized HTML %q does not contain %q", got, want)
		}
	}
}

func TestQuestionHTMLRemovesExecutableMarkupAndUnsafeURLs(t *testing.T) {
	got := QuestionHTML(`<p onclick="alert(1)" style="color:red" data-x="y">aman<script>alert(2)</script><a href="javascript:alert(3)">js</a><a href="data:text/html,evil">data</a><a href="//evil.test/path">network path</a><iframe src="https://evil.test"></iframe><object data="https://evil.test"></object><svg onload="alert(4)"><script>alert(5)</script><text>svg</text></svg><img src="http://evil.test/image.png"><img src="data:image/png,evil"><img src="//evil.test/image.png"><img src="/uploads/../secret.png"><img src="/uploads/name.png" onerror="alert(6)" width="100" class="anything"></p>`)
	for _, forbidden := range []string{
		"onclick", "style=", "color:red", "data-x", "<script", "alert(2)", "javascript:", "data:text/html",
		"href=\"//evil.test", "<iframe", "<object", "<svg", "onload", "http://evil.test/image.png",
		"data:image", "src=\"//evil.test", "/uploads/../secret.png", "onerror", "width=", "class=",
	} {
		if strings.Contains(strings.ToLower(got), strings.ToLower(forbidden)) {
			t.Errorf("sanitized HTML retained forbidden value %q: %s", forbidden, got)
		}
	}
	if !strings.Contains(got, "aman") || !strings.Contains(got, "js") || !strings.Contains(got, "svg") {
		t.Errorf("sanitized HTML did not preserve safe text: %s", got)
	}
}

func TestQuestionHTMLRestrictsAttributesAndTableSpans(t *testing.T) {
	got := QuestionHTML(`<div id="x"><p class="custom" data-kind="x">teks</p><table><tr><td colspan="0" rowspan="9999" style="width:100%">isi</td></tr></table><a href="https://example.test" target="_blank" rel="noreferrer">web</a></div>`)
	for _, forbidden := range []string{"<div", "id=", "class=", "data-kind", "colspan=\"0\"", "rowspan=\"9999\"", "style=", "target=", "rel="} {
		if strings.Contains(strings.ToLower(got), strings.ToLower(forbidden)) {
			t.Errorf("sanitized HTML retained unsupported markup %q: %s", forbidden, got)
		}
	}
	if !strings.Contains(got, "<p>teks</p>") || !strings.Contains(got, "<td>isi</td>") || !strings.Contains(got, `<a href="https://example.test">web</a>`) {
		t.Errorf("sanitized HTML lost allowed markup: %s", got)
	}
}

func TestQuestionHTMLPreservesEdraMathAndCallout(t *testing.T) {
	// Edra 6725ec467c086488044963ae5872e156afcdcdc2 Callout.renderHTML,
	// with the InlineMath/BlockMath.renderHTML output of Tiptap 3.29.2.
	inline := `<span data-type="inline-math" data-latex="x^2 + 1"></span>`
	block := `<div data-type="block-math" data-latex="\frac{-b \pm \sqrt{b^2-4ac}}{2a}"></div>`
	callout := `<div class="callout" emoji="💡"><p>Ingat <strong>rumus</strong> ` + inline + `.</p><p>Gunakan $x^2 + 1$.</p></div>`
	for _, input := range []string{inline, block, callout, `<p>Hasil ` + inline + ` dan $x$.</p>` + block + callout} {
		if got := QuestionHTML(input); got != input {
			t.Errorf("QuestionHTML(%q) = %q, want exact editor markup", input, got)
		}
	}
	// Tiptap may serialize its latex attribute before the fixed data-type marker.
	if got := QuestionHTML(`<span data-latex="x^2 + 1" data-type="inline-math"></span>`); got != inline {
		t.Errorf("attribute order changed math semantics: %s", got)
	}
}

func TestQuestionHTMLMathEscapesAttributeText(t *testing.T) {
	latex := `\text{a "quote", 'apostrophe' & <tag>} + x < y > z`
	for _, marker := range []struct{ tag, kind string }{{"span", "inline-math"}, {"div", "block-math"}} {
		input := `<` + marker.tag + ` data-type="` + marker.kind + `" data-latex="` + html.EscapeString(latex) + `"></` + marker.tag + `>`
		if got := QuestionHTML(input); got != input {
			t.Errorf("math text was lost or not escaped: got %q, want %q", got, input)
		}
	}
	latex = "\\begin{aligned}\nx&=1\\\\\ny&=2\n\\end{aligned}"
	input := `<div data-type="block-math" data-latex="` + html.EscapeString(latex) + `"></div>`
	if got := QuestionHTML(input); got != input {
		t.Errorf("multiline equation was not preserved: %q", got)
	}
}

func TestQuestionHTMLRemovesInvalidEditorWrappers(t *testing.T) {
	tests := map[string]string{
		"unknown math type":       `<span data-type="math" data-latex="x"></span>`,
		"wrong span type":         `<span data-type="block-math" data-latex="x"></span>`,
		"wrong div type":          `<div data-type="inline-math" data-latex="x"></div>`,
		"case sensitive type":     `<span data-type="INLINE-MATH" data-latex="x"></span>`,
		"missing type":            `<span data-latex="x"></span>`,
		"missing latex":           `<span data-type="inline-math"></span>`,
		"empty latex":             `<div data-type="block-math" data-latex=""></div>`,
		"blank latex":             `<div data-type="block-math" data-latex=" &#10; "></div>`,
		"oversized latex":         `<span data-type="inline-math" data-latex="` + strings.Repeat("x", questionMathLatexMaxBytes+1) + `"></span>`,
		"oversized unicode latex": `<span data-type="inline-math" data-latex="` + strings.Repeat("π", questionMathLatexMaxBytes/2+1) + `"></span>`,
		"latex control":           `<span data-type="inline-math" data-latex="x&#1;y"></span>`,
		"duplicate wrong type":    `<span data-type="wrong" data-type="inline-math" data-latex="x"></span>`,
		"math with class":         `<span data-type="inline-math" data-latex="x" class="anything"></span>`,
		"conflicting markers":     `<div data-type="block-math" data-latex="x" class="callout" emoji="💡"></div>`,
		"math with emoji":         `<div data-type="block-math" data-latex="x" emoji="💡"></div>`,
		"math child text":         `<span data-type="inline-math" data-latex="x">teks</span>`,
		"math child markup":       `<div data-type="block-math" data-latex="x"><p>teks</p></div>`,
		"math child script":       `<span data-type="inline-math" data-latex="x"><script>alert(1)</script></span>`,
		"math child comment":      `<span data-type="inline-math" data-latex="x"><!-- comment --></span>`,
		"unclosed math":           `<span data-type="inline-math" data-latex="x">`,
		"self closing math":       `<span data-type="inline-math" data-latex="x"/>`,
		"wrong callout tag":       `<span class="callout" emoji="💡"><p>teks</p></span>`,
		"wrong callout class":     `<div class="other" emoji="💡"><p>teks</p></div>`,
		"extra callout class":     `<div class="callout other" emoji="💡"><p>teks</p></div>`,
		"no callout marker":       `<div emoji="💡"><p>teks</p></div>`,
		"callout with latex":      `<div class="callout" emoji="💡" data-latex="x"><p>teks</p></div>`,
		"callout with type":       `<div class="callout" emoji="💡" data-type="anything"><p>teks</p></div>`,
		"duplicate callout class": `<div class="other" class="callout" emoji="💡"><p>teks</p></div>`,
		"empty emoji":             `<div class="callout" emoji=""><p>teks</p></div>`,
		"oversized emoji":         `<div class="callout" emoji="` + strings.Repeat("💡", questionCalloutEmojiMaxRunes+1) + `"><p>teks</p></div>`,
		"html emoji":              `<div class="callout" emoji="&lt;img/src=x&gt;"><p>teks</p></div>`,
		"quoted emoji":            `<div class="callout" emoji="&quot;"><p>teks</p></div>`,
		"emoji control":           `<div class="callout" emoji="&#10;"><p>teks</p></div>`,
		"emoji bidi":              `<div class="callout" emoji="&#x202e;"><p>teks</p></div>`,
		"unclosed callout":        `<div class="callout" emoji="💡"><p>teks</p>`,
		"mismatched wrappers":     `<div class="callout" emoji="💡"><span></div></span>`,
		"orphan closing tags":     `</span></div>`,
		"arbitrary wrappers":      `<div class="anything" data-test="x"><span data-test="y">teks</span></div>`,
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			got := QuestionHTML(input)
			for _, forbidden := range []string{"<span", "</span", "<div", "</div", "data-", "class=", "emoji=", "<script", "alert(1)"} {
				if strings.Contains(got, forbidden) {
					t.Errorf("invalid wrapper retained %q: %s", forbidden, got)
				}
			}
			if strings.Contains(input, "teks") && !strings.Contains(got, "teks") {
				t.Errorf("invalid wrapper lost safe text: %s", got)
			}
		})
	}
}

func TestQuestionHTMLNeutralizesDuplicateEditorAttrs(t *testing.T) {
	tests := []struct{ input, want string }{
		{`<span data-type="inline-math" data-type="wrong" data-latex="x"></span>`, `<span data-type="inline-math" data-latex="x"></span>`},
		{`<div data-type="block-math" data-latex="x" data-latex="y"></div>`, `<div data-type="block-math" data-latex="x"></div>`},
		{`<div class="callout" emoji="💡" emoji="&lt;img&gt;"><p>teks</p></div>`, `<div class="callout" emoji="💡"><p>teks</p></div>`},
	}
	for _, test := range tests {
		if got := QuestionHTML(test.input); got != test.want {
			t.Errorf("duplicate attributes were not neutralized: got %q, want %q", got, test.want)
		}
	}
}

func TestQuestionHTMLBoundsMathAndAllowsPlainCalloutIcons(t *testing.T) {
	latex := strings.Repeat("x", questionMathLatexMaxBytes)
	math := `<span data-type="inline-math" data-latex="` + latex + `"></span>`
	if got := QuestionHTML(math); got != math {
		t.Error("equation at the size limit was not retained")
	}
	for _, emoji := range []string{"💡", "⚠️", "👩🏽‍🏫", "🇮🇩", "i", strings.Repeat("💡", questionCalloutEmojiMaxRunes)} {
		input := `<div class="callout" emoji="` + emoji + `"><p>Catatan.</p></div>`
		if got := QuestionHTML(input); got != input {
			t.Errorf("plain icon %q was not retained: %s", emoji, got)
		}
	}
	// Edra's parser supplies its default icon when the optional attribute is absent.
	input := `<div class="callout"><p>Catatan.</p></div>`
	if got := QuestionHTML(input); got != input {
		t.Errorf("callout without explicit icon was not retained: %s", got)
	}
}

func TestQuestionHTMLKeepsEditorWrappersWithoutWeakeningXSSPolicy(t *testing.T) {
	got := QuestionHTML(`<script>alert(1)</script><style>evil-css</style><span data-type="inline-math" data-latex="x &lt; y" onclick="alert(2)" style="color:red" data-extra="z" id="m"></span><div class="callout" emoji="💡" onmouseover="alert(3)" style="color:red" data-extra="z" id="c"><p onclick="alert(4)">Aman <a href="javascript:alert(5)">js</a><a href="https://example.test">web</a></p><script>alert(6)</script><svg onload="alert(7)"><script>alert(8)</script></svg><iframe src="https://evil.test"></iframe><video src="https://evil.test"></video><audio src="https://evil.test"></audio><embed src="https://evil.test"><ul data-type="taskList"><li data-type="taskItem" data-checked="true"><label><input type="checkbox" checked><span>Task</span></label><div>Item</div></li></ul><img src="/uploads/diagram.png" onerror="alert(9)"></div>`)
	for _, want := range []string{
		`<span data-type="inline-math" data-latex="x &lt; y"></span>`,
		`<div class="callout" emoji="💡">`, `<p>Aman js<a href="https://example.test">web</a></p>`,
		`<ul><li>TaskItem</li></ul>`, `<img src="/uploads/diagram.png">`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("safe editor content missing %q: %s", want, got)
		}
	}
	for _, forbidden := range []string{"<script", "alert(", "<style", "evil-css", "onclick", "onmouseover", "onload", "onerror", "style=", "data-extra", "id=", "javascript:", "<svg", "<iframe", "<video", "<audio", "<embed", "<input", "<label", "taskList", "taskItem", "data-checked", "<span>"} {
		if strings.Contains(got, forbidden) {
			t.Errorf("sanitized editor content retained %q: %s", forbidden, got)
		}
	}
}

func TestQuestionHTMLEditorOutputIsIdempotent(t *testing.T) {
	input := `<div class="other"><p>$x$ <span data-type="inline-math" data-latex="x &lt; y &amp; &quot;a&quot;" onclick="bad()"></span></p><div class="callout" emoji="💡"><p>Ingat <em>rumus</em>.</p><div data-type="block-math" data-latex="\sum_{i=1}^{n} i"></div></div></div>`
	once := QuestionHTML(input)
	if twice := QuestionHTML(once); twice != once {
		t.Errorf("re-sanitization changed editor output: once %q, twice %q", once, twice)
	}
}

func TestQuestionHTMLDoesNotJoinTextIntoEditorMarkers(t *testing.T) {
	tests := map[string]string{
		"oversized latex":     `<<span></span>span data-type="inline-math" data-latex="` + strings.Repeat("x", 2049) + `"><<span></span>/span>`,
		"forbidden emoji":     `<<span></span>div class="callout" emoji="&lt;script&gt;"><p>Catatan.</p><<span></span>/div>`,
		"conflicting markers": `<<span></span>div data-type="block-math" data-latex="x" class="callout" emoji="💡"><<span></span>/div>`,
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			got := QuestionHTML(input)
			if strings.Contains(got, "<span") || strings.Contains(got, "<div") {
				t.Errorf("text became an unvalidated editor marker: %q", got)
			}
			if twice := QuestionHTML(got); twice != got {
				t.Errorf("normalization is not idempotent: first length=%d second=%q", len(got), twice)
			}
		})
	}
}

func TestQuestionHTMLTextSerializationDoesNotExposeRawText(t *testing.T) {
	for _, input := range []string{
		`<script><span data-type="inline-math" data-latex="x"></span>bad()</script>`,
		`<style><div class="callout" emoji="💡"><p>bad-css</p></div></style>`,
		`<script><!--<script><div class="callout" emoji="💡">bad()</div></script>--></script>`,
		`<script><<span></span>span data-type="inline-math" data-latex="x">bad()</script>`,
		`<script>unclosed <div class="callout" emoji="💡">bad()`,
	} {
		if got := QuestionHTML(input); got != "" {
			t.Errorf("raw text was exposed: input=%q output=%q", input, got)
		}
	}
	want := `<p>&lt;span data-type=&#34;inline-math&#34; data-latex=&#34;x&#34;&gt;&lt;/span&gt; &amp; $x$</p>`
	if got := QuestionHTML(want); got != want {
		t.Errorf("ordinary escaped text changed: got=%q want=%q", got, want)
	}
}
