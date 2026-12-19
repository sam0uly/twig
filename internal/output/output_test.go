package output

import (
	"fmt"
	"strings"
	"testing"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/ui/styles"
)

const patch = "diff --git a/x.go b/x.go\n" +
	"--- a/x.go\n" +
	"+++ b/x.go\n" +
	"@@ -1,2 +1,2 @@\n" +
	" keep\n" +
	"-old\n" +
	"+new\n"

func parsed(t *testing.T) []*diff.File {
	t.Helper()
	d := diff.Parse(patch)
	if len(d.Files) != 1 {
		t.Fatalf("parsed %d files, want 1", len(d.Files))
	}
	return d.Files
}

func TestPatchIsPlainWithoutColor(t *testing.T) {
	got := Patch(parsed(t), false)
	if strings.Contains(got, "\x1b[") {
		t.Fatalf("plain output carries an escape:\n%q", got)
	}
	if !strings.Contains(got, "+new") || !strings.Contains(got, "-old") {
		t.Fatalf("the patch lost its signs:\n%s", got)
	}
}

func TestPatchPaintsByLineKind(t *testing.T) {
	got := Patch(parsed(t), true)

	for _, want := range []string{ansiGreen + "+new", ansiRed + "-old", ansiCyan + "@@"} {
		if !strings.Contains(got, want) {
			t.Fatalf("colored patch is missing %q:\n%q", want, got)
		}
	}
	// The file header stays a header, not an addition or a deletion.
	if !strings.Contains(got, ansiDim+"diff --git") {
		t.Fatalf("the file header is not dimmed:\n%q", got)
	}
	if strings.Contains(got, ansiGreen+"diff --git") || strings.Contains(got, ansiRed+"diff --git") {
		t.Fatalf("the file header was painted as a change:\n%q", got)
	}
}

func TestPatchSkipsAFileWithNoHunks(t *testing.T) {
	file := &diff.File{OldPath: "crlf.txt", NewPath: "crlf.txt", Kind: diff.Modified}
	if got := Patch([]*diff.File{file}, false); got != "" {
		t.Fatalf("a file with no hunk produced a patch: %q", got)
	}
}

// git names both sides in the diff --git line; /dev/null is for --- and +++.
func TestPatchNamesBothSidesOfACreatedOrDeletedFile(t *testing.T) {
	added := &diff.File{Kind: diff.Added, OldPath: "a.go", NewPath: "a.go", NewMode: "100644"}
	added.Hunks = parsed(t)[0].Hunks

	deleted := &diff.File{Kind: diff.Deleted, OldPath: "g.go", NewPath: "g.go", OldMode: "100755"}
	deleted.Hunks = parsed(t)[0].Hunks

	got := Patch([]*diff.File{added, deleted}, false)

	for _, want := range []string{
		"diff --git a/a.go b/a.go\nnew file mode 100644\n--- /dev/null\n+++ b/a.go\n",
		"diff --git a/g.go b/g.go\ndeleted file mode 100755\n--- a/g.go\n+++ /dev/null\n",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("patch is missing\n%s\ngot:\n%s", want, got)
		}
	}
}

func TestPatchStatesAModeChange(t *testing.T) {
	file := &diff.File{Kind: diff.Modified, OldPath: "s.sh", NewPath: "s.sh", OldMode: "100644", NewMode: "100755"}

	got := Patch([]*diff.File{file}, false)
	want := "diff --git a/s.sh b/s.sh\nold mode 100644\nnew mode 100755\n"
	if got != want {
		t.Fatalf("patch =\n%q\nwant\n%q", got, want)
	}
}

// The hunk structure has to survive the painter for interactive.diffFilter.
func TestPatchKeepsHunkStructure(t *testing.T) {
	const multi = "diff --git a/x.go b/x.go\n" +
		"--- a/x.go\n" +
		"+++ b/x.go\n" +
		"@@ -1,3 +1,3 @@\n" +
		" one\n-two\n+TWO\n three\n" +
		"@@ -20,3 +20,3 @@\n" +
		" twenty\n-old\n+new\n" +
		" tail\n" +
		"diff --git a/y.go b/y.go\n" +
		"--- a/y.go\n" +
		"+++ b/y.go\n" +
		"@@ -5 +5 @@\n" +
		"-a\n+b\n"

	before := diff.Parse(multi)
	after := diff.Parse(Patch(before.Files, false))

	if len(after.Files) != len(before.Files) {
		t.Fatalf("round trip changed the file count: %d, want %d", len(after.Files), len(before.Files))
	}
	for i, want := range before.Files {
		got := after.Files[i]
		if len(got.Hunks) != len(want.Hunks) {
			t.Fatalf("%s: %d hunks after the round trip, want %d", want.Path(), len(got.Hunks), len(want.Hunks))
		}
		for h := range want.Hunks {
			if got.Hunks[h].Header != want.Hunks[h].Header {
				t.Fatalf("%s hunk %d header %q, want %q", want.Path(), h, got.Hunks[h].Header, want.Hunks[h].Header)
			}
			if len(got.Hunks[h].Lines) != len(want.Hunks[h].Lines) {
				t.Fatalf("%s hunk %d has %d lines, want %d", want.Path(), h, len(got.Hunks[h].Lines), len(want.Hunks[h].Lines))
			}
		}
	}
}

func TestPatchPrintsAMergedPathAsItStands(t *testing.T) {
	d := diff.Parse("diff --cc f.go\n--- a/f.go\n+++ b/f.go\n@@@ -1,1 -1,1 +1,2 @@@\n+ a\n++b\n")
	if len(d.Files) != 1 {
		t.Fatalf("parsed %d files, want 1", len(d.Files))
	}

	got := Patch(d.Files, false)
	want := "diff --cc f.go\n@@@ -1,1 -1,1 +1,2 @@@\n+ a\n++b\n"
	if got != want {
		t.Fatalf("patch =\n%q\nwant\n%q", got, want)
	}
}

func TestStripANSILeavesTheTextBehind(t *testing.T) {
	const painted = "\x1b[2mdiff --git a/x.go b/x.go\x1b[0m\n" +
		"\x1b[36m@@ -1 +1 @@\x1b[0m\n" +
		"\x1b[32m+new\x1b[0m\n"

	want := "diff --git a/x.go b/x.go\n@@ -1 +1 @@\n+new\n"
	if got := StripANSI(painted); got != want {
		t.Fatalf("StripANSI = %q, want %q", got, want)
	}
	if got := StripANSI("no colour here"); got != "no colour here" {
		t.Fatalf("StripANSI changed plain text: %q", got)
	}
}

func TestPatchColorSyntaxHighlightsCodeAndStripsCleanly(t *testing.T) {
	const goPatch = "diff --git a/main.go b/main.go\n" +
		"--- a/main.go\n" +
		"+++ b/main.go\n" +
		"@@ -1,3 +1,3 @@\n" +
		" package main\n" +
		"-func old() { return 1 }\n" +
		"+func next() { return 2 }\n"

	d := diff.Parse(goPatch)
	plain := Patch(d.Files, false)
	colored := Patch(d.Files, true)

	if StripANSI(colored) != plain {
		t.Fatalf("StripANSI(colored) != plain:\ngot:\n%q\nwant:\n%q", StripANSI(colored), plain)
	}
	if !strings.Contains(colored, syntaxANSI[crayon.Keyword]+"func") {
		t.Fatalf("colored Go patch missing Keyword syntax highlight:\n%q", colored)
	}
	if !strings.Contains(colored, syntaxANSI[crayon.Number]+"2") {
		t.Fatalf("colored Go patch missing Number syntax highlight:\n%q", colored)
	}
}

func TestPatchMidHunkTripleSignsDoNotBreakSyntax(t *testing.T) {
	const sqlPatch = "diff --git a/q.sql b/q.sql\n" +
		"--- a/q.sql\n" +
		"+++ b/q.sql\n" +
		"@@ -1,3 +1,3 @@\n" +
		"--- old comment\n" +
		"-SELECT 1;\n" +
		"+-- new comment\n" +
		"+SELECT 2;\n"

	d := diff.Parse(sqlPatch)
	plain := Patch(d.Files, false)
	colored := Patch(d.Files, true)
	if StripANSI(colored) != plain {
		t.Fatalf("StripANSI mismatch:\ngot:\n%q\nwant:\n%q", StripANSI(colored), plain)
	}
	if strings.Contains(colored, ansiDim+"--- old comment") {
		t.Fatalf("deleted SQL comment was misclassified as a patch header:\n%q", colored)
	}
	if !strings.Contains(colored, syntaxANSI[crayon.Keyword]+"SELECT") {
		t.Fatalf("syntax highlighting died after deleted '---' line:\n%q", colored)
	}

	const cppPatch = "diff --git a/a.cpp b/a.cpp\n" +
		"--- a/a.cpp\n" +
		"+++ b/a.cpp\n" +
		"@@ -1,2 +1,3 @@\n" +
		" int i = 0;\n" +
		"+++i;\n" +
		"+return i;\n"
	d2 := diff.Parse(cppPatch)
	c2 := Patch(d2.Files, true)
	if strings.Contains(c2, ansiDim+"+++i;") {
		t.Fatalf("added '++i;' was misclassified as a patch header:\n%q", c2)
	}
	if !strings.Contains(c2, syntaxANSI[crayon.Keyword]+"return") {
		t.Fatalf("syntax highlighting died after added '+++' line:\n%q", c2)
	}
}

func TestStripANSIHandlesCSIAndOSC(t *testing.T) {
	in := "\x1b]8;;https://example.com\x07link\x1b]8;;\x07 \x1b]0;title\x1b\\\x1b[2~ok\x1b[1@!"
	if got := StripANSI(in); got != "link ok!" {
		t.Fatalf("StripANSI = %q, want %q", got, "link ok!")
	}
	if got := patchFirstLine([]string{"@@ -50,2 +50,2 @@ func f(x +1, y int)", " body"}); got != "" {
		t.Fatalf("patchFirstLine falsely matched hunk context: %q", got)
	}
}

func TestPatchTier1Regressions(t *testing.T) {
	// 1. Long (>2048 byte) line opening a block comment must still advance state.
	longOpen := "+/* " + strings.Repeat("x", 2100)
	longPatch := "diff --git a/long.go b/long.go\n--- a/long.go\n+++ b/long.go\n@@ -0,0 +1,2 @@\n" +
		longOpen + "\n+still in comment */\n"
	d := diff.Parse(longPatch)
	colored := Patch(d.Files, true)
	if !strings.Contains(colored, syntaxANSI[crayon.Comment]+"still in comment */") {
		t.Fatalf("long line dropped block comment state on line 2:\n%q", colored)
	}

	// 2. Added/deleted files from diff.Parse must not emit "diff --git a//dev/null".
	const addedRaw = "diff --git a/added.go b/added.go\nnew file mode 100644\n--- /dev/null\n+++ b/added.go\n@@ -0,0 +1,1 @@\n+package p\n"
	da := diff.Parse(addedRaw)
	plain := Patch(da.Files, false)
	if strings.Contains(plain, "/dev/null b/") || !strings.Contains(plain, "diff --git a/added.go b/added.go") {
		t.Fatalf("filePatch emitted bad diff header for added file:\n%q", plain)
	}

	// 3. Replacing line 1 with a Python shebang must prefer new line 1 over deleted old line 1.
	const shebangRaw = "diff --git a/run b/run\n--- a/run\n+++ b/run\n@@ -1,2 +1,2 @@\n-# old comment\n+#!/usr/bin/env python3\n def f(): return 1\n"
	ds := diff.Parse(shebangRaw)
	cs := Patch(ds.Files, true)
	if !strings.Contains(cs, syntaxANSI[crayon.Keyword]+"def") {
		t.Fatalf("Patch failed to detect new-side Python shebang:\n%q", cs)
	}
}

func TestSyntaxANSIMatchesPalette(t *testing.T) {
	palette := styles.SyntaxPalette()
	for class := range crayon.ClassCount {
		fg := palette[class]
		want := ""
		if fg != nil {
			r, g, b, _ := fg.RGBA()
			want = fmt.Sprintf("\x1b[38;2;%d;%d;%dm", r>>8, g>>8, b>>8)
		}
		if got := syntaxANSI[class]; got != want {
			t.Errorf("syntaxANSI[%d] = %q, want palette-derived %q", class, got, want)
		}
	}
}

func TestPatchWithOptionsColorWithoutSyntax(t *testing.T) {
	const goPatch = "diff --git a/main.go b/main.go\n" +
		"--- a/main.go\n" +
		"+++ b/main.go\n" +
		"@@ -1,3 +1,3 @@\n" +
		" package main\n" +
		"-func old() int { return 1 }\n" +
		"+func next() int { return 2 }\n"

	d := diff.Parse(goPatch)
	plain := PatchWithOptions(d.Files, PatchOptions{Color: false, Syntax: false})
	got := PatchWithOptions(d.Files, PatchOptions{Color: true, Syntax: false})

	if StripANSI(got) != plain {
		t.Fatalf("StripANSI mismatch:\ngot:\n%q\nwant:\n%q", StripANSI(got), plain)
	}
	for _, want := range []string{
		ansiDim + "diff --git a/main.go b/main.go",
		ansiCyan + "@@ -1,3 +1,3 @@",
		ansiRed + "-func old() int { return 1 }",
		ansiGreen + "+func next() int { return 2 }",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("color-only patch missing %q:\n%q", want, got)
		}
	}
	for c, seq := range syntaxANSI {
		if seq != "" && strings.Contains(got, seq) {
			t.Fatalf("color-only patch leaked syntaxANSI[%d] (%q):\n%q", c, seq, got)
		}
	}
	if strings.Contains(got, "\x1b[38;2;") || strings.Contains(got, "\x1b[1;38;2;") {
		t.Fatalf("color-only patch emitted RGB syntax escape:\n%q", got)
	}
}

func TestPatchPagedBlockCommentAcrossHunkGap(t *testing.T) {
	var oldText, newText strings.Builder
	oldText.WriteString("package p\n/* old start\n")
	newText.WriteString("package p\n/* new start\n")
	for i := range 50 {
		fmt.Fprintf(&oldText, "comment gap line %d\n", i)
		fmt.Fprintf(&newText, "comment gap line %d\n", i)
	}
	oldText.WriteString("func insideGapCommentOld() { return 1 }\n")
	newText.WriteString("func insideGapCommentNew() { return 2 }\n")
	oldText.WriteString("*/\n")
	newText.WriteString("*/\n")
	// Add enough trailing lines to cross diff's pageRows (4096) threshold.
	for i := range 4200 {
		fmt.Fprintf(&newText, "var tail%d = %d\n", i, i)
	}

	f := diff.Generate("gap.go", diff.Modified, oldText.String(), newText.String(), diff.GenerateOptions{Context: 2})
	if !f.Paged() {
		t.Fatal("expected paged diff.File")
	}
	if f.NHunks() < 2 {
		t.Fatalf("expected at least 2 hunks separated by gap, got %d", f.NHunks())
	}

	plain := Patch([]*diff.File{f}, false)
	colored := Patch([]*diff.File{f}, true)
	if StripANSI(colored) != plain {
		t.Fatal("StripANSI(colored) != plain for paged diff")
	}

	wantComment := syntaxANSI[crayon.Comment] + "func insideGapCommentNew() { return 2 }"
	if !strings.Contains(colored, wantComment) {
		t.Fatalf("hunk 2 line inside block comment was not highlighted as Comment (want %q)", wantComment)
	}
	if strings.Contains(colored, syntaxANSI[crayon.Keyword]+"func insideGapCommentNew") {
		t.Fatal("hunk 2 line inside block comment was mis-highlighted as Keyword")
	}
}

func TestPatchResidentMidFilePHPUsesFirstLineSeed(t *testing.T) {
	var oldText, newText strings.Builder
	oldText.WriteString("<?php\n")
	newText.WriteString("<?php\n")
	for i := 2; i < 50; i++ {
		fmt.Fprintf(&oldText, "$v%d = %d;\n", i, i)
		fmt.Fprintf(&newText, "$v%d = %d;\n", i, i)
	}
	oldText.WriteString("return \"old\";\n")
	newText.WriteString("return \"hello\";\n")
	for i := 51; i <= 55; i++ {
		fmt.Fprintf(&oldText, "$tail%d = %d;\n", i, i)
		fmt.Fprintf(&newText, "$tail%d = %d;\n", i, i)
	}

	f := diff.Generate("page.php", diff.Modified, oldText.String(), newText.String(), diff.GenerateOptions{Context: 3})
	if f.Paged() {
		t.Fatal("expected resident diff.File")
	}
	if f.OldFirstLine != "<?php" || f.NewFirstLine != "<?php" {
		t.Fatalf("first lines = (%q, %q), want (<?php, <?php)", f.OldFirstLine, f.NewFirstLine)
	}
	if len(f.Hunks) != 1 || strings.HasPrefix(f.Hunks[0].Header, "@@ -1,") {
		t.Fatalf("expected a single mid-file hunk, got %d (%v)", len(f.Hunks), f.Hunks)
	}

	plain := Patch([]*diff.File{f}, false)
	colored := Patch([]*diff.File{f}, true)
	if StripANSI(colored) != plain {
		t.Fatalf("StripANSI mismatch:\ngot:\n%q\nwant:\n%q", StripANSI(colored), plain)
	}
	for _, want := range []string{
		syntaxANSI[crayon.Keyword] + "return",
		syntaxANSI[crayon.String] + `"hello"`,
		syntaxANSI[crayon.String] + `"old"`,
	} {
		if !strings.Contains(colored, want) {
			t.Fatalf("resident mid-file PHP patch missing %q:\n%q", want, colored)
		}
	}
}

func TestPatchFirstLineEdgeCases(t *testing.T) {
	t.Run("old starts at 1 and new starts at 5 returns old line 1 not added line", func(t *testing.T) {
		lines := []string{
			"@@ -1,2 +5,2 @@",
			"+foo",
			"-#!/usr/bin/env sh",
			" body",
		}
		if got := patchFirstLine(lines); got != "#!/usr/bin/env sh" {
			t.Fatalf("patchFirstLine = %q, want %q", got, "#!/usr/bin/env sh")
		}
	})

	t.Run("finds shebang after 20 deleted lines past old 16-row cap", func(t *testing.T) {
		for _, hdr := range []string{"@@ -5,20 +1,2 @@", "@@ -5,2 +1,2 @@"} {
			lines := make([]string, 0, 23)
			lines = append(lines, hdr)
			for i := range 20 {
				lines = append(lines, fmt.Sprintf("-deleted line %d", i))
			}
			lines = append(lines, "+#!/usr/bin/env python3", "+print(1)")
			if got := patchFirstLine(lines); got != "#!/usr/bin/env python3" {
				t.Fatalf("%s: patchFirstLine = %q, want %q", hdr, got, "#!/usr/bin/env python3")
			}
		}
	})
}
