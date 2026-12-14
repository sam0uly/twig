package ansi_test

import (
	"bytes"
	"fmt"
	"strings"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/format/ansi"
	"samouly.fun/twig/crayon/theme"
)

func Example() {
	lang := crayon.Detect("main.go", "")
	out := ansi.FormatString(lang, "return 42", theme.GitHubDark)
	fmt.Printf("%q\n", out)
	// Output:
	// "\x1b[38;2;255;123;114mreturn\x1b[0m \x1b[38;2;121;192;255m42\x1b[0m"
}

func ExampleFormat() {
	var buf bytes.Buffer
	_ = ansi.Format(&buf, crayon.Lookup("go"), "var ok = true", theme.GitHubDark)
	fmt.Printf("bytes=%d has_sgr=%v\n", buf.Len(), strings.Contains(buf.String(), "\x1b["))
	// Output:
	// bytes=82 has_sgr=true
}

func ExampleFormatString() {
	out := ansi.FormatString(crayon.Lookup("go"), "const x = 1", theme.Nord)
	fmt.Printf("has_keyword=%v\n", strings.Contains(out, "\x1b[38;2;129;161;193mconst\x1b[0m"))
	// Output:
	// has_keyword=true
}

func ExampleFormatter() {
	lang := crayon.Lookup("go")
	f := ansi.New(ansi.Options{
		Theme:       theme.GitHubDark,
		Profile:     ansi.NoColor,
		LineNumbers: true,
		StartLine:   10,
	})
	fmt.Println(strings.TrimSuffix(f.FormatString(lang, "a := 1\nb := 2\n"), "\n"))
	// Output:
	// 10 a := 1
	// 11 b := 2
}

func ExampleFormatter_profiles() {
	lang := crayon.Lookup("go")
	for _, tc := range []struct {
		name string
		prof ansi.Profile
	}{
		{"truecolor", ansi.TrueColor},
		{"ansi256", ansi.ANSI256},
		{"ansi16", ansi.ANSI16},
		{"nocolor", ansi.NoColor},
	} {
		f := ansi.New(ansi.Options{Theme: theme.GitHubDark, Profile: tc.prof})
		fmt.Printf("%s: %q\n", tc.name, f.FormatString(lang, "return"))
	}
	// Output:
	// truecolor: "\x1b[38;2;255;123;114mreturn\x1b[0m"
	// ansi256: "\x1b[38;5;209mreturn\x1b[0m"
	// ansi16: "\x1b[90mreturn\x1b[0m"
	// nocolor: "return"
}

func ExampleFormatter_background() {
	f := ansi.New(ansi.Options{
		Theme:      theme.Dracula,
		Background: true,
	})
	fmt.Printf("%q\n", f.FormatString(crayon.Lookup("go"), "return"))
	// Output:
	// "\x1b[48;2;40;42;54m\x1b[38;2;255;121;198mreturn\x1b[0m\x1b[48;2;40;42;54m\x1b[0m"
}

func ExampleFormatter_FormatLine() {
	line := "return 42"
	spans := crayon.NewScanner(crayon.Lookup("go")).ScanLine(nil, line)

	var buf bytes.Buffer
	_ = ansi.New(ansi.Options{Theme: theme.GitHubDark}).FormatLine(&buf, line, spans)
	fmt.Printf("%q\n", buf.String())
	// Output:
	// "\x1b[38;2;255;123;114mreturn\x1b[0m \x1b[38;2;121;192;255m42\x1b[0m"
}

func ExampleFormatter_FormatTokens() {
	line := "return 42"
	idx := crayon.IndexDocument(crayon.Lookup("go"), line)

	var buf bytes.Buffer
	_ = ansi.New(ansi.Options{Theme: theme.GitHubDark}).FormatTokens(&buf, line, idx.Line(1))
	fmt.Printf("%q\n", buf.String())
	// Output:
	// "\x1b[38;2;255;123;114mreturn\x1b[0m \x1b[38;2;121;192;255m42\x1b[0m"
}
