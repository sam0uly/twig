package annotate_test

import (
	"strings"
	"testing"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/annotate"
	"samouly.fun/twig/crayon/theme"
)

func TestKindsSeveritiesAndLayers(t *testing.T) {
	if annotate.Link.String() != "Link" || annotate.KindLink != annotate.Link {
		t.Fatalf("unexpected link kind: %v %v", annotate.Link, annotate.KindLink)
	}
	if annotate.Swatch.String() != "Swatch" || annotate.Diagnostic.String() != "Diagnostic" || annotate.Prose.String() != "Prose" {
		t.Fatalf("unexpected kind names")
	}
	if annotate.Kind(99).String() != "Unknown" {
		t.Fatalf("invalid kind string = %q", annotate.Kind(99).String())
	}
	if annotate.Error.String() != "error" || annotate.Warning.String() != "warning" ||
		annotate.Info.String() != "info" || annotate.Hint.String() != "hint" {
		t.Fatalf("unexpected severity names")
	}
	if annotate.Severity(99).String() != "unknown" {
		t.Fatalf("invalid severity string = %q", annotate.Severity(99).String())
	}
	if annotate.Link.Layer() <= annotate.Diagnostic.Layer() ||
		annotate.Diagnostic.Layer() <= annotate.Prose.Layer() ||
		annotate.Prose.Layer() <= annotate.Swatch.Layer() {
		t.Fatalf("layer ordering is not Swatch < Prose < Diagnostic < Link")
	}
	if annotate.LayerSwatch.String() != "Swatch" || annotate.Layer(99).String() != "Unknown" {
		t.Fatalf("unexpected layer names")
	}
}

func TestOverlayClippingAndResolution(t *testing.T) {
	src := "ab\ncdé\nx"
	overlays := []annotate.Overlay{
		{Start: 3, End: 7, Kind: annotate.Diagnostic, Severity: annotate.Error, Message: "bad"},
		{Start: -5, End: 2, Kind: annotate.Prose, Text: "lead"},
		{Start: 4, End: 4, Kind: annotate.Link, URL: "https://empty.example"}, // empty: dropped
		{Start: 7, End: 3, Kind: annotate.Swatch, Color: theme.RGB(1, 2, 3)},
		{Start: 0, End: 100, Kind: annotate.Kind(42)}, // invalid kind
		{Start: 0, End: 100, Kind: annotate.Link, URL: "https://clip.example"},
	}
	got := annotate.Resolve(src, overlays)
	if len(got) != 3 {
		t.Fatalf("Resolve returned %d annotations, want 3: %+v", len(got), got)
	}
	prose := got[0]
	if prose.Kind != annotate.Prose || prose.Start != 0 || prose.End != 2 || prose.Text != "lead" {
		t.Fatalf("unexpected prose annotation: %+v", prose)
	}
	if prose.StartLine != 1 || prose.StartColumn != 1 || prose.EndLine != 1 || prose.EndColumn != 3 {
		t.Fatalf("unexpected prose coordinates: %+v", prose)
	}
	link := got[1]
	if link.Kind != annotate.Link || link.Start != 0 || link.End != len(src) || link.URL != "https://clip.example" {
		t.Fatalf("unexpected clipped link annotation: %+v", link)
	}
	if link.StartLine != 1 || link.StartColumn != 1 || link.EndLine != 3 || link.EndColumn != 2 {
		t.Fatalf("unexpected clipped link coordinates: %+v", link)
	}
	diag := got[2]
	if diag.Kind != annotate.Diagnostic || diag.Start != 3 || diag.End != 7 || diag.Message != "bad" {
		t.Fatalf("unexpected diagnostic annotation: %+v", diag)
	}
	if diag.StartLine != 2 || diag.StartColumn != 1 || diag.EndLine != 2 || diag.EndColumn != 4 {
		t.Fatalf("unexpected diagnostic coordinates: %+v", diag)
	}

	// UTF-8 rune boundary snapping: "aébc" has é at bytes [1,3).
	utf8Src := "aébc"
	if ov, ok := (annotate.Overlay{Start: 2, End: 4, Kind: annotate.Link, URL: "u"}).Clip(utf8Src); !ok || ov.Start != 3 || ov.End != 4 {
		t.Fatalf("start snap = %+v, ok=%v; want [3,4)", ov, ok)
	}
	if _, ok := (annotate.Overlay{Start: 1, End: 2, Kind: annotate.Link, URL: "u"}).Clip(utf8Src); ok {
		t.Fatalf("overlay ending inside a rune should be dropped after snapping inward")
	}
	if got := annotate.Resolve("", []annotate.Overlay{{Start: 0, End: 1, Kind: annotate.Prose, Text: "x"}}); len(got) != 0 {
		t.Fatalf("empty source resolve = %+v", got)
	}
	if got := annotate.Annotations("abc", nil); len(got) != 0 {
		t.Fatalf("nil overlays resolve = %+v", got)
	}
}

func TestRenderANSILayersLinksAndSafety(t *testing.T) {
	if got := annotate.RenderANSI(crayon.Lookup("go"), "", nil, nil); got != "" {
		t.Fatalf("empty ANSI render = %q", got)
	}
	plainSrc := "click here"
	lang := crayon.Lookup("go")
	if got := annotate.RenderANSI(lang, plainSrc, nil, nil); got != plainSrc {
		t.Fatalf("nil-lang ANSI render = %q, want %q", got, plainSrc)
	}

	link := annotate.Overlay{Start: 0, End: 5, Kind: annotate.Link, URL: "https://example.com/a?b=1"}
	out := annotate.RenderANSI(lang, plainSrc, theme.Default, []annotate.Overlay{link})
	if !strings.Contains(out, "\x1b]8;;https://example.com/a?b=1\x1b\\") {
		t.Fatalf("ANSI link missing OSC 8 target: %q", out)
	}
	if stripANSI(out) != plainSrc {
		t.Fatalf("ANSI link corrupted text: %q -> %q", out, stripANSI(out))
	}

	// Control characters in URLs must not escape the OSC 8 payload.
	evil := annotate.Overlay{Start: 0, End: 5, Kind: annotate.Link, URL: "https://x\x1b]0;owned\x07"}
	out = annotate.RenderANSI(lang, plainSrc, theme.Default, []annotate.Overlay{evil})
	if strings.Contains(out, "\x1b]0;owned") {
		t.Fatalf("ANSI URL leaked terminal control sequence: %q", out)
	}
	if stripANSI(out) != plainSrc {
		t.Fatalf("evil link corrupted text: %q", out)
	}

	src := "abc"
	layered := []annotate.Overlay{
		{Start: 0, End: 3, Kind: annotate.Swatch, Color: theme.RGB(255, 0, 0)},
		{Start: 0, End: 2, Kind: annotate.Diagnostic, Severity: annotate.Error, Message: "bad"},
		{Start: 1, End: 3, Kind: annotate.Prose, Text: "note"},
		{Start: 0, End: 3, Kind: annotate.Link, URL: "https://x.test"},
	}
	out = annotate.RenderANSI(nil, src, theme.GitHubDark, layered)
	if stripANSI(out) != src {
		t.Fatalf("layered ANSI corrupted text: %q -> %q", out, stripANSI(out))
	}
	if !strings.Contains(out, "4;48;2;255;0;0m") {
		t.Fatalf("diagnostic/link underline or swatch background missing: %q", out)
	}
	if !strings.Contains(out, "3;4;48;2;255;0;0m") {
		t.Fatalf("prose italic layer missing: %q", out)
	}

	// Later same-kind overlays win on conflicting attributes.
	out = annotate.RenderANSI(nil, src, theme.Default, []annotate.Overlay{
		{Start: 0, End: 3, Kind: annotate.Swatch, Color: theme.RGB(255, 0, 0)},
		{Start: 0, End: 3, Kind: annotate.Swatch, Color: theme.RGB(0, 0, 255)},
	})
	if strings.Contains(out, "255;0;0") || !strings.Contains(out, "48;2;0;0;255m") {
		t.Fatalf("later swatch did not win: %q", out)
	}

	// Multi-line overlays decorate each line without consuming newlines.
	multi := "ab\ncd"
	out = annotate.RenderANSI(nil, multi, theme.Default, []annotate.Overlay{
		{Start: 0, End: len(multi), Kind: annotate.Link, URL: "https://multi.test"},
	})
	if stripANSI(out) != multi {
		t.Fatalf("multi-line ANSI corrupted text: %q", out)
	}
	if strings.Count(out, "\x1b]8;;https://multi.test\x1b\\") != 2 {
		t.Fatalf("multi-line link should wrap each line once: %q", out)
	}

	// NoColor emits raw source text only.
	out = annotate.New(annotate.Options{NoColor: true}).RenderANSI(lang, "package main\n", layered[:2])
	if out != "package main\n" {
		t.Fatalf("NoColor ANSI = %q", out)
	}
}

func TestRenderHTMLMarkupEscapingAndOptions(t *testing.T) {
	lang := crayon.Lookup("go")
	xss := `<script>alert("x&y'z")</script>`
	want := `&lt;script&gt;alert(&quot;x&amp;y&#39;z&quot;)&lt;/script&gt;`
	if got := annotate.RenderHTML(nil, xss, nil, nil); got != want {
		t.Fatalf("escaped HTML = %q, want %q", got, want)
	}
	if got := annotate.RenderHTML(lang, "", nil, []annotate.Overlay{{Start: 0, End: 1, Kind: annotate.Prose, Text: "x"}}); got != "" {
		t.Fatalf("empty HTML render = %q", got)
	}
	if got := annotate.New(annotate.Options{Standalone: true}).RenderHTML(nil, "", nil); got != "<pre><code></code></pre>" {
		t.Fatalf("standalone empty HTML = %q", got)
	}

	src := "func f() int { return 1 }\n"
	inline := annotate.RenderHTML(lang, src, theme.GitHubDark, nil)
	if !strings.Contains(inline, `<span style="color:#ff7b72;">func</span>`) {
		t.Fatalf("inline HTML lost keyword styling: %s", inline)
	}

	overlays := []annotate.Overlay{
		{Start: 0, End: 4, Kind: annotate.Link, URL: `https://example.com/?a=1&b="2"`},
		{Start: 0, End: 4, Kind: annotate.Diagnostic, Severity: annotate.Error, Message: `<b>&"msg"</b>`},
		{Start: 0, End: 4, Kind: annotate.Prose, Text: `<i>note</i>`},
		{Start: 0, End: 4, Kind: annotate.Swatch, Color: theme.RGB(255, 0, 0)},
	}
	out := annotate.RenderHTML(lang, "func x", theme.GitHubDark, overlays)
	if !strings.Contains(out, `<a class="crayon-link" href="https://example.com/?a=1&amp;b=&quot;2&quot;">`) {
		t.Fatalf("HTML link href not safely escaped: %s", out)
	}
	if !strings.Contains(out, `class="crayon-diagnostic crayon-diagnostic-error" data-severity="error" title="&lt;b&gt;&amp;&quot;msg&quot;&lt;/b&gt;"`) {
		t.Fatalf("HTML diagnostic markup missing/unescaped: %s", out)
	}
	if !strings.Contains(out, `class="crayon-prose" title="&lt;i&gt;note&lt;/i&gt;"`) {
		t.Fatalf("HTML prose markup missing/unescaped: %s", out)
	}
	if !strings.Contains(out, `class="crayon-swatch" data-color="#ff0000"`) || !strings.Contains(out, "background-color:#ff0000;") {
		t.Fatalf("HTML swatch markup missing: %s", out)
	}
	if strings.Contains(out, "<b>") || strings.Contains(out, "<i>") || strings.Contains(out, "<script>") {
		t.Fatalf("HTML annotation leaked raw markup: %s", out)
	}
	// Link is the outermost annotation layer, followed by diagnostic, prose,
	// and swatch.
	li := strings.Index(out, `<a class="crayon-link"`)
	di := strings.Index(out, `class="crayon-diagnostic`)
	pi := strings.Index(out, `class="crayon-prose"`)
	si := strings.Index(out, `class="crayon-swatch"`)
	if li < 0 || li >= di || di >= pi || pi >= si {
		t.Fatalf("HTML annotation layer order unexpected (%d,%d,%d,%d): %s", li, di, pi, si, out)
	}

	// Active URL schemes are neutralized rather than emitted in href.
	evil := annotate.RenderHTML(nil, "x", theme.Default, []annotate.Overlay{
		{Start: 0, End: 1, Kind: annotate.Link, URL: "javascript:alert(1)"},
	})
	if strings.Contains(evil, "href=") || strings.Contains(evil, "javascript:") || !strings.Contains(evil, `class="crayon-link"`) {
		t.Fatalf("unsafe URL not neutralized: %s", evil)
	}

	// Clipping and per-line splitting apply to HTML too.
	multi := "ab\ncd"
	out = annotate.RenderHTML(nil, multi, theme.Default, []annotate.Overlay{
		{Start: 0, End: len(multi), Kind: annotate.Link, URL: "https://multi.test"},
		{Start: 50, End: 60, Kind: annotate.Prose, Text: "outside"},
	})
	if strings.Count(out, `href="https://multi.test"`) != 2 ||
		!strings.Contains(out, `<span style="text-decoration:underline;">ab</span>`) ||
		!strings.Contains(out, `<span style="text-decoration:underline;">cd</span>`) {
		t.Fatalf("multi-line HTML link unexpected: %s", out)
	}
	if strings.Contains(out, "outside") {
		t.Fatalf("out-of-bounds overlay rendered: %s", out)
	}

	var nilRenderer *annotate.Renderer
	if got := nilRenderer.RenderHTML(nil, "a<b", nil); got != "a&lt;b" {
		t.Fatalf("nil Renderer fallback = %q", got)
	}
}

func TestDocumentAndRendererSideChannels(t *testing.T) {
	src := "x := 1\nprintln(x)\n"
	overlays := []annotate.Overlay{
		{Start: 0, End: 1, Kind: annotate.Diagnostic, Severity: annotate.Warning, Message: "shadow"},
		{Start: 7, End: 14, Kind: annotate.Prose, Text: "debug call"},
	}
	doc := annotate.Document{Lang: crayon.Lookup("go"), Source: src, Overlays: overlays}
	notes := doc.Annotations()
	if len(notes) != 2 {
		t.Fatalf("Document.Annotations = %+v", notes)
	}
	if notes[0].Kind != annotate.Diagnostic || notes[0].Severity != annotate.Warning || notes[0].Message != "shadow" {
		t.Fatalf("unexpected diagnostic note: %+v", notes[0])
	}
	if notes[0].StartLine != 1 || notes[0].StartColumn != 1 || notes[1].StartLine != 2 || notes[1].StartColumn != 1 {
		t.Fatalf("unexpected note coordinates: %+v", notes)
	}
	if notes[1].Kind != annotate.Prose || notes[1].Text != "debug call" {
		t.Fatalf("unexpected prose note: %+v", notes[1])
	}
	if stripANSI(doc.RenderANSI(theme.Default)) != src {
		t.Fatalf("Document.RenderANSI corrupted source")
	}
	if !strings.Contains(doc.RenderHTML(theme.Default), `title="shadow"`) {
		t.Fatalf("Document.RenderHTML missing diagnostic title")
	}
	r := annotate.New(annotate.Options{Theme: theme.Dracula})
	if got := r.Annotations(src, overlays); len(got) != 2 {
		t.Fatalf("Renderer.Annotations = %+v", got)
	}
	if got := annotate.Annotations(src, overlays); len(got) != 2 {
		t.Fatalf("annotate.Annotations = %+v", got)
	}
}

// stripANSI removes SGR and OSC sequences from s for text-preservation checks.
func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != 0x1b {
			b.WriteByte(s[i])
			i++
			continue
		}
		if i+1 >= len(s) {
			i++
			continue
		}
		switch s[i+1] {
		case '[':
			j := i + 2
			for j < len(s) && (s[j] < '@' || s[j] > '~') {
				j++
			}
			if j < len(s) {
				j++
			}
			i = j
		case ']':
			j := i + 2
			for j < len(s) {
				if s[j] == 0x07 {
					j++
					break
				}
				if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
					j += 2
					break
				}
				j++
			}
			i = j
		default:
			i += 2
		}
	}
	return b.String()
}
