package html_test

import (
	"bytes"
	"fmt"
	"strings"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/format/html"
	"samouly.fun/twig/crayon/theme"
)

func Example() {
	lang := crayon.Detect("main.go", "")
	fmt.Println(html.FormatString(lang, "return 42", theme.GitHubDark))
	// Output:
	// <span style="color:#ff7b72;">return</span> <span style="color:#79c0ff;">42</span>
}

func ExampleFormat() {
	var buf bytes.Buffer
	_ = html.Format(&buf, crayon.Lookup("go"), "const ok = true", theme.GitHubDark)
	fmt.Println(buf.String())
	// Output:
	// <span style="color:#ff7b72;">const</span> ok <span style="color:#ff7b72;">=</span> <span style="color:#79c0ff;">true</span>
}

func ExampleFormatString() {
	lang := crayon.Lookup("go")
	fmt.Println(html.FormatString(lang, `msg := "<script>&"`, theme.GitHubDark))
	// Output:
	// msg <span style="color:#ff7b72;">:=</span> <span style="color:#a5d6ff;">&quot;&lt;script&gt;&amp;&quot;</span>
}

func ExampleFormatter() {
	lang := crayon.Lookup("go")
	f := html.New(html.Options{
		Theme:       theme.GitHubDark,
		WithClasses: true,
	})
	fmt.Println(strings.TrimSuffix(f.FormatString(lang, "return 42\n"), "\n"))
	// Output:
	// <span class="crayon-kw">return</span> <span class="crayon-num">42</span>
}

func ExampleFormatter_standalone() {
	f := html.New(html.Options{
		Theme:       theme.GitHubDark,
		WithClasses: true,
		ClassPrefix: "code-",
		Standalone:  true,
		LineNumbers: true,
		StartLine:   5,
	})
	fmt.Println(f.FormatString(crayon.Lookup("go"), "return 1\n"))
	// Output:
	// <pre class="code-pre"><code><span class="code-ln">5 </span><span class="code-kw">return</span> <span class="code-num">1</span>
	// </code></pre>
}

func ExampleFormatter_CSS() {
	var buf bytes.Buffer
	f := html.New(html.Options{Theme: theme.GitHubDark, WithClasses: true, ClassPrefix: "hl-"})
	_ = f.CSS(&buf)
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	fmt.Println(lines[0])
	fmt.Println(lines[2])
	// Output:
	// .hl-pre { background-color:#0d1117;color:#e6edf3; }
	// .hl-kw { color:#ff7b72; }
}

func ExampleFormatter_FormatLine() {
	line := "return 42"
	spans := crayon.NewScanner(crayon.Lookup("go")).ScanLine(nil, line)

	var buf bytes.Buffer
	_ = html.New(html.Options{WithClasses: true}).FormatLine(&buf, line, spans)
	fmt.Println(buf.String())
	// Output:
	// <span class="crayon-kw">return</span> <span class="crayon-num">42</span>
}

func ExampleFormatter_FormatTokens() {
	line := "return 42"
	idx := crayon.IndexDocument(crayon.Lookup("go"), line)

	var buf bytes.Buffer
	_ = html.New(html.Options{WithClasses: true}).FormatTokens(&buf, line, idx.Line(1))
	fmt.Println(buf.String())
	// Output:
	// <span class="crayon-kw">return</span> <span class="crayon-num">42</span>
}
