package ansi_test

import (
	"bytes"
	"strings"
	"sync"
	"testing"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/format/ansi"
	"samouly.fun/twig/crayon/theme"
)

func TestFormatProfilesAndNoColor(t *testing.T) {
	lang := crayon.Lookup("go")
	src := "package main\nvar ok = true\n"

	plain := ansi.New(ansi.Options{Profile: ansi.NoColor}).FormatString(lang, src)
	if plain != src {
		t.Fatalf("NoColor output = %q, want exact source %q", plain, src)
	}

	for _, prof := range []ansi.Profile{ansi.TrueColor, ansi.ANSI256, ansi.ANSI16} {
		out := ansi.New(ansi.Options{Theme: theme.Dracula, Profile: prof}).FormatString(lang, src)
		if !strings.Contains(out, "\x1b[") || !strings.Contains(out, "\x1b[0m") {
			t.Fatalf("profile %d missing ANSI escapes: %q", prof, out)
		}
		if !strings.Contains(out, "package") || !strings.Contains(out, "true") {
			t.Fatalf("profile %d dropped text: %q", prof, out)
		}
	}

	tc := ansi.FormatString(lang, "func f() {}", theme.GitHubDark)
	if !strings.Contains(tc, "\x1b[38;2;255;123;114mfunc\x1b[0m") {
		t.Fatalf("unexpected TrueColor keyword sequence: %q", tc)
	}
}

func TestLineNumbersBackgroundAndMultiline(t *testing.T) {
	lang := crayon.Lookup("go")
	src := "/* open\nclose */\nvar x = 1"

	f := ansi.New(ansi.Options{
		Theme:       theme.Nord,
		LineNumbers: true,
		StartLine:   9,
		Background:  true,
	})
	out := f.FormatString(lang, src)
	if !strings.Contains(out, " 9 ") || !strings.Contains(out, "10 ") || !strings.Contains(out, "11 ") {
		t.Fatalf("missing aligned line numbers starting at 9: %q", out)
	}
	if !strings.Contains(out, "\x1b[48;2;46;52;64m") {
		t.Fatalf("missing background SGR: %q", out)
	}
	if strings.HasSuffix(out, "\n") {
		t.Fatalf("unexpected trailing newline appended: %q", out)
	}
}

func TestFormatLineTokensAndNilSafety(t *testing.T) {
	var nilFmt *ansi.Formatter
	out := nilFmt.FormatString(crayon.Lookup("go"), "const x = 1\n")
	if !strings.Contains(out, "const") || !strings.Contains(out, "\x1b[") {
		t.Fatalf("nil Formatter fallback failed: %q", out)
	}
	if nilOut := nilFmt.FormatString(nil, "a < b\n"); nilOut != "a < b\n" {
		t.Fatalf("nil language output = %q", nilOut)
	}

	idx := crayon.IndexDocument(crayon.Lookup("go"), "return 42\n")
	var b1, b2 bytes.Buffer
	if err := ansi.New(ansi.Options{}).FormatTokens(&b1, "return 42", idx.Line(1)); err != nil {
		t.Fatalf("FormatTokens error: %v", err)
	}
	spans := crayon.Tokenize(crayon.Lookup("go"), "return 42\n")[0]
	if err := ansi.New(ansi.Options{}).FormatLine(&b2, "return 42", spans); err != nil {
		t.Fatalf("FormatLine error: %v", err)
	}
	if b1.String() != b2.String() {
		t.Fatalf("FormatTokens = %q != FormatLine = %q", b1.String(), b2.String())
	}

	// Out-of-bounds and overlapping spans must clamp without panicking.
	var clamped bytes.Buffer
	err := ansi.New(ansi.Options{}).FormatLine(&clamped, "abc", []crayon.Span{
		{Start: -5, End: 2, Class: crayon.Keyword},
		{Start: 1, End: 100, Class: crayon.Number},
	})
	if err != nil {
		t.Fatalf("clamped FormatLine error: %v", err)
	}
	if !strings.Contains(clamped.String(), "ab") || !strings.Contains(clamped.String(), "c") {
		t.Fatalf("clamped output = %q", clamped.String())
	}
}

func TestConcurrentFormatting(t *testing.T) {
	f := ansi.New(ansi.Options{Theme: theme.TokyoNight, LineNumbers: true})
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
