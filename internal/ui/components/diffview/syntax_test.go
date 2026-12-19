package diffview

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"samouly.fun/twig/crayon"
	crayondiff "samouly.fun/twig/crayon/diff"
	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/ui/styles"
)

func hasSyntaxToken(toks []crayon.Token, src string, cls crayon.Class, text string) bool {
	for _, w := range toks {
		s, e, got := w.Unpack()
		if got == cls && s >= 0 && int(e) <= len(src) && src[s:e] == text {
			return true
		}
	}
	return false
}

func TestBlockDocEvictDropsFileFromSyntaxCacheAndMeta(t *testing.T) {
	n := docWindow + 1
	files := make([]*diff.File, n)
	for i := range n {
		files[i] = diff.Generate(
			fmt.Sprintf("mod%d.go", i),
			diff.Modified,
			fmt.Sprintf("package p\nfunc old%d() int { return 1 }\n", i),
			fmt.Sprintf("package p\nfunc new%d() int { return 2 }\n", i),
			diff.GenerateOptions{Context: 3},
		)
	}

	m := New(false, styles.New())
	m.SetSize(80, 12)
	m.SetDocument(func(i int) *diff.File { return files[i] })
	m.AppendBlocks(files[:docWindow])

	src0, src1 := singleSource(files[0]), singleSource(files[1])
	if m.indexFor(src0) == nil || m.indexFor(src1) == nil {
		t.Fatal("expected syntax indexes for initial blocks")
	}
	m.synMeta.mu.Lock()
	m.synMeta.checkpoints[files[0]] = &synCheckpoints{step: syntaxWindowLines}
	m.synMeta.mu.Unlock()

	m.AppendBlocks(files[docWindow:])
	if m.doc.fileAt(0) != nil {
		t.Fatal("expected block 0 to be evicted")
	}

	m.synMeta.mu.Lock()
	defer m.synMeta.mu.Unlock()
	_, hasSyn0 := m.syn[src0]
	_, hasUsed0 := m.synMeta.used[src0]
	_, hasCP0 := m.synMeta.checkpoints[files[0]]
	_, hasSyn1 := m.syn[src1]
	_, hasUsed1 := m.synMeta.used[src1]
	if hasSyn0 || hasUsed0 || hasCP0 {
		t.Fatalf("evicted files[0] leaked in syntax cache (syn=%v used=%v cp=%v)", hasSyn0, hasUsed0, hasCP0)
	}
	if !hasSyn1 || !hasUsed1 {
		t.Fatalf("resident files[1] was dropped (syn=%v used=%v)", hasSyn1, hasUsed1)
	}
}

func TestSyntaxCacheTrueLRUEviction(t *testing.T) {
	m := New(false, styles.New())
	total := maxSyntaxFiles + 1
	keys := make([]rowSource, total)
	idxs := make([]*crayondiff.Index, total)
	for i := range total {
		f := diff.Generate(
			fmt.Sprintf("lru%d.go", i),
			diff.Modified,
			fmt.Sprintf("package p\nfunc old%d() int { return %d }\n", i, i),
			fmt.Sprintf("package p\nfunc new%d() int { return %d }\n", i, i+1),
			diff.GenerateOptions{Context: 3},
		)
		keys[i] = singleSource(f)
		idxs[i] = buildIndex(keys[i])
		if idxs[i] == nil {
			t.Fatalf("buildIndex(%d) returned nil", i)
		}
	}

	for i := range maxSyntaxFiles {
		m.synPut(keys[i], idxs[i])
	}
	if got, ok := m.synGet(keys[0]); !ok || got != idxs[0] {
		t.Fatalf("synGet(keys[0]) = (%v, %v), want hit", got, ok)
	}
	m.synPut(keys[maxSyntaxFiles], idxs[maxSyntaxFiles])

	if got := m.synCount(); got != maxSyntaxFiles {
		t.Fatalf("synCount = %d, want %d", got, maxSyntaxFiles)
	}
	m.synMeta.mu.Lock()
	defer m.synMeta.mu.Unlock()
	if _, ok := m.syn[keys[1]]; ok {
		t.Fatal("true LRU entry keys[1] was not evicted from m.syn")
	}
	if _, ok := m.synMeta.used[keys[1]]; ok {
		t.Fatal("true LRU entry keys[1] was not evicted from m.synMeta.used")
	}
	if _, ok := m.syn[keys[0]]; !ok {
		t.Fatal("touched MRU entry keys[0] was evicted")
	}
	if _, ok := m.syn[keys[maxSyntaxFiles]]; !ok {
		t.Fatal("new entry missing from m.syn")
	}
}

func TestBuildIndexMaxLineBytesAdvancesMultilineState(t *testing.T) {
	line1 := "/* " + strings.Repeat("a", 5000)
	line2 := "func stillInComment() { return 1 } */"
	f := diff.Generate("minified.go", diff.Added, "", line1+"\n"+line2+"\n", diff.GenerateOptions{Context: 3})

	idx := buildIndex(singleSource(f))
	if idx == nil || idx.New(1) != nil {
		t.Fatalf("expected nil tokens on 5000-byte line 1")
	}
	toks := idx.New(2)
	if len(toks) != 1 {
		t.Fatalf("idx.New(2) = %d tokens, want 1 Comment token", len(toks))
	}
	if s, e, cls := toks[0].Unpack(); cls != crayon.Comment || int(s) != 0 || int(e) != len(line2) {
		t.Fatalf("line 2 token = (%d..%d, %v), want (0..%d, Comment)", s, e, cls, len(line2))
	}
}

func TestFirstSourceLineBeyondSixteenLeadingDeletions(t *testing.T) {
	for _, hdr := range []string{"@@ -1,20 +1,2 @@", "@@ -5,20 +1,2 @@"} {
		t.Run(hdr, func(t *testing.T) {
			var patch strings.Builder
			patch.WriteString("diff --git a/tool b/tool\n--- a/tool\n+++ b/tool\n" + hdr + "\n")
			for i := range 20 {
				fmt.Fprintf(&patch, "-# old header %d\n", i)
			}
			patch.WriteString("+#!/usr/bin/env python3\n+def run(): return 1\n")

			f := diff.Parse(patch.String()).Files[0]
			src := singleSource(f)
			if got := firstSourceLine(src); got != "#!/usr/bin/env python3" {
				t.Fatalf("firstSourceLine = %q", got)
			}
			if lang := detectSourceLang(src); lang == nil || lang.Name() != "python" {
				t.Fatalf("detectSourceLang = %v, want python", lang)
			}
			toks := buildIndex(src).New(2)
			if len(toks) == 0 {
				t.Fatal("expected tokens on python line 2")
			}
			if _, _, cls := toks[0].Unpack(); cls != crayon.Keyword {
				t.Fatalf("line 2 first token = %v, want Keyword", cls)
			}
		})
	}
}

func TestResidentMidFilePHPHighlightsViaSeedMidFile(t *testing.T) {
	var oldText, newText strings.Builder
	oldText.WriteString("<?php\n")
	newText.WriteString("<?php\n")
	for i := 2; i < 40; i++ {
		fmt.Fprintf(&oldText, "$item%d = %d;\n", i, i)
		fmt.Fprintf(&newText, "$item%d = %d;\n", i, i)
	}
	oldLine := `function oldWork() { return "old"; }`
	newLine := `function newWork() { return "hello"; }`
	oldText.WriteString(oldLine + "\n")
	newText.WriteString(newLine + "\n")
	for i := 41; i <= 45; i++ {
		fmt.Fprintf(&oldText, "$tail%d = %d;\n", i, i)
		fmt.Fprintf(&newText, "$tail%d = %d;\n", i, i)
	}

	f := diff.Generate("handler.php", diff.Modified, oldText.String(), newText.String(), diff.GenerateOptions{Context: 3})
	idx := buildIndex(singleSource(f))
	if !hasSyntaxToken(idx.New(40), newLine, crayon.Keyword, "function") ||
		!hasSyntaxToken(idx.New(40), newLine, crayon.String, `"hello"`) ||
		!hasSyntaxToken(idx.Old(40), oldLine, crayon.String, `"old"`) {
		t.Fatalf("mid-file PHP tokens = old:%v new:%v", idx.Old(40), idx.New(40))
	}

	m := newSized(false, 90)
	m.SetFile(f)
	wantKW := m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("function")
	if !strings.Contains(m.View(), wantKW) {
		t.Fatalf("rendered mid-file PHP view missing Keyword %q", wantKW)
	}
}

func TestUnmergedCombinedDiffSignColsAlignment(t *testing.T) {
	for _, tc := range []struct {
		name     string
		raw      string
		cols     int
		needle   string
		sign     string
		shiftEnd int
	}{
		{
			name: "two-parent diff --cc",
			raw: "diff --cc merge.go\nindex 111,222..333\n--- a/merge.go\n+++ b/merge.go\n" +
				"@@@ -1,2 -1,2 +1,2 @@@\n  package main\n--func old() int { return 0 }\n" +
				"@@@ -10,2 -10,2 +10,3 @@@\n  var keep = 1\n++func merged() int { return 1 }\n",
			cols:     2,
			needle:   "func merged",
			sign:     "++",
			shiftEnd: 6,
		},
		{
			name: "three-parent octopus @@@@",
			raw: "diff --cc octopus.go\n--- a/octopus.go\n+++ b/octopus.go\n" +
				"@@@@ -1,1 -1,1 -1,1 +1,2 @@@@\n   package main\n+++func octopus() int { return 3 }\n",
			cols:     3,
			needle:   "func octopus",
			sign:     "+++",
			shiftEnd: 7,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := diff.Parse(tc.raw).Files[0]
			if f.Kind != diff.Unmerged || f.SignCols() != tc.cols {
				t.Fatalf("SignCols = %d, want %d", f.SignCols(), tc.cols)
			}
			m := newSized(false, 90)
			m.SetFile(f)
			var row, flat int
			var line diff.Line
			for i, r := range m.rows {
				if !r.pre && r.line.Kind == diff.Addition && strings.Contains(r.line.Text, tc.needle) {
					row, line, flat = i, r.line, r.flat
					break
				}
			}
			toks, signCols := m.tokensWithSign(row, line, -1)
			if signCols != tc.cols || len(toks) == 0 {
				t.Fatalf("tokensWithSign = (%d, %d)", len(toks), signCols)
			}
			bounds := tokenBounds([]int{0, len(line.Text)}, toks, len(line.Text), signCols)
			if !slices.Contains(bounds, tc.cols) || !slices.Contains(bounds, tc.shiftEnd) {
				t.Fatalf("tokenBounds = %v, want [%d, %d]", bounds, tc.cols, tc.shiftEnd)
			}
			_, styled := m.styledText(row, line, flat)
			wantPrefix := m.styles.DiffAddSign().Render(tc.sign) + m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("func")
			if !strings.HasPrefix(styled, wantPrefix) {
				t.Fatalf("styled = %q, want prefix %q", styled, wantPrefix)
			}
		})
	}
}

func TestAggregateCombinedDeletionTokenLines(t *testing.T) {
	const raw = "diff --cc merge.go\nindex 111,222..333\n--- a/merge.go\n+++ b/merge.go\n" +
		"@@@ -1,3 -1,3 +1,3 @@@\n--func first() int { return 1 }\n--var second = \"second\"\n--const third = \"third\"\n"
	before := diff.Generate("before.go", diff.Modified, "func before() {}\n", "func beforeNext() {}\n", diff.GenerateOptions{Context: 3})
	after := diff.Generate("after.go", diff.Modified, "func after() {}\n", "func afterNext() {}\n", diff.GenerateOptions{Context: 3})
	m := newSized(false, 120)
	m.SetFile(diff.Aggregate([]*diff.File{before, diff.Parse(raw).Files[0], after}))

	var delRows []contentRow
	for _, r := range m.rows {
		if !r.pre && r.line.Kind == diff.Deletion && r.line.Old == 0 {
			delRows = append(delRows, r)
		}
	}
	if len(delRows) != 3 {
		t.Fatalf("found %d combined deletions, want 3", len(delRows))
	}
	src := m.sourceAt(m.rowForLine(delRows[0].flat))
	if src.signColumns() != 2 {
		t.Fatalf("signColumns = %d, want 2", src.signColumns())
	}
	idx := buildIndex(src)
	keywords := []string{"func", "var", "const"}
	for i, r := range delRows {
		text := r.line.Text[2:]
		if !hasSyntaxToken(idx.Old(r.line.New), text, crayon.Keyword, keywords[i]) {
			t.Fatalf("index Old(%d) missing %q", r.line.New, keywords[i])
		}
		toks, signs := m.tokensWithSign(m.rowForLine(r.flat), r.line, -1)
		if signs != 2 || !hasSyntaxToken(toks, text, crayon.Keyword, keywords[i]) {
			t.Fatalf("render tokensWithSign line %d failed: %v", r.line.New, toks)
		}
		widx := m.windowIndexFor(src, r.line, -1)
		if widx == nil || !hasSyntaxToken(widx.Old(r.line.New), text, crayon.Keyword, keywords[i]) {
			t.Fatalf("windowIndexFor line %d failed", r.line.New)
		}
	}
}

func TestHugePagedCheckpointsHighlightScriptAndPHP(t *testing.T) {
	t.Run("huge paged HTML script", func(t *testing.T) {
		const targetLine = 52_000
		var oldText, newText strings.Builder
		head := "<!doctype html>\n<script>\nconst boot = 1;\n"
		oldText.WriteString(head)
		newText.WriteString(head)
		for ln := 4; ln < targetLine; ln++ {
			newText.WriteString("const step = 1;\n")
		}
		newText.WriteString("function editedAt52k() { return \"ok\"; }\n</script>\n</html>\n")

		f := diff.Generate("huge.html", diff.Modified, oldText.String(), newText.String(), diff.GenerateOptions{Context: 3})
		m := newSized(false, 100)
		m.SetFile(f)
		targetRow := m.PreRows() + f.RowOf(diff.Line{Kind: diff.Addition, New: targetLine})
		for _, off := range []int{0, 15_000, 30_000, 45_000, targetRow - 2} {
			m.JumpTo(off)
			_ = m.View()
		}

		view := m.View()
		for _, kw := range []string{
			m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("function"),
			m.styles.Syntax(styles.SyntaxAdd, crayon.String).Render(`"ok"`),
		} {
			if !strings.Contains(view, kw) {
				t.Fatalf("line 52000 missing %q", kw)
			}
		}
		m.JumpTo(20_000)
		if want := m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("const"); !strings.Contains(m.View(), want) {
			t.Fatalf("line 20000 checkpoint hit missing %q", want)
		}
	})

	t.Run("huge paged PHP and cold jump", func(t *testing.T) {
		const targetLine = 52_000
		var oldText, newText strings.Builder
		head := "<?php\n$init = 1;\n"
		oldText.WriteString(head)
		newText.WriteString(head)
		for ln := 3; ln < targetLine; ln++ {
			newText.WriteString("$v = 1;\n")
		}
		newText.WriteString("function editedPhp() { return \"php-ok\"; }\n")

		f := diff.Generate("huge.php", diff.Modified, oldText.String(), newText.String(), diff.GenerateOptions{Context: 3})
		targetDiffRow := f.RowOf(diff.Line{Kind: diff.Addition, New: targetLine})
		m := newSized(false, 100)
		m.SetFile(f)
		targetRow := m.PreRows() + targetDiffRow
		for _, off := range []int{0, 15_000, 30_000, 45_000, targetRow - 2} {
			m.JumpTo(off)
			_ = m.View()
		}

		wantKW := m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("function")
		wantStr := m.styles.Syntax(styles.SyntaxAdd, crayon.String).Render(`"php-ok"`)
		if view := m.View(); !strings.Contains(view, wantKW) || !strings.Contains(view, wantStr) {
			t.Fatalf("huge paged PHP view missing tokens at line 52000")
		}

		cold := newSized(false, 100)
		cold.SetFile(f)
		cold.JumpTo(cold.PreRows() + targetDiffRow - 2)
		if coldView := cold.View(); strings.Contains(coldView, wantKW) || strings.Contains(coldView, wantStr) {
			t.Fatalf("cold jump on huge paged PHP used unproven highlighting")
		}
	})
}

func TestBuildIndexHunkGapIsolation(t *testing.T) {
	var oldText, newText strings.Builder
	oldText.WriteString("package p\n\n/* start\n")
	newText.WriteString("package p\n\n/* changed start\n")
	for i := range 25 {
		fmt.Fprintf(&oldText, "comment line %d\n", i)
		fmt.Fprintf(&newText, "comment line %d\n", i)
	}
	oldText.WriteString("end */\n")
	newText.WriteString("end */\n")
	for i := range 25 {
		fmt.Fprintf(&oldText, "var x%d = %d\n", i, i)
		fmt.Fprintf(&newText, "var x%d = %d\n", i, i)
	}
	oldText.WriteString("func oldName() {}\n")
	newText.WriteString("func newName() {}\n")

	f := diff.Generate("main.go", diff.Modified, oldText.String(), newText.String(), diff.GenerateOptions{Context: 2})
	idx := buildIndex(singleSource(f))
	var target int
	for i := range f.NLines() {
		if l, _ := f.LineAt(i); l.Kind == diff.Addition && strings.Contains(l.Text, "func newName") {
			target = l.New
			break
		}
	}
	if _, _, cls := idx.New(target)[0].Unpack(); cls != crayon.Keyword {
		t.Fatalf("second hunk token = %v, want Keyword", cls)
	}
}

func TestBuildIndexDetectsShebang(t *testing.T) {
	f := diff.Generate("bin/deploy", diff.Modified,
		"#!/usr/bin/env python3\ndef old():\n    return 1\n",
		"#!/usr/bin/env python3\ndef next():\n    return 2\n",
		diff.GenerateOptions{Context: 3})
	m := newSized(false, 80)
	m.SetFile(f)
	kw := m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("def")
	if !strings.Contains(m.View(), kw) {
		t.Fatalf("shebang script was not highlighted")
	}
}

func TestSplitContextUsesPerSideTokens(t *testing.T) {
	f := diff.Generate("main.go", diff.Modified,
		"package p\nvar a = 1\nfunc shared() {}\n",
		"package p\n/* open\nfunc shared() {}\n",
		diff.GenerateOptions{Context: 3})
	m := newSized(true, 90)
	m.SetFile(f)
	view := m.View()
	kw := m.styles.Syntax(styles.SyntaxContext, crayon.Keyword).Render("func")
	cmt := m.styles.Syntax(styles.SyntaxContext, crayon.Comment).Render("func shared() {}")
	if !strings.Contains(view, kw) || !strings.Contains(view, cmt) {
		t.Fatalf("split context lost per-side tokens:\n%q", view)
	}
}
