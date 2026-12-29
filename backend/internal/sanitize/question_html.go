package sanitize

import (
	"io"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
)

var questionHTMLPolicy = newQuestionHTMLPolicy()

const (
	questionMathLatexMaxBytes    = 2048
	questionCalloutEmojiMaxRunes = 16
)

var (
	questionLinkURLPattern  = regexp.MustCompile(`(?i)^https?://[^\s]+$`)
	questionImageURLPattern = regexp.MustCompile(`(?i)^(?:https://[^\s]+|/uploads/[a-z0-9][a-z0-9._-]*)$`)
	questionTableSpan       = regexp.MustCompile(`^(?:[1-9][0-9]{0,2}|1000)$`)
	questionTableScope      = regexp.MustCompile(`^(?:row|col|rowgroup|colgroup)$`)
	questionInlineMathType  = regexp.MustCompile(`^inline-math$`)
	questionBlockMathType   = regexp.MustCompile(`^block-math$`)
	questionCalloutClass    = regexp.MustCompile(`^callout$`)
)

func newQuestionHTMLPolicy() *bluemonday.Policy {
	policy := bluemonday.NewPolicy()
	policy.AllowElements(
		"p", "br", "h1", "h2", "h3", "h4", "h5", "h6",
		"strong", "b", "em", "i", "s", "del",
		"ul", "ol", "li", "blockquote", "code", "pre", "hr", "a",
		"table", "caption", "colgroup", "col", "thead", "tbody", "tfoot", "tr", "th", "td", "img",
	)
	policy.AllowAttrs("href").Matching(questionLinkURLPattern).OnElements("a")
	policy.AllowAttrs("title").OnElements("a", "img")
	policy.AllowAttrs("src").Matching(questionImageURLPattern).OnElements("img")
	policy.AllowAttrs("alt").OnElements("img")
	policy.AllowAttrs("colspan", "rowspan").Matching(questionTableSpan).OnElements("th", "td")
	policy.AllowAttrs("span").Matching(questionTableSpan).OnElements("col")
	policy.AllowAttrs("scope").Matching(questionTableScope).OnElements("th")
	// Attribute policies alone cannot require a marker and its payload together.
	// questionEditorHTML validates these wrappers before this policy is applied.
	// Do not allow attribute-free div/span or arbitrary data attributes/classes.
	policy.AllowAttrs("data-type").Matching(questionInlineMathType).OnElements("span")
	policy.AllowAttrs("data-type").Matching(questionBlockMathType).OnElements("div")
	policy.AllowAttrs("data-latex").OnElements("span", "div")
	policy.AllowAttrs("class").Matching(questionCalloutClass).OnElements("div")
	policy.AllowAttrs("emoji").OnElements("div")
	policy.AllowURLSchemeWithCustomPolicy("http", absoluteQuestionURL)
	policy.AllowURLSchemeWithCustomPolicy("https", absoluteQuestionURL)
	// Relative URLs are constrained per attribute above. This permits only
	// /uploads/<filename> for images; anchors still require absolute HTTP(S).
	policy.AllowRelativeURLs(true)
	return policy
}

func absoluteQuestionURL(value *url.URL) bool {
	return value != nil && value.IsAbs() && value.Host != "" && value.Hostname() != "" && value.User == nil &&
		(strings.EqualFold(value.Scheme, "http") || strings.EqualFold(value.Scheme, "https"))
}

// QuestionHTML sanitizes stored question rich text using a policy separate from
// the narrower lesson chapter policy. LaTeX remains inert attribute text, not
// validated TeX; a renderer must keep KaTeX trust disabled and bound expansion.
func QuestionHTML(value string) string {
	return questionHTMLPolicy.Sanitize(questionEditorHTML(value))
}

// questionEditorHTML admits only the serialized math/callout wrappers used by
// Edra 6725ec467c086488044963ae5872e156afcdcdc2 and Tiptap mathematics 3.29.2:
//
//	src/lib/edra/tiptap/extensions/Callout.ts (class="callout", emoji attribute)
//	@tiptap/extension-mathematics/src/extensions/{InlineMath,BlockMath}.ts
//
// Bluemonday remains the final authority for all HTML, including wrapper content.
// Preserve other markup for its existing handling of scripts and URLs, but
// serialize text tokens: removing an invalid wrapper must never join a literal
// "<" to adjacent text and create an unvalidated marker. Script/style tags stay
// intact so their text is still discarded by the final policy, not displayed.
// Invalid wrappers are unwrapped, not their safe textual content.
func questionEditorHTML(value string) string {
	type wrapper struct {
		name  string
		start int
		keep  bool
		math  bool
	}
	var parts []string
	var wrappers []wrapper
	tokenizer := html.NewTokenizer(strings.NewReader(value))
	for {
		if tokenizer.Next() == html.ErrorToken {
			if tokenizer.Err() != io.EOF {
				return ""
			}
			break
		}
		raw := string(tokenizer.Raw())
		token := tokenizer.Token()
		if token.Type == html.TextToken {
			raw = token.String()
		}
		if len(wrappers) > 0 {
			top := &wrappers[len(wrappers)-1]
			// Tiptap math serializes as an empty atom, never rendered KaTeX HTML.
			if top.math && !(token.Type == html.EndTagToken && token.Data == top.name) {
				parts[top.start] = ""
				top.keep = false
				top.math = false
			}
		}
		if token.Data != "span" && token.Data != "div" ||
			(token.Type != html.StartTagToken && token.Type != html.EndTagToken && token.Type != html.SelfClosingTagToken) {
			parts = append(parts, raw)
			continue
		}
		switch token.Type {
		case html.StartTagToken:
			attrs, math := questionEditorAttrs(token)
			frame := wrapper{name: token.Data, start: len(parts), keep: len(attrs) > 0, math: math}
			parts = append(parts, "")
			if frame.keep {
				token.Attr = attrs
				parts[frame.start] = token.String()
			}
			wrappers = append(wrappers, frame)
		case html.EndTagToken:
			if len(wrappers) == 0 {
				continue
			}
			top := wrappers[len(wrappers)-1]
			if top.name != token.Data {
				// Reject crossing/mismatched wrappers rather than repairing them
				// into a valid renderer marker. Clearing the stack is linear even
				// for deeply nested input with many unmatched closing tags.
				for _, frame := range wrappers {
					parts[frame.start] = ""
				}
				wrappers = nil
				continue
			}
			if top.keep {
				parts = append(parts, token.String())
			}
			wrappers = wrappers[:len(wrappers)-1]
		case html.SelfClosingTagToken:
			// Self-closing div/span are not Edra output (or HTML void elements).
		}
	}
	for _, frame := range wrappers {
		parts[frame.start] = ""
	}
	return strings.Join(parts, "")
}

func questionEditorAttrs(token html.Token) ([]html.Attribute, bool) {
	// x/net/html normalizes duplicate attributes to the browser's first value;
	// reserialization emits only that validated value, never conflicting copies.
	attrs := make(map[string]string, 4)
	for _, attr := range token.Attr {
		switch attr.Key {
		case "data-type", "data-latex", "class", "emoji":
			if _, duplicate := attrs[attr.Key]; duplicate {
				return nil, false
			}
			attrs[attr.Key] = attr.Val
		}
	}
	typeValue, hasType := attrs["data-type"]
	latex, hasLatex := attrs["data-latex"]
	class, hasClass := attrs["class"]
	emoji, hasEmoji := attrs["emoji"]
	if hasType || hasLatex {
		validType := token.Data == "span" && typeValue == "inline-math" ||
			token.Data == "div" && typeValue == "block-math"
		if !validType || hasClass || hasEmoji || strings.TrimSpace(latex) == "" ||
			len(latex) > questionMathLatexMaxBytes || !utf8.ValidString(latex) {
			return nil, false
		}
		for _, r := range latex {
			if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
				return nil, false
			}
		}
		return []html.Attribute{{Key: "data-type", Val: typeValue}, {Key: "data-latex", Val: latex}}, true
	}
	if token.Data != "div" || class != "callout" || hasEmoji && !questionCalloutEmoji(emoji) {
		return nil, false
	}
	result := []html.Attribute{{Key: "class", Val: "callout"}}
	if hasEmoji {
		result = append(result, html.Attribute{Key: "emoji", Val: emoji})
	}
	return result, false
}

func questionCalloutEmoji(value string) bool {
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > questionCalloutEmojiMaxRunes {
		return false
	}
	for _, r := range value {
		// Permit joined/skin-tone/flag emoji, but no HTML, control or bidi text.
		if unicode.IsControl(r) || unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) && r != '\u200d' || strings.ContainsRune("<>&\"'`", r) {
			return false
		}
	}
	return true
}
