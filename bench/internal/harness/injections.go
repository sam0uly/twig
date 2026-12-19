package harness

import (
	"strings"

	gotreesitter "github.com/odvcencio/gotreesitter"
)

// htmlInjectionQuery enables nested JavaScript/CSS highlighting for HTML
// <script> and <style> elements, matching the real product behavior and
// tree-sitter's injection model.
const htmlInjectionQuery = `
(script_element
  (start_tag (tag_name) @injection.language)
  (raw_text) @injection.content)
(style_element
  (start_tag (tag_name) @injection.language)
  (raw_text) @injection.content)
`

func init() {
	gotreesitter.RegisterHighlighterInjection("html", gotreesitter.HighlighterInjectionSpec{
		Query:           htmlInjectionQuery,
		ResolveLanguage: resolveHTMLInjection,
	})
}

func resolveHTMLInjection(hint string) (*gotreesitter.Language, string, func([]byte) gotreesitter.TokenSource, bool) {
	switch strings.ToLower(strings.TrimSpace(hint)) {
	case "script":
		hint = "javascript"
	case "style":
		hint = "css"
	default:
		return nil, "", nil, false
	}
	e := tsGrammarByName(hint)
	if e == nil || strings.TrimSpace(e.HighlightQuery) == "" {
		return nil, "", nil, false
	}
	lang := e.Language()
	if lang == nil {
		return nil, "", nil, false
	}
	var factory func([]byte) gotreesitter.TokenSource
	if e.TokenSourceFactory != nil {
		f := e.TokenSourceFactory
		factory = func(src []byte) gotreesitter.TokenSource { return f(src, lang) }
	}
	return lang, e.HighlightQuery, factory, true
}
