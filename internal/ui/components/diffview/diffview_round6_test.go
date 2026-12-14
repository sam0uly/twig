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
	if got := m.synCount(); got != maxSyntaxFiles {
		t.Fatalf("synCount = %d, want %d", got, maxSyntaxFiles)
	}

	// Touch oldest entry (keys[0]) so it becomes MRU; keys[1] is now true LRU.
	if got, ok := m.synGet(keys[0]); !ok || got != idxs[0] {
		t.Fatalf("synGet(keys[0]) = (%v, %v), want hit", got, ok)
	}

	// Insert one more entry; only keys[1] should be evicted.
	m.synPut(keys[maxSyntaxFiles], idxs[maxSyntaxFiles])

	if got := m.synCount(); got != maxSyntaxFiles {
		t.Fatalf("synCount after LRU eviction = %d, want %d (must not wipe cache with clear)", got, maxSyntaxFiles)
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
		t.Fatal("touched MRU entry keys[0] was wrongly evicted")
	}
	if _, ok := m.syn[keys[maxSyntaxFiles]]; !ok {
		t.Fatal("newly inserted entry was missing from m.syn")
	}
	for i := 2; i < maxSyntaxFiles; i++ {
		if _, ok := m.syn[keys[i]]; !ok {
			t.Fatalf("entry keys[%d] was wrongly evicted", i)
		}
	}
}

func TestBuildIndexMaxLineBytesAdvancesMultilineState(t *testing.T) {
	line1 := "/* " + strings.Repeat("a", 5000)
	line2 := "func stillInComment() { return 1 } */"
	f := diff.Generate("minified.go", diff.Added, "", line1+"\n"+line2+"\n", diff.GenerateOptions{Context: 3})

	idx := buildIndex(singleSource(f))
	if idx == nil {
		t.Fatal("buildIndex returned nil")
	}
	if got := idx.New(1); got != nil {
		t.Fatalf("idx.New(1) on 5000-byte line = %v, want nil", got)
	}
	toks := idx.New(2)
	if len(toks) != 1 {
		t.Fatalf("idx.New(2) has %d tokens, want 1 Comment token", len(toks))
	}
	start, end, cls := toks[0].Unpack()
	if cls != crayon.Comment || int(start) != 0 || int(end) != len(line2) {
		t.Fatalf("line 2 token = (%d..%d, %v), want (0..%d, Comment)", start, end, cls, len(line2))
	}
}

func TestFirstSourceLineBeyondSixteenLeadingDeletions(t *testing.T) {
	for _, hdr := range []string{"@@ -1,20 +1,2 @@", "@@ -5,20 +1,2 @@"} {
		t.Run(hdr, func(t *testing.T) {
			var patch strings.Builder
			patch.WriteString("diff --git a/tool b/tool\n--- a/tool\n+++ b/tool\n")
			patch.WriteString(hdr + "\n")
			for i := range 20 {
				fmt.Fprintf(&patch, "-# old header %d\n", i)
			}
			patch.WriteString("+#!/usr/bin/env python3\n+def run(): return 1\n")

			parsed := diff.Parse(patch.String())
			if len(parsed.Files) != 1 {
				t.Fatalf("parsed %d files, want 1", len(parsed.Files))
			}
			src := singleSource(parsed.Files[0])
			if got := firstSourceLine(src); got != "#!/usr/bin/env python3" {
				t.Fatalf("firstSourceLine = %q, want %q", got, "#!/usr/bin/env python3")
			}
			lang := detectSourceLang(src)
			if lang == nil || lang.Name() != "python" {
				t.Fatalf("detectSourceLang = %v, want python", lang)
			}
			idx := buildIndex(src)
			if idx == nil {
				t.Fatal("buildIndex returned nil")
			}
			toks := idx.New(2)
			if len(toks) == 0 {
				t.Fatal("expected tokens on python line 2")
			}
			if _, _, cls := toks[0].Unpack(); cls != crayon.Keyword {
				t.Fatalf("first token on line 2 = %v, want Keyword", cls)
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
	oldText.WriteString("function oldWork() { return \"old\"; }\n")
	newText.WriteString("function newWork() { return \"hello\"; }\n")
	for i := 41; i <= 45; i++ {
		fmt.Fprintf(&oldText, "$tail%d = %d;\n", i, i)
		fmt.Fprintf(&newText, "$tail%d = %d;\n", i, i)
	}

	f := diff.Generate("handler.php", diff.Modified, oldText.String(), newText.String(), diff.GenerateOptions{Context: 3})
	if f.Paged() {
		t.Fatal("expected resident diff.File")
	}
	if f.OldFirstLine != "<?php" || f.NewFirstLine != "<?php" {
		t.Fatalf("first lines = (%q, %q), want (<?php, <?php)", f.OldFirstLine, f.NewFirstLine)
	}
	if len(f.Hunks) != 1 || strings.HasPrefix(f.Hunks[0].Header, "@@ -1,") {
		t.Fatalf("expected single mid-file hunk around line 40, got %+v", f.Hunks)
	}

	idx := buildIndex(singleSource(f))
	if idx == nil {
		t.Fatal("buildIndex returned nil")
	}
	hasClass := func(toks []crayon.Token, src string, wantClass crayon.Class, wantText string) bool {
		for _, w := range toks {
			s, e, cls := w.Unpack()
			if cls == wantClass && src[s:e] == wantText {
				return true
			}
		}
		return false
	}

	newLine := `function newWork() { return "hello"; }`
	oldLine := `function oldWork() { return "old"; }`
	if !hasClass(idx.New(40), newLine, crayon.Keyword, "function") ||
		!hasClass(idx.New(40), newLine, crayon.Keyword, "return") ||
		!hasClass(idx.New(40), newLine, crayon.String, `"hello"`) {
		t.Fatalf("new line 40 did not highlight as PHP: toks=%v", idx.New(40))
	}
	if !hasClass(idx.Old(40), oldLine, crayon.Keyword, "function") ||
		!hasClass(idx.Old(40), oldLine, crayon.String, `"old"`) {
		t.Fatalf("old line 40 did not highlight as PHP: toks=%v", idx.Old(40))
	}

	m := New(false, styles.New())
	m.SetSize(90, 14)
	m.SetFile(f)
	view := m.View()
	wantKW := m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("function")
	if !strings.Contains(view, wantKW) {
		t.Fatalf("rendered mid-file PHP view missing styled Keyword %q:\n%q", wantKW, view)
	}
}

func TestUnmergedCombinedDiffSignColsAlignment(t *testing.T) {
	t.Run("two-parent diff --cc aligns past 2 sign columns", func(t *testing.T) {
		const raw = "diff --cc merge.go\n" +
			"index 111,222..333\n" +
			"--- a/merge.go\n" +
			"+++ b/merge.go\n" +
			"@@@ -1,2 -1,2 +1,2 @@@\n" +
			"  package main\n" +
			"--func old() int { return 0 }\n" +
			"@@@ -10,2 -10,2 +10,3 @@@\n" +
			"  var keep = 1\n" +
			"++func merged() int { return 1 }\n"

		d := diff.Parse(raw)
		if len(d.Files) != 1 {
			t.Fatalf("parsed %d files, want 1", len(d.Files))
		}
		f := d.Files[0]
		if f.Kind != diff.Unmerged || f.SignCols() != 2 {
			t.Fatalf("file = (Kind=%v, SignCols=%d), want (Unmerged, 2)", f.Kind, f.SignCols())
		}

		m := New(false, styles.New())
		m.SetSize(90, 12)
		m.SetFile(f)

		var addRow, delRow int
		var addLine, delLine diff.Line
		var addFlat, delFlat int
		for i, r := range m.rows {
			if r.pre {
				continue
			}
			if r.line.Kind == diff.Addition && strings.Contains(r.line.Text, "func merged") {
				addRow, addLine, addFlat = i, r.line, r.flat
			}
			if r.line.Kind == diff.Deletion && strings.Contains(r.line.Text, "func old") {
				delRow, delLine, delFlat = i, r.line, r.flat
			}
		}
		if addLine.Text == "" || delLine.Text == "" {
			t.Fatalf("failed to locate combined addition/deletion rows in %+v", m.rows)
		}

		addToks, addCols := m.tokensWithSign(addRow, addLine, -1)
		if addCols != 2 || len(addToks) == 0 {
			t.Fatalf("addition tokensWithSign = (%d toks, signCols=%d), want (>0, 2)", len(addToks), addCols)
		}
		if s, e, cls := addToks[0].Unpack(); s != 0 || e != 4 || cls != crayon.Keyword {
			t.Fatalf("first addition token = (%d..%d, %v), want (0..4, Keyword)", s, e, cls)
		}
		bounds := tokenBounds([]int{0, len(addLine.Text)}, addToks, len(addLine.Text), addCols)
		if !slices.Contains(bounds, 2) || !slices.Contains(bounds, 6) {
			t.Fatalf("tokenBounds with signCols=2 did not shift [0,4) to [2,6): %v", bounds)
		}

		_, addStyled := m.styledText(addRow, addLine, addFlat)
		wantAddSign := m.styles.DiffAddSign().Render("++")
		wantAddKW := m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("func")
		badAddOp := m.styles.Syntax(styles.SyntaxAdd, crayon.Operator).Render("+")
		if !strings.HasPrefix(addStyled, wantAddSign+wantAddKW) {
			t.Fatalf("combined addition mis-styled prefix/keyword:\ngot:  %q\nwant prefix: %q", addStyled, wantAddSign+wantAddKW)
		}
		if strings.Contains(addStyled, badAddOp) {
			t.Fatalf("combined addition miscoloured sign column as Operator:\n%q", addStyled)
		}

		delToks, delCols := m.tokensWithSign(delRow, delLine, -1)
		if delCols != 2 || len(delToks) == 0 {
			t.Fatalf("deletion tokensWithSign = (%d toks, signCols=%d), want (>0, 2)", len(delToks), delCols)
		}
		_, delStyled := m.styledText(delRow, delLine, delFlat)
		wantDelSign := m.styles.DiffDelSign().Render("--")
		wantDelKW := m.styles.Syntax(styles.SyntaxDel, crayon.Keyword).Render("func")
		badDelOp := m.styles.Syntax(styles.SyntaxDel, crayon.Operator).Render("-")
		if !strings.HasPrefix(delStyled, wantDelSign+wantDelKW) {
			t.Fatalf("combined deletion mis-styled prefix/keyword:\ngot:  %q\nwant prefix: %q", delStyled, wantDelSign+wantDelKW)
		}
		if strings.Contains(delStyled, badDelOp) {
			t.Fatalf("combined deletion miscoloured sign column as Operator:\n%q", delStyled)
		}
	})

	t.Run("three-parent @@@@ aligns past 3 sign columns", func(t *testing.T) {
		const raw = "diff --cc octopus.go\n" +
			"--- a/octopus.go\n" +
			"+++ b/octopus.go\n" +
			"@@@@ -1,1 -1,1 -1,1 +1,2 @@@@\n" +
			"   package main\n" +
			"+++func octopus() int { return 3 }\n"

		d := diff.Parse(raw)
		if len(d.Files) != 1 {
			t.Fatalf("parsed %d files, want 1", len(d.Files))
		}
		f := d.Files[0]
		if f.Kind != diff.Unmerged || f.SignCols() != 3 {
			t.Fatalf("file = (Kind=%v, SignCols=%d), want (Unmerged, 3)", f.Kind, f.SignCols())
		}

		m := New(false, styles.New())
		m.SetSize(90, 12)
		m.SetFile(f)

		var row, flat int
		var line diff.Line
		for i, r := range m.rows {
			if !r.pre && r.line.Kind == diff.Addition && strings.Contains(r.line.Text, "func octopus") {
				row, line, flat = i, r.line, r.flat
				break
			}
		}
		if line.Text == "" {
			t.Fatal("failed to locate octopus addition row")
		}

		toks, signCols := m.tokensWithSign(row, line, -1)
		if signCols != 3 || len(toks) == 0 {
			t.Fatalf("tokensWithSign = (%d toks, signCols=%d), want (>0, 3)", len(toks), signCols)
		}
		bounds := tokenBounds([]int{0, len(line.Text)}, toks, len(line.Text), signCols)
		if !slices.Contains(bounds, 3) || !slices.Contains(bounds, 7) {
			t.Fatalf("tokenBounds with signCols=3 did not shift [0,4) to [3,7): %v", bounds)
		}

		_, styled := m.styledText(row, line, flat)
		wantSign := m.styles.DiffAddSign().Render("+++")
		wantKW := m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("func")
		badOp := m.styles.Syntax(styles.SyntaxAdd, crayon.Operator).Render("+")
		if !strings.HasPrefix(styled, wantSign+wantKW) {
			t.Fatalf("octopus addition mis-styled prefix/keyword:\ngot:  %q\nwant prefix: %q", styled, wantSign+wantKW)
		}
		if strings.Contains(styled, badOp) {
			t.Fatalf("octopus addition miscoloured sign column as Operator:\n%q", styled)
		}
	})
}

func TestAggregateCombinedDeletionTokenLines(t *testing.T) {
	const raw = "diff --cc merge.go\n" +
		"index 111,222..333\n" +
		"--- a/merge.go\n" +
		"+++ b/merge.go\n" +
		"@@@ -1,3 -1,3 +1,3 @@@\n" +
		"--func first() int { return 1 }\n" +
		"--var second = \"second\"\n" +
		"--const third = \"third\"\n"
	before := diff.Generate("before.go", diff.Modified, "func before() {}\n", "func beforeNext() {}\n", diff.GenerateOptions{Context: 3})
	after := diff.Generate("after.go", diff.Modified, "func after() {}\n", "func afterNext() {}\n", diff.GenerateOptions{Context: 3})
	combined := diff.Parse(raw).Files[0]
	m := New(false, styles.New())
	m.SetSize(120, 20)
	m.SetFile(diff.Aggregate([]*diff.File{before, combined, after}))

	type deletion struct {
		row     int
		line    diff.Line
		flat    int
		keyword string
		literal string
	}
	var deletions []deletion
	for row, r := range m.rows {
		if r.pre || r.line.Kind != diff.Deletion || r.line.Old != 0 {
			continue
		}
		d := deletion{row: row, line: r.line, flat: r.flat}
		switch {
		case strings.Contains(r.line.Text, "func first"):
			d.keyword, d.literal = "func", ""
		case strings.Contains(r.line.Text, "var second"):
			d.keyword, d.literal = "var", `"second"`
		case strings.Contains(r.line.Text, "const third"):
			d.keyword, d.literal = "const", `"third"`
		default:
			continue
		}
		deletions = append(deletions, d)
	}
	if len(deletions) != 3 {
		t.Fatalf("found %d combined deletions, want 3", len(deletions))
	}
	for i, d := range deletions {
		if d.line.New != i+1 || d.line.Old != 0 {
			t.Errorf("deletion %q has old/new = %d/%d, want 0/%d", d.line.Text, d.line.Old, d.line.New, i+1)
		}
	}
	src := m.sourceAt(deletions[0].row)
	if got := src.signColumns(); got != 2 {
		t.Fatalf("combined aggregate sign columns = %d, want 2", got)
	}

	hasToken := func(toks []crayon.Token, line diff.Line, signCols int, class crayon.Class, text string) bool {
		src := line.Text[signCols:]
		for _, tok := range toks {
			start, end, gotClass := tok.Unpack()
			if gotClass == class && start >= 0 && end <= int32(len(src)) && src[start:end] == text {
				return true
			}
		}
		return false
	}
	assertTokens := func(t *testing.T, toks []crayon.Token, d deletion) {
		t.Helper()
		if !hasToken(toks, d.line, 2, crayon.Keyword, d.keyword) {
			t.Errorf("result line %d (%q) lost %q Keyword tokens: %v", d.line.New, d.line.Text, d.keyword, toks)
		}
		if d.literal != "" && !hasToken(toks, d.line, 2, crayon.String, d.literal) {
			t.Errorf("result line %d (%q) lost %q String token: %v", d.line.New, d.line.Text, d.literal, toks)
		}
	}

	t.Run("index generation keeps each positive result line", func(t *testing.T) {
		idx := buildIndex(src)
		if idx == nil {
			t.Fatal("combined aggregate index is nil")
		}
		for _, d := range deletions {
			assertTokens(t, idx.Old(d.line.New), d)
		}
	})

	t.Run("render lookup and highlighting use result lines", func(t *testing.T) {
		for _, d := range deletions {
			toks, signs := m.tokensWithSign(d.row, d.line, -1)
			if signs != 2 {
				t.Errorf("deletion %d sign columns = %d, want 2", d.line.New, signs)
			}
			assertTokens(t, toks, d)
			_, styled := m.styledText(d.row, d.line, d.flat)
			want := m.styles.Syntax(styles.SyntaxDel, crayon.Keyword).Render(d.keyword)
			if !strings.Contains(styled, want) {
				t.Errorf("deletion %d did not render %q as Keyword: %q", d.line.New, d.keyword, styled)
			}
		}
	})

	t.Run("window preprocessing uses the positive result line", func(t *testing.T) {
		for _, d := range deletions {
			idx := m.windowIndexFor(src, d.line, -1)
			if idx == nil {
				t.Errorf("deletion %d returned a nil window", d.line.New)
				continue
			}
			assertTokens(t, idx.Old(d.line.New), d)
		}
	})

	t.Run("ordinary aggregate neighbors retain old-line lookup", func(t *testing.T) {
		ordinaryRows := 0
		for _, r := range m.rows {
			if r.pre || r.line.Kind != diff.Deletion || r.line.Old <= 0 || strings.Contains(r.line.Text, "Next") {
				continue
			}
			ordinaryRows++
			toks, signs := m.tokensWithSign(m.rowForLine(r.flat), r.line, -1)
			if signs != 1 || !hasToken(toks, r.line, 1, crayon.Keyword, "func") {
				t.Errorf("ordinary deletion %q lookup = signs %d tokens %v", r.line.Text, signs, toks)
			}
		}
		if ordinaryRows != 2 {
			t.Fatalf("checked %d ordinary neighboring deletions, want 2", ordinaryRows)
		}
	})
}

func TestHugePagedCheckpointsHighlightScriptAndPHP(t *testing.T) {
	t.Run("huge paged HTML script opened at line 2 highlights JS at line 52000 via checkpoints", func(t *testing.T) {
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
		if !f.Paged() {
			t.Fatal("expected paged diff.File")
		}
		if f.NLines() <= hugeFileLines {
			t.Fatalf("NLines = %d, want > %d", f.NLines(), hugeFileLines)
		}

		m := New(false, styles.New())
		m.SetSize(100, 12)
		m.SetFile(f)

		targetDiffRow := f.RowOf(diff.Line{Kind: diff.Addition, New: targetLine})
		if targetDiffRow < 0 {
			t.Fatalf("RowOf line %d failed", targetLine)
		}
		targetRow := m.PreRows() + targetDiffRow

		// Advance in steps <= syntaxCheckpointGap (16,384) to exercise per-512-line checkpointing.
		for _, off := range []int{0, 15_000, 30_000, 45_000, targetRow - 2} {
			m.JumpTo(off)
			_ = m.View()
		}

		m.synMeta.mu.Lock()
		cp := m.synMeta.checkpoints[f]
		cpLen := 0
		cpStep := 0
		var targetCursor crayon.Cursor
		targetChunk := (targetLine - 1) / syntaxWindowLines
		if cp != nil {
			cpLen = len(cp.newCur)
			cpStep = cp.step
			if targetChunk < cpLen {
				targetCursor = cp.newCur[targetChunk]
			}
		}
		m.synMeta.mu.Unlock()

		if cp == nil {
			t.Fatal("expected cached checkpoints in m.synMeta.checkpoints")
		}
		if cpStep != syntaxWindowLines {
			t.Fatalf("checkpoint step = %d, want %d", cpStep, syntaxWindowLines)
		}
		if cpLen <= targetChunk {
			t.Fatalf("cached %d checkpoints, want > %d", cpLen, targetChunk)
		}
		if targetCursor.Equal(crayon.Cursor{}) {
			t.Fatal("checkpoint at line 52000 lost embedded <script> state (zero Cursor)")
		}

		m.JumpTo(targetRow - 2)
		view := m.View()
		for _, want := range []string{
			m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("function"),
			m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("return"),
			m.styles.Syntax(styles.SyntaxAdd, crayon.String).Render(`"ok"`),
		} {
			if !strings.Contains(view, want) {
				t.Fatalf("line 52000 inside <script> missing JS highlight %q:\n%q", want, view)
			}
		}

		// Jump back to an earlier unvisited chunk (line 20,000) and verify cpHit restores JS state.
		m.JumpTo(20_000)
		midView := m.View()
		wantConst := m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("const")
		if !strings.Contains(midView, wantConst) {
			t.Fatalf("line 20000 checkpoint hit missing JS Keyword highlight %q:\n%q", wantConst, midView)
		}
	})

	t.Run("huge paged PHP highlights line 52000 cleanly with checkpoints and cold fallback", func(t *testing.T) {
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
		if !f.Paged() || f.NLines() <= hugeFileLines {
			t.Fatalf("expected huge paged PHP diff (paged=%v lines=%d)", f.Paged(), f.NLines())
		}
		targetDiffRow := f.RowOf(diff.Line{Kind: diff.Addition, New: targetLine})
		if targetDiffRow < 0 {
			t.Fatalf("RowOf line %d failed", targetLine)
		}

		// Advancing caches checkpoints and highlights PHP at line 52,000.
		m := New(false, styles.New())
		m.SetSize(100, 12)
		m.SetFile(f)
		targetRow := m.PreRows() + targetDiffRow
		for _, off := range []int{0, 15_000, 30_000, 45_000, targetRow - 2} {
			m.JumpTo(off)
			_ = m.View()
		}
		m.synMeta.mu.Lock()
		cp := m.synMeta.checkpoints[f]
		cpLen := 0
		if cp != nil {
			cpLen = len(cp.newCur)
		}
		m.synMeta.mu.Unlock()
		if cp == nil || cpLen <= (targetLine-1)/syntaxWindowLines {
			t.Fatalf("expected PHP checkpoints past chunk %d, got %d", (targetLine-1)/syntaxWindowLines, cpLen)
		}
		view := m.View()
		wantKW := m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("function")
		wantStr := m.styles.Syntax(styles.SyntaxAdd, crayon.String).Render(`"php-ok"`)
		if !strings.Contains(view, wantKW) || !strings.Contains(view, wantStr) {
			t.Fatalf("huge paged PHP view missing PHP tokens at line 52000:\n%q", view)
		}

		// A cold jump cannot seed exact PHP state, so the view stays plain.
		cold := New(false, styles.New())
		cold.SetSize(100, 12)
		cold.SetFile(f)
		cold.JumpTo(cold.PreRows() + targetDiffRow - 2)
		coldView := cold.View()
		if strings.Contains(coldView, wantKW) || strings.Contains(coldView, wantStr) {
			t.Fatalf("cold jump on huge paged PHP used unproven highlighting:\n%q", coldView)
		}
	})
}
