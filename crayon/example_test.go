package crayon_test

import (
	"fmt"
	"strings"

	"samouly.fun/twig/crayon"
)

func Example() {
	lang := crayon.Detect("main.go", "")
	src := "package main\nfunc main() { return }\n"

	lines := []string{"package main", "func main() { return }"}
	for i, spans := range crayon.Tokenize(lang, src) {
		for _, sp := range spans {
			if sp.Class == crayon.Keyword || sp.Class == crayon.Function {
				fmt.Printf("L%d %-8s %s\n", i+1, sp.Class, lines[i][sp.Start:sp.End])
			}
		}
	}
	// Output:
	// L1 Keyword  package
	// L2 Keyword  func
	// L2 Function main
	// L2 Keyword  return
}

func ExampleDetect() {
	fmt.Println(crayon.Detect("cmd/server/main.go", "").Name())
	fmt.Println(crayon.Detect("deploy/Dockerfile.prod", "").Name())
	fmt.Println(crayon.Detect("scripts/run", "#!/usr/bin/env python3").Name())
	// Output:
	// go
	// dockerfile
	// python
}

func ExampleDetectContent() {
	objc := crayon.DetectContent("Widget.h", "/* header */\n@interface Widget : NSObject\n@end\n")
	cpp := crayon.DetectContent("Widget.h", "#pragma once\n#include <vector>\nnamespace ui {}\n")
	vim := crayon.DetectContent("config", "# vim: set ft=toml:\n")

	fmt.Println(objc.Name(), cpp.Name(), vim.Name())
	// Output:
	// objc cpp toml
}

func ExampleLookup() {
	fmt.Println(crayon.Lookup("ts").Name())
	fmt.Println(crayon.Lookup("c++").Name())
	fmt.Println(crayon.Lookup(".rs").Name())
	fmt.Println(crayon.Lookup("Makefile").Name())
	// Output:
	// typescript
	// cpp
	// rust
	// makefile
}

func ExampleLanguages() {
	all := crayon.Languages()
	goLang := crayon.Lookup("go")
	makeLang := crayon.Lookup("makefile")
	fmt.Printf("count=%d first=%s\n", len(all), all[0].Name())
	fmt.Printf("go exts=%v\n", goLang.Extensions())
	fmt.Printf("make files=%v\n", makeLang.Filenames()[:2])
	// Output:
	// count=100 first=asciidoc
	// go exts=[.go]
	// make files=[Makefile GNUmakefile]
}

func ExampleTokenize() {
	lang := crayon.Detect("main.go", "")
	src := "package main\nfunc main() {}\n"

	lines := []string{"package main", "func main() {}"}
	for i, spans := range crayon.Tokenize(lang, src) {
		for _, s := range spans {
			if s.Class == crayon.Keyword || s.Class == crayon.Function {
				fmt.Printf("L%d %s: %s\n", i+1, s.Class, lines[i][s.Start:s.End])
			}
		}
	}
	// Output:
	// L1 Keyword: package
	// L2 Keyword: func
	// L2 Function: main
}

func ExampleIndexDocument() {
	lang := crayon.Lookup("go")
	idx := crayon.IndexDocument(lang, "package main\nconst answer = 42\n")
	const line2 = "const answer = 42"

	for i, tok := range idx.Line(2) {
		if i > 0 {
			fmt.Print(" ")
		}
		start, end, class := tok.Unpack()
		fmt.Printf("%s:%q", class, line2[start:end])
	}
	fmt.Printf("\nlang=%s indexed=%v\n", idx.Language(), idx.Bytes() > 0)
	// Output:
	// Keyword:"const" Operator:"=" Number:"42"
	// lang=go indexed=true
}

func ExampleSpan_Pack() {
	sp := crayon.Span{Start: 5, End: 11, Class: crayon.String}
	tok, ok := sp.Pack()
	fmt.Printf("ok=%v start=%d end=%d class=%s match=%v\n", ok, tok.Start(), tok.End(), tok.Class(), tok.Span() == sp)
	// Output:
	// ok=true start=5 end=11 class=String match=true
}

func ExampleScanner() {
	lang := crayon.Lookup("go")
	s := crayon.NewScanner(lang)
	lines := []string{"/* block", "comment */ var x = 1"}

	var buf []crayon.Span
	for _, line := range lines {
		buf = s.ScanLine(buf[:0], line)
		for _, sp := range buf {
			if sp.Class == crayon.Comment || sp.Class == crayon.Keyword {
				fmt.Printf("%s: %s\n", sp.Class, line[sp.Start:sp.End])
			}
		}
	}
	// Output:
	// Comment: /* block
	// Comment: comment */
	// Keyword: var
}

func ExampleScanner_embeddedLanguages() {
	htmlScan := crayon.NewScanner(crayon.Lookup("html"))
	htmlLines := []string{"<script>", "const n = 7;", "</script>"}
	for _, line := range htmlLines {
		for _, sp := range htmlScan.ScanLine(nil, line) {
			if sp.Class == crayon.Keyword || sp.Class == crayon.Number {
				fmt.Printf("html->js %s:%s\n", sp.Class, line[sp.Start:sp.End])
			}
		}
	}

	mdScan := crayon.NewScanner(crayon.Lookup("markdown"))
	mdLines := []string{"```go", "return true", "```"}
	for _, line := range mdLines {
		for _, sp := range mdScan.ScanLine(nil, line) {
			if sp.Class == crayon.Keyword || sp.Class == crayon.Boolean {
				fmt.Printf("md->go %s:%s\n", sp.Class, line[sp.Start:sp.End])
			}
		}
	}
	// Output:
	// html->js Keyword:const
	// html->js Number:7
	// md->go Keyword:return
	// md->go Boolean:true
}

func ExampleScanner_heredocs() {
	s := crayon.NewScanner(crayon.Lookup("shell"))
	lines := []string{
		"cat <<'EOF'",
		"if true then",
		"EOF",
		"if [ -n \"$HOME\" ]; then exit 0; fi",
	}
	for i, line := range lines {
		spans := s.ScanLine(nil, line)
		if i == 1 || i == 3 {
			sp := spans[0]
			fmt.Printf("L%d first=%s (%s)\n", i+1, sp.Class, line[sp.Start:sp.End])
		}
	}
	// Output:
	// L2 first=String (if true then)
	// L4 first=Keyword (if)
}

func ExampleScanner_jsx() {
	s := crayon.NewScanner(crayon.Lookup("tsx"))
	const line = `const el = <Button label="Save">{count}</Button>;`
	for _, sp := range s.ScanLine(nil, line) {
		if sp.Class != crayon.Punct && sp.Class != crayon.Operator {
			fmt.Printf("%s:%s ", sp.Class, line[sp.Start:sp.End])
		}
	}
	fmt.Println()
	// Output:
	// Keyword:const Tag:Button Key:label String:"Save" Tag:Button
}

func ExampleScanner_SetMaxLineBytes() {
	s := crayon.NewScanner(crayon.Lookup("go"))
	s.SetMaxLineBytes(16)

	// Opening line exceeds 16 bytes: spans are suppressed, yet comment state persists.
	longOpen := "x := 1 /* " + strings.Repeat("a", 32)
	fmt.Println("oversized spans:", len(s.ScanLine(nil, longOpen)))

	for _, sp := range s.ScanLine(nil, "*/ return") {
		fmt.Printf("%s:%s ", sp.Class, "*/ return"[sp.Start:sp.End])
	}
	fmt.Println()
	// Output:
	// oversized spans: 0
	// Comment:*/ Keyword:return
}

func ExampleScanner_SeedMidFile() {
	php := crayon.NewScanner(crayon.Detect("index.php", ""))
	php.SeedMidFile("<?php", 40)
	const line = "echo $name;"
	for _, sp := range php.ScanLine(nil, line) {
		fmt.Printf("%s:%s ", sp.Class, line[sp.Start:sp.End])
	}
	fmt.Println()
	// Output:
	// Keyword:echo Constant:$name Punct:;
}

func ExampleScanner_SkipLine() {
	s := crayon.NewScanner(crayon.Lookup("go"))
	s.SkipLine("/* skipped header comment")
	const body = "inside comment */ return 1"
	for _, sp := range s.ScanLine(nil, body) {
		fmt.Printf("%s:%s ", sp.Class, body[sp.Start:sp.End])
	}
	fmt.Println()
	// Output:
	// Comment:inside comment */ Keyword:return Number:1
}

func ExampleCursor() {
	lang := crayon.Lookup("go")
	s1 := crayon.NewScanner(lang)
	s1.SkipLine("/* unclosed")

	cp := s1.Cursor()
	fmt.Printf("lang=%s degraded=%v zeroEqual=%v\n", cp.Language(), cp.Degraded(), cp.Equal(crayon.Cursor{}))

	s2 := crayon.NewScanner(cp.Language())
	s2.SetCursor(cp)
	const next = "still comment */"
	spans := s2.ScanLine(nil, next)
	fmt.Printf("%s:%s\n", spans[0].Class, next[spans[0].Start:spans[0].End])
	// Output:
	// lang=go degraded=false zeroEqual=false
	// Comment:still comment */
}

func ExampleIndexBuilder() {
	lang := crayon.Lookup("go")
	b := crayon.NewIndexBuilder(lang)
	b.Skip("package demo")
	b.Add("func add(a int) int { return a + 1 }", 2)

	idx := b.Build()
	fmt.Println("skipped line:", len(idx.Line(1)))
	for _, tok := range idx.Line(2) {
		if tok.Class() == crayon.Keyword || tok.Class() == crayon.Function {
			fmt.Println(tok.Class())
		}
	}
	// Output:
	// skipped line: 0
	// Keyword
	// Function
	// Keyword
}
