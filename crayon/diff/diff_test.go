package diff_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/diff"
)

type tok struct {
	class crayon.Class
	text  string
}

func spansOf(run []crayon.Token, src string) []tok {
	out := make([]tok, 0, len(run))
	for _, w := range run {
		start, end, class := w.Unpack()
		out = append(out, tok{class, src[start:end]})
	}
	return out
}

func hasTok(got []tok, want tok) bool {
	return slices.Contains(got, want)
}

func hasKeyword(toks []tok) bool {
	for _, v := range toks {
		if v.class == crayon.Keyword {
			return true
		}
	}
	return false
}

func loadFixtureLines(tb testing.TB, path string) []string {
	tb.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("%s: %v", path, err)
	}
	return strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
}

func requireCursorMatch(t *testing.T, context string, got, want crayon.Cursor) {
	t.Helper()
	if got.Language() != want.Language() {
		t.Fatalf("%s: cursor language = %v, want %v", context, got.Language().Name(), want.Language().Name())
	}
	if got.Degraded() != want.Degraded() {
		t.Fatalf("%s: cursor degraded = %v, want %v", context, got.Degraded(), want.Degraded())
	}
	if !want.Degraded() && !got.Equal(want) {
		t.Fatalf("%s: restored cursor differs from saved cursor", context)
	}
}

func TestBuilderAPIAndNilSafety(t *testing.T) {
	if diff.NewBuilder(nil) != nil || diff.NewBuilderCap(nil, 10) != nil {
		t.Fatal("nil language produced non-nil Builder")
	}
	var nilBuilder *diff.Builder
	nilBuilder.Old("x", 1)
	nilBuilder.New("x", 1)
	nilBuilder.Context("x", 1, 1)
	nilBuilder.SkipOld("x")
	nilBuilder.SkipNew("x")
	nilBuilder.SkipContext("x")
	nilBuilder.SetMaxLineBytes(10)
	nilBuilder.SeedMidFile("x", "x", 2, 2)
	nilBuilder.SetCursors(crayon.Cursor{}, crayon.Cursor{})
	nilBuilder.ResetOld()
	nilBuilder.ResetNew()
	nilBuilder.Reset()
	if nilBuilder.Bytes() != 0 || nilBuilder.Build() != nil {
		t.Fatal("nil Builder returned non-zero values")
	}
	if o, n := nilBuilder.Cursors(); o.Language() != nil || n.Language() != nil {
		t.Fatal("nil Builder.Cursors returned non-zero cursor")
	}

	var nilIdx *diff.Index
	if nilIdx.Old(1) != nil || nilIdx.New(1) != nil || nilIdx.Bytes() != 0 || nilIdx.Language() != nil {
		t.Fatal("nil Index returned non-zero values")
	}

	goLang := crayon.Lookup("go")
	b := diff.NewBuilderCap(goLang, 8)
	b.Context("package demo", 1, 1)
	b.Old("/* old opens block comment", 2)
	b.New("const ok = true", 2)
	b.Context("return ok", 3, 3)

	oldCur, newCur := b.Cursors()
	if oldCur.Equal(newCur) {
		t.Fatal("expected diverged cursors after old opens comment")
	}

	resumed := diff.NewBuilder(goLang)
	resumed.SetCursors(oldCur, newCur)
	ro, rn := resumed.Cursors()
	if !ro.Equal(oldCur) || !rn.Equal(newCur) {
		t.Fatal("Builder SetCursors round-trip failed")
	}

	if b.Bytes() <= 0 {
		t.Fatalf("Builder.Bytes() = %d, want > 0", b.Bytes())
	}
	idx := b.Build()
	if idx.Language() != goLang || idx.Bytes() <= 0 {
		t.Fatalf("Index metadata invalid: lang=%v bytes=%d", idx.Language(), idx.Bytes())
	}
	if got := spansOf(idx.Old(3), "return ok"); !slices.Equal(got, []tok{{crayon.Comment, "return ok"}}) {
		t.Fatalf("Old side line 3 = %v, want Comment", got)
	}
	if got := spansOf(idx.New(3), "return ok"); !hasTok(got, tok{crayon.Keyword, "return"}) {
		t.Fatalf("New side line 3 = %v, want Keyword return", got)
	}
}

func TestBuilderSidesAndMatchesScanner(t *testing.T) {
	goLang := crayon.Lookup("go")

	b := diff.NewBuilder(goLang)
	b.Old("/* start", 1)
	b.New("x := 1", 1)
	b.Context("   middle */ y", 2, 2)
	idx := b.Build()

	if got := spansOf(idx.Old(1), "/* start"); !slices.Equal(got, []tok{{crayon.Comment, "/* start"}}) {
		t.Fatalf("old line 1 = %v", got)
	}
	if got := spansOf(idx.New(1), "x := 1"); !slices.Equal(got, []tok{{crayon.Operator, ":="}, {crayon.Number, "1"}}) {
		t.Fatalf("new line 1 = %v", got)
	}
	const mid = "   middle */ y"
	if got := spansOf(idx.Old(2), mid); !slices.Equal(got, []tok{{crayon.Comment, "   middle */"}}) {
		t.Fatalf("old line 2 = %v", got)
	}
	if got := spansOf(idx.New(2), mid); !slices.Equal(got, []tok{{crayon.Operator, "*/"}}) {
		t.Fatalf("new line 2 = %v", got)
	}

	lines := loadFixtureLines(t, filepath.Join("..", "testdata", "sample.go"))
	b2 := diff.NewBuilder(goLang)
	sc := crayon.NewScanner(goLang)
	var buf []crayon.Span
	for i, line := range lines {
		buf = sc.ScanLine(buf[:0], line)
		want := make([]tok, len(buf))
		for k, s := range buf {
			want[k] = tok{s.Class, line[s.Start:s.End]}
		}
		b2.Context(line, i+1, i+1)
		if got := spansOf(b2.Build().Old(i+1), line); !slices.Equal(got, want) {
			t.Fatalf("line %d: diff index %v != scanner %v", i+1, got, want)
		}
	}
}

func TestIndexMissingLineSlabsAndDivergence(t *testing.T) {
	goLang := crayon.Lookup("go")

	b := diff.NewBuilder(goLang)
	b.New("x := 1", 1)
	idx := b.Build()
	if got := idx.New(9); got != nil {
		t.Fatalf("line 9 = %v, want nil", got)
	}
	if got := idx.Old(1); got != nil {
		t.Fatalf("old line 1 = %v, want nil", got)
	}

	// Context followed by Old/New overwrite and shifted Context preserves pre-divergence lines.
	b = diff.NewBuilder(goLang)
	b.Context("a := 1", 1, 1)
	b.Context("b := 2", 2, 2)
	b.Old("oldOnly := 3", 2)
	b.Old("deleted := 4", 3)
	b.New("added := 5", 3)
	b.Context("tail := 6", 4, 4)
	b.Context("shifted := 7", 5, 8)
	idx = b.Build()

	if got := spansOf(idx.Old(2), "oldOnly := 3"); len(got) != 2 || got[1] != (tok{crayon.Number, "3"}) {
		t.Fatalf("old line 2 = %v", got)
	}
	if got := spansOf(idx.New(2), "b := 2"); len(got) != 2 || got[1] != (tok{crayon.Number, "2"}) {
		t.Fatalf("new line 2 must preserve pre-divergence context, got %v", got)
	}
	if got := spansOf(idx.Old(5), "shifted := 7"); len(got) != 2 || got[1] != (tok{crayon.Number, "7"}) {
		t.Fatalf("old shifted line 5 = %v", got)
	}
	if got := spansOf(idx.New(8), "shifted := 7"); len(got) != 2 || got[1] != (tok{crayon.Number, "7"}) {
		t.Fatalf("new shifted line 8 = %v", got)
	}
	if idx.New(5) != nil {
		t.Fatalf("new line 5 = %v, want nil", idx.New(5))
	}

	// Windowed sparse chunks keep memory compact past 1M lines.
	bw := diff.NewBuilderCap(goLang, 64)
	for ln := 1_000_000; ln < 1_000_064; ln++ {
		bw.Context(`func f() { _ = "ok" }`, ln, ln)
	}
	widx := bw.Build()
	if widx.Bytes() > 16<<10 {
		t.Fatalf("windowed diff index used %d bytes, want < 16 KiB", widx.Bytes())
	}
	if got := spansOf(widx.New(1_000_000), `func f() { _ = "ok" }`); len(got) == 0 || got[0] != (tok{crayon.Keyword, "func"}) {
		t.Fatalf("line 1,000,000 tokens = %v", got)
	}
	if widx.New(999_999) != nil {
		t.Fatal("line before base returned non-nil")
	}

	// Distant hunks stay sparse in memory.
	bs := diff.NewBuilder(goLang)
	line10 := "func early() int { return 10 }"
	line200k := "func late() int { return 200000 }"
	bs.Old(line10, 10)
	bs.Old(line200k, 200000)
	sidx := bs.Build()
	if sidx.Bytes() >= 16*1024 {
		t.Fatalf("sparse index Bytes() = %d, want < %d", sidx.Bytes(), 16*1024)
	}
	if sidx.Old(100000) != nil || sidx.Old(11) != nil {
		t.Fatal("unrecorded lines in sparse gap must return nil")
	}
}

func TestEmbedsHeredocsResetSkipAndSeedMidFile(t *testing.T) {
	// Context opens an embed region and subsequent diverged edits inherit it on both sides.
	b := diff.NewBuilder(crayon.Detect("x.html", ""))
	b.Context("<script>", 1, 1)
	b.Old("const a = 1;", 2)
	b.New("const b = 2;", 2)
	idx := b.Build()
	if got := spansOf(idx.Old(2), "const a = 1;"); !slices.Equal(got, []tok{
		{crayon.Keyword, "const"}, {crayon.Operator, "="}, {crayon.Number, "1"}, {crayon.Punct, ";"},
	}) {
		t.Fatalf("old side = %v", got)
	}
	if got := spansOf(idx.New(2), "const b = 2;"); !slices.Equal(got, []tok{
		{crayon.Keyword, "const"}, {crayon.Operator, "="}, {crayon.Number, "2"}, {crayon.Punct, ";"},
	}) {
		t.Fatalf("new side = %v", got)
	}

	// Diverging pre-context embed state must not alias across old and new.
	b = diff.NewBuilder(crayon.Detect("page.html", ""))
	b.Old("<script>", 1)
	b.Context("const a = 1; </script>", 2, 1)
	idx = b.Build()
	if oldGot := spansOf(idx.Old(2), "const a = 1; </script>"); !hasKeyword(oldGot) {
		t.Fatalf("old side before </script> should highlight as JS: %v", oldGot)
	}
	if newGot := spansOf(idx.New(1), "const a = 1; </script>"); hasKeyword(newGot) {
		t.Fatalf("new side was never in <script>, got aliased JS tokens: %v", newGot)
	}

	// Context after closed heredoc merges both sides cleanly.
	b = diff.NewBuilder(crayon.Lookup("shell"))
	b.Old("cat <<EOF", 1)
	b.Old("body", 2)
	b.Old("EOF", 3)
	b.Context("if true; then", 4, 1)
	idx = b.Build()
	if !slices.Equal(spansOf(idx.Old(4), "if true; then"), spansOf(idx.New(1), "if true; then")) {
		t.Fatal("context line after closed heredoc diverged between sides")
	}

	// Unterminated heredoc stays shared between synced context sides.
	bh := diff.NewBuilder(crayon.Lookup("shell"))
	bh.Context("cat <<EOF", 1, 1)
	bh.Context("never closed", 2, 2)
	oldCur, newCur := bh.Cursors()
	if !oldCur.Equal(newCur) {
		t.Fatal("synced context heredoc cursors diverged")
	}
	hidx := bh.Build()
	if got := spansOf(hidx.Old(2), "never closed"); !slices.Equal(got, []tok{{crayon.String, "never closed"}}) {
		t.Fatalf("heredoc line 2 = %v", got)
	}

	// ResetOld / ResetNew stay isolated to their side.
	goLang := crayon.Lookup("go")
	br := diff.NewBuilder(goLang)
	br.Old("/* open on old", 1)
	br.New("x := 1", 1)
	br.ResetNew()
	br.Old("still comment */", 2)
	if got := spansOf(br.Build().Old(2), "still comment */"); !slices.Equal(got, []tok{{crayon.Comment, "still comment */"}}) {
		t.Fatalf("ResetNew wiped old side state: %v", got)
	}

	// SetMaxLineBytes + SkipContext / SkipOld / SkipNew.
	bs := diff.NewBuilder(goLang)
	bs.SetMaxLineBytes(2048)
	longLine := "x := 1; /* " + strings.Repeat("a", 4096)
	bs.New(longLine, 1)
	bs.New("still comment */ y := 2", 2)
	sidx := bs.Build()
	if sidx.New(1) != nil {
		t.Fatalf("oversized line stored %d tokens, want nil", len(sidx.New(1)))
	}
	if got := spansOf(sidx.New(2), "still comment */ y := 2"); !slices.Equal(got, []tok{
		{crayon.Comment, "still comment */"}, {crayon.Operator, ":="}, {crayon.Number, "2"},
	}) {
		t.Fatalf("line after oversized opener = %v", got)
	}

	bs.Reset()
	bs.SetMaxLineBytes(0)
	bs.SkipContext("/* shared comment")
	bs.SkipOld("still open on old")
	bs.SkipNew("closes on new */")
	bs.Context("x := 1", 10, 10)
	sidx = bs.Build()
	if got := spansOf(sidx.Old(10), "x := 1"); !slices.Equal(got, []tok{{crayon.Comment, "x := 1"}}) {
		t.Fatalf("old side after SkipOld = %v, want Comment", got)
	}
	if got := spansOf(sidx.New(10), "x := 1"); !slices.Equal(got, []tok{{crayon.Operator, ":="}, {crayon.Number, "1"}}) {
		t.Fatalf("new side after SkipNew = %v, want code tokens", got)
	}

	// SeedMidFile independently per side for PHP and Astro.
	bPHP := diff.NewBuilder(crayon.Detect("index.php", ""))
	bPHP.SeedMidFile("<?php", "<?php echo 1; ?>", 50, 50)
	phpLine := `$x = 1; echo "hi";`
	bPHP.Old(phpLine, 50)
	bPHP.New(phpLine, 50)
	idxPHP := bPHP.Build()
	if got := spansOf(idxPHP.Old(50), phpLine); !hasTok(got, tok{crayon.Constant, "$x"}) || !hasTok(got, tok{crayon.Keyword, "echo"}) {
		t.Fatalf("SeedMidFile PHP old side = %v", got)
	}
	if got := spansOf(idxPHP.New(50), phpLine); hasTok(got, tok{crayon.Keyword, "echo"}) {
		t.Fatalf("SeedMidFile closed PHP on line 1 wrongly entered PHP mode: %v", got)
	}
}

func TestDiffCursorCheckpointsAndSaturation(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "testdata", "sample.*"))
	if err != nil {
		t.Fatalf("glob fixtures: %v", err)
	}
	if len(paths) == 0 {
		t.Fatal("no fixtures found")
	}
	// Verify emit-vs-skip parity across all sample fixtures.
	for _, path := range paths {
		lines := loadFixtureLines(t, path)
		lang := crayon.Detect(path, "")
		emitOld, skipOld := diff.NewBuilder(lang), diff.NewBuilder(lang)
		emitNew, skipNew := diff.NewBuilder(lang), diff.NewBuilder(lang)
		emitCtx, skipCtx := diff.NewBuilder(lang), diff.NewBuilder(lang)
		for i, line := range lines {
			ln := i + 1
			emitOld.Old(line, ln)
			skipOld.SkipOld(line)
			eo, _ := emitOld.Cursors()
			so, _ := skipOld.Cursors()
			requireCursorMatch(t, path+" Old/SkipOld", eo, so)

			emitNew.New(line, ln)
			skipNew.SkipNew(line)
			_, en := emitNew.Cursors()
			_, sn := skipNew.Cursors()
			requireCursorMatch(t, path+" New/SkipNew", en, sn)

			emitCtx.Context(line, ln, ln)
			skipCtx.SkipContext(line)
			ecOld, ecNew := emitCtx.Cursors()
			scOld, scNew := skipCtx.Cursors()
			requireCursorMatch(t, path+" Context/SkipContext old", ecOld, scOld)
			requireCursorMatch(t, path+" Context/SkipContext new", ecNew, scNew)
		}
	}

	// Verify cursor saturation propagates through all 6 diff.Builder modes.
	rust := crayon.Lookup("rust")
	tsx := crayon.Lookup("tsx")
	modes := []struct {
		name string
		call func(*diff.Builder, string, int)
		side int
	}{
		{"Old", func(b *diff.Builder, s string, ln int) { b.Old(s, ln) }, -1},
		{"New", func(b *diff.Builder, s string, ln int) { b.New(s, ln) }, 1},
		{"Context", func(b *diff.Builder, s string, ln int) { b.Context(s, ln, ln) }, 0},
		{"SkipOld", func(b *diff.Builder, s string, _ int) { b.SkipOld(s) }, -1},
		{"SkipNew", func(b *diff.Builder, s string, _ int) { b.SkipNew(s) }, 1},
		{"SkipContext", func(b *diff.Builder, s string, _ int) { b.SkipContext(s) }, 0},
	}
	for _, tc := range []struct {
		name string
		lang *crayon.Language
		line string
	}{
		{"nested comments", rust, strings.Repeat("/*", 8) + "*/"},
		{"JSX return stack", tsx, "const view = <A>{<B>{<C>{<D />}}}"},
		{"Rust raw hash run", rust, "r" + strings.Repeat("#", 16) + `"body"` + strings.Repeat("#", 16)},
	} {
		for _, m := range modes {
			b := diff.NewBuilder(tc.lang)
			m.call(b, tc.line, 1)
			o, n := b.Cursors()
			if m.side <= 0 && !o.Degraded() {
				t.Fatalf("%s/%s: old cursor not degraded", tc.name, m.name)
			}
			if m.side >= 0 && !n.Degraded() {
				t.Fatalf("%s/%s: new cursor not degraded", tc.name, m.name)
			}
		}
	}
}
