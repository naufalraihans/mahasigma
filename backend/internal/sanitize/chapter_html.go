package sanitize

import (
	"net/url"
	"strings"

	"github.com/microcosm-cc/bluemonday"
)

var chapterHTMLPolicy = newChapterHTMLPolicy()

func newChapterHTMLPolicy() *bluemonday.Policy {
	policy := bluemonday.NewPolicy()
	policy.AllowElements(
		"p", "br", "h1", "h2", "h3", "h4", "h5", "h6",
		"strong", "em", "s", "ul", "ol", "li", "blockquote",
		"code", "pre", "hr", "a",
	)
	policy.AllowAttrs("href").OnElements("a")
	policy.AllowURLSchemeWithCustomPolicy("http", absoluteHTTPURL)
	policy.AllowURLSchemeWithCustomPolicy("https", absoluteHTTPURL)
	policy.AllowRelativeURLs(false)
	return policy
}

func absoluteHTTPURL(value *url.URL) bool {
	return value != nil && value.IsAbs() && value.Host != "" && value.Hostname() != "" &&
		(strings.EqualFold(value.Scheme, "http") || strings.EqualFold(value.Scheme, "https"))
}

// ChapterHTML returns markup restricted to the small set of elements supported
// by the lesson editor. It is safe to persist and render as chapter content.
func ChapterHTML(value string) string {
	return chapterHTMLPolicy.Sanitize(value)
}
