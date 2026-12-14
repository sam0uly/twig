package html_test

import (
	"bytes"
	"strings"
	"sync"
	"testing"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/format/html"
	"samouly.fun/twig/crayon/theme"
)

func TestInlineStylesClassesAndCSS(t *testing.T) {
	lang := crayon.Lookup("go")
	src := "func f() int { return 1 }\n"

	inline := html.FormatString(lang, src, theme.GitHubDark)
	if !strings.Contains(inline, `<span style="color:#ff7b72;">func</span>`) {
		t.Fatalf("inline HTML missing expected keyword span: %s", inline)
	}

	classed := html.New(html.Options{
		Theme:       theme.Dracula,
		WithClasses: true,
		ClassPrefix: "hl-",
		Standalone:  true,
		LineNumbers: true,
		StartLine:   5,
	})
	out := classed.FormatString(lang, src)
	if !strings.HasPrefix(out, `<pre class="hl-pre"><code>`) || !strings.HasSuffix(out, "</code></pre>") {
		t.Fatalf("standalone wrapper malformed: %s", out)
	}
	if !strings.Contains(out, `<span class="hl-ln">5 </span>`) {
		t.Fatalf("line number missing: %s", out)
	}
	if !strings.Contains(out, `<span class="hl-kw">func</span>`) {
		t.Fatalf("class span missing: %s", out)
	}

	css := html.CSS(theme.Dracula, "hl-")
	if !strings.Contains(css, `.hl-pre { background-color:#282a36;color:#f8f8f2; }`) ||
		!strings.Contains(css, `.hl-kw { color:#ff79c6; }`) {
		t.Fatalf("CSS output unexpected:\n%s", css)
	}

	// Adversarial prefix characters must be sanitized safely.
	adv := html.New(html.Options{WithClasses: true, ClassPrefix: `"><script>`}).FormatString(lang, "return\n")
	if strings.Contains(adv, `<script>`) {
		t.Fatalf("unsanitized ClassPrefix leaked into HTML: %s", adv)
	}
}

func TestXSSEscapingNilAndClamping(t *testing.T) {
	var nilFmt *html.Formatter
	escaped := nilFmt.FormatString(nil, `<script>alert("x&y'z")</script>`)
	want := `&lt;script&gt;alert(&quot;x&amp;y&#39;z&quot;)&lt;/script&gt;`
	if escaped != want {
		t.Fatalf("escaped = %q, want %q", escaped, want)
	}

	standaloneEmpty := html.New(html.Options{Standalone: true}).FormatString(nil, "")
	if standaloneEmpty != `<pre style="background-color:#201f26;color:#ecebf0;"><code></code></pre>` {
		t.Fatalf("empty standalone HTML = %s", standaloneEmpty)
	}

	idx := crayon.IndexDocument(crayon.Lookup("go"), "const a = 2\n")
	var b1, b2 bytes.Buffer
	if err := html.New(html.Options{}).FormatTokens(&b1, "const a = 2", idx.Line(1)); err != nil {
		t.Fatalf("FormatTokens error: %v", err)
	}
	spans := crayon.Tokenize(crayon.Lookup("go"), "const a = 2\n")[0]
	if err := html.New(html.Options{}).FormatLine(&b2, "const a = 2", spans); err != nil {
		t.Fatalf("FormatLine error: %v", err)
	}
	if b1.String() != b2.String() {
		t.Fatalf("FormatTokens = %q != FormatLine = %q", b1.String(), b2.String())
	}

	var clamped bytes.Buffer
	if err := html.New(html.Options{WithClasses: true}).FormatLine(&clamped, "<a&b>", []crayon.Span{
		{Start: -2, End: 2, Class: crayon.Tag},
		{Start: 1, End: 99, Class: crayon.Keyword},
	}); err != nil {
		t.Fatalf("clamped FormatLine error: %v", err)
	}
	if !strings.Contains(clamped.String(), "&lt;a") || !strings.Contains(clamped.String(), "&amp;b&gt;") {
		t.Fatalf("clamped escaped HTML = %s", clamped.String())
	}
}

func TestConcurrentHTMLFormatting(t *testing.T) {
	f := html.New(html.Options{Theme: theme.CatppuccinMocha, Standalone: true, LineNumbers: true})
	lang := crayon.Lookup("go")
	const src = "package p\nfunc g() int { return 7 }\n"
	want := f.FormatString(lang, src)

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				if got := f.FormatString(lang, src); got != want {
					t.Errorf("concurrent FormatString mismatch")
					return
				}
			}
		}()
	}
	wg.Wait()
}
