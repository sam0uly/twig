package crayon

import (
	"reflect"
	"testing"
)

func TestStateInfoBlockCommentAndDoc(t *testing.T) {
	s := NewScanner(Detect("a.java", ""))
	if s == nil {
		t.Fatal("nil scanner")
	}
	s.SkipLine("/** doc")
	st := s.StateInfo()
	if !st.Block || !st.BlockDoc || st.BlockDepth != 1 {
		t.Fatalf("open doc block: %+v", st)
	}
	if st.OpenDelimiters != 1 {
		t.Fatalf("OpenDelimiters = %d, want 1", st.OpenDelimiters)
	}
	s.SkipLine(" * body")
	st = s.StateInfo()
	if !st.Block || !st.BlockDoc || st.BlockDepth != 1 {
		t.Fatalf("continued block: %+v", st)
	}
	s.SkipLine(" */")
	st = s.StateInfo()
	if st.Block || st.BlockDoc || st.BlockDepth != 0 || st.OpenDelimiters != 0 {
		t.Fatalf("closed block: %+v", st)
	}
	var nilScanner *Scanner
	if got := nilScanner.StateInfo(); !reflect.DeepEqual(got, StateInfo{}) {
		t.Fatalf("nil scanner state = %+v", got)
	}
}

func TestStateInfoStringsInterpAndRaw(t *testing.T) {
	py := NewScanner(Detect("a.py", ""))
	py.SkipLine(`x = f"""hello {`)
	st := py.StateInfo()
	if !st.String || !st.Triple || !st.Interp {
		t.Fatalf("python f-string state: %+v", st)
	}
	if st.InterpKind != "brace" || st.QuoteRule != 1 || st.Quote != '"' {
		t.Fatalf("python f-string interp/quote: %+v", st)
	}
	if st.OpenDelimiters != 1 {
		t.Fatalf("OpenDelimiters = %d, want 1", st.OpenDelimiters)
	}
	py.SkipLine("name")
	st = py.StateInfo()
	if !st.String || !st.Triple || !st.Interp {
		t.Fatalf("continued python f-string: %+v", st)
	}
	py.SkipLine(`}"""`)
	st = py.StateInfo()
	if st.String || st.Raw || st.Triple || st.Interp || st.OpenDelimiters != 0 {
		t.Fatalf("closed python f-string: %+v", st)
	}

	rs := NewScanner(Detect("a.rs", ""))
	rs.SkipLine(`let s = r#"abc`)
	st = rs.StateInfo()
	if !st.String || !st.Raw || st.RawKind != "rust" || st.OpenDelimiters != 1 {
		t.Fatalf("rust raw string: %+v", st)
	}
	rs.SkipLine(`still"#;`)
	st = rs.StateInfo()
	if st.String || st.Raw || st.RawKind != "" {
		t.Fatalf("closed rust raw string: %+v", st)
	}
}

func TestStateInfoHeredocPreprocJSXAndEmbeds(t *testing.T) {
	sh := NewScanner(Detect("a.sh", ""))
	sh.SkipLine("cat <<EOF")
	st := sh.StateInfo()
	if !st.Heredoc || st.HeredocCount != 1 || st.OpenDelimiters != 1 {
		t.Fatalf("shell heredoc: %+v", st)
	}
	sh.SkipLine("hello")
	if st = sh.StateInfo(); !st.Heredoc || st.HeredocCount != 1 {
		t.Fatalf("continued heredoc: %+v", st)
	}
	sh.SkipLine("EOF")
	if st = sh.StateInfo(); st.Heredoc || st.HeredocCount != 0 || st.OpenDelimiters != 0 {
		t.Fatalf("closed heredoc: %+v", st)
	}

	c := NewScanner(Detect("a.c", ""))
	c.SkipLine(`#define X \`)
	if st = c.StateInfo(); !st.Preproc {
		t.Fatalf("preprocessor continuation: %+v", st)
	}
	c.SkipLine("  1")
	if st = c.StateInfo(); st.Preproc {
		t.Fatalf("preprocessor ended: %+v", st)
	}

	tsx := NewScanner(Detect("a.tsx", ""))
	tsx.SkipLine("const x = <div>")
	st = tsx.StateInfo()
	if st.JSXModeName != "children" || st.JSXDepth != 1 {
		t.Fatalf("jsx state: %+v", st)
	}
	tsx.SkipLine("</div>")
	if st = tsx.StateInfo(); st.JSXModeName != "js" || st.JSXDepth != 0 {
		t.Fatalf("closed jsx state: %+v", st)
	}

	md := NewScanner(Detect("a.md", ""))
	md.SkipLine("```go")
	st = md.StateInfo()
	if st.EmbedDepth != 1 || !reflect.DeepEqual(st.EmbedLanguages, []string{"go"}) {
		t.Fatalf("fence embed state: %+v", st)
	}
	md.SkipLine("func f() {")
	st = md.StateInfo()
	if st.EmbedDepth != 1 || len(st.EmbedLanguages) != 1 || st.EmbedLanguages[0] != "go" {
		t.Fatalf("inside fence embed: %+v", st)
	}
	md.SkipLine("```")
	st = md.StateInfo()
	if st.EmbedDepth != 0 || len(st.EmbedLanguages) != 0 {
		t.Fatalf("closed fence embed: %+v", st)
	}
}

func TestCursorStateInfoMatchesScanner(t *testing.T) {
	for _, tc := range []struct {
		path  string
		lines []string
	}{
		{"a.go", []string{"package p", "/* start", " body", "*/", "var x = 1"}},
		{"a.md", []string{"# t", "```go", "var x = 1", "```"}},
	} {
		s := NewScanner(Detect(tc.path, ""))
		for i, line := range tc.lines {
			s.SkipLine(line)
			c := s.Cursor()
			if got, want := c.StateInfo(), s.StateInfo(); !reflect.DeepEqual(got, want) {
				t.Fatalf("%s line %d cursor state = %+v, scanner state = %+v", tc.path, i, got, want)
			}
		}
	}
	if got := (Cursor{}).StateInfo(); !reflect.DeepEqual(got, StateInfo{}) {
		t.Fatalf("zero cursor state = %+v", got)
	}
}

func TestStateInfoDegraded(t *testing.T) {
	s := NewScanner(Detect("a.go", ""))
	other := NewScanner(Detect("a.py", "")).Cursor()
	s.SetCursor(other)
	if got := s.StateInfo(); !got.Degraded {
		t.Fatalf("cross-language cursor should mark degraded: %+v", got)
	}
}

func TestDetectCandidates(t *testing.T) {
	t.Run("extension", func(t *testing.T) {
		got := DetectCandidates("main.go", "")
		if len(got) == 0 {
			t.Fatal("no candidates")
		}
		if got[0].Language.Name() != "go" || got[0].Reason != "extension" || got[0].Score != 90 {
			t.Fatalf("first = %+v", got[0])
		}
	})

	t.Run("exact filename first", func(t *testing.T) {
		got := DetectCandidates("Makefile", "#!/bin/sh\n")
		if len(got) == 0 || got[0].Language.Name() != "makefile" ||
			got[0].Reason != "exact filename" || got[0].Score != 100 {
			t.Fatalf("Makefile candidates = %+v", got)
		}
		for _, c := range got[1:] {
			if c.Score >= got[0].Score {
				t.Fatalf("exact match not first: %+v", got)
			}
		}
	})

	t.Run("filename convention", func(t *testing.T) {
		got := DetectCandidates("Dockerfile.dev", "")
		if len(got) == 0 || got[0].Language.Name() != "dockerfile" || got[0].Reason != "filename convention" {
			t.Fatalf("Dockerfile.dev candidates = %+v", got)
		}
	})

	t.Run("shebang", func(t *testing.T) {
		got := DetectCandidates("script", "#!/usr/bin/env python3\nimport os\n")
		if len(got) == 0 || got[0].Language.Name() != "python" || got[0].Reason != "shebang" {
			t.Fatalf("shebang candidates = %+v", got)
		}
	})

	t.Run("fence tag", func(t *testing.T) {
		got := DetectCandidates("", "```ts\nconst x = 1\n```\n")
		if len(got) == 0 || got[0].Language.Name() != "typescript" || got[0].Reason != "fence tag" {
			t.Fatalf("fence candidates = %+v", got)
		}
	})

	t.Run("header content disambiguation", func(t *testing.T) {
		head := "#include <vector>\nclass Foo {};\n"
		got := DetectCandidates("lib.h", head)
		if len(got) == 0 || got[0].Language.Name() != "cpp" {
			t.Fatalf("lib.h candidates = %+v", got)
		}
		hasC := false
		for _, cand := range got {
			if cand.Language.Name() == "c" {
				hasC = true
			}
		}
		if !hasC {
			t.Fatalf("expected C extension fallback candidate, got %+v", got)
		}
	})

	t.Run("alias and deterministic", func(t *testing.T) {
		a := DetectCandidates("golang", "")
		b := DetectCandidates("golang", "")
		if len(a) == 0 || a[0].Language.Name() != "go" || a[0].Reason != "alias" {
			t.Fatalf("alias candidates = %+v", a)
		}
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("non-deterministic candidates: %+v vs %+v", a, b)
		}
	})

	t.Run("unique languages sorted", func(t *testing.T) {
		got := DetectCandidates("lib.h", "#include <vector>\nclass Foo {};\n")
		seen := map[*Language]bool{}
		for i, c := range got {
			if c.Language == nil {
				t.Fatalf("nil language candidate: %+v", got)
			}
			if seen[c.Language] {
				t.Fatalf("duplicate language in %+v", got)
			}
			seen[c.Language] = true
			if i > 0 && got[i-1].Score < c.Score {
				t.Fatalf("candidates not sorted by score: %+v", got)
			}
		}
	})

	t.Run("no match", func(t *testing.T) {
		if got := DetectCandidates("", "just some prose"); len(got) != 0 {
			t.Fatalf("unexpected candidates: %+v", got)
		}
	})
}
