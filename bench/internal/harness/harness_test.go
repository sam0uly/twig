package harness

import (
	"encoding/json"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"samouly.fun/twig/crayon"
)

func TestCoarseMappings(t *testing.T) {
	capCases := []struct {
		cap  string
		want Coarse
	}{
		{"keyword", Keyword},
		{"keyword.operator", Operator},
		{"keyword.type", Type},
		{"keyword.directive", Directive},
		{"preproc", Directive},
		{"define", Directive},
		{"attribute", Directive},
		{"attribute.builtin", Directive},
		{"conditional", Keyword},
		{"repeat", Keyword},
		{"include", Keyword},
		{"exception", Keyword},
		{"type", Type},
		{"type.builtin", Type},
		{"constructor", Type},
		{"module", Type},
		{"namespace", Type},
		{"function", Function},
		{"function.builtin", Function},
		{"function.call", Function},
		{"method", Function},
		{"variable.builtin", Builtin},
		{"string.special.key", Attribute},
		{"string", String},
		{"string.escape", String},
		{"character.special", String},
		{"markup.raw", String},
		{"text.literal", String},
		{"markup.heading", Heading},
		{"markup.heading.1", Heading},
		{"text.title", Heading},
		{"number", Number},
		{"number.float", Number},
		{"float", Number},
		{"boolean", Number},
		{"constant", Number},
		{"constant.builtin", Number},
		{"comment", Comment},
		{"comment.documentation", Comment},
		{"operator", Operator},
		{"punctuation.bracket", Operator},
		{"punctuation.delimiter", Operator},
		{"punctuation.special", Operator},
		{"tag.attribute", Attribute},
		{"property", Attribute},
		{"field", Attribute},
		{"variable.member", Attribute},
		{"variable.member.go", Attribute},
		{"tag.delimiter", Operator},
		{"tag", Tag},
		{"", Plain},
		{"variable", Plain},
		{"whitespace", Plain},
	}
	for _, tc := range capCases {
		if got := FromTreeSitterCapture(tc.cap); got != tc.want {
			t.Errorf("FromTreeSitterCapture(%q) = %s, want %s", tc.cap, got.CoarseName(), tc.want.CoarseName())
		}
	}

	crayonCases := []struct {
		class crayon.Class
		want  Coarse
	}{
		{crayon.Plain, Plain},
		{crayon.Keyword, Keyword},
		{crayon.Directive, Directive},
		{crayon.Attribute, Directive},
		{crayon.Type, Type},
		{crayon.Function, Function},
		{crayon.Macro, Function},
		{crayon.Builtin, Builtin},
		{crayon.String, String},
		{crayon.Escape, String},
		{crayon.Regex, String},
		{crayon.Number, Number},
		{crayon.Constant, Number},
		{crayon.Boolean, Number},
		{crayon.Key, Attribute},
		{crayon.Property, Attribute},
		{crayon.Tag, Tag},
		{crayon.Label, Tag},
		{crayon.Comment, Comment},
		{crayon.Doc, Comment},
		{crayon.Operator, Operator},
		{crayon.Punct, Operator},
		{crayon.Heading, Heading},
	}
	for _, tc := range crayonCases {
		if got := FromCrayon(tc.class); got != tc.want {
			t.Errorf("FromCrayon(%s) = %s, want %s", tc.class, got.CoarseName(), tc.want.CoarseName())
		}
	}
}

func corpusRoot() string {
	return filepath.Join("..", "..", "testdata", "corpus")
}

func TestCorpusCountsAndManifest(t *testing.T) {
	files, err := LoadCorpus(corpusRoot())
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for i := range files {
		counts[files[i].Suite]++
	}
	want := map[string]int{"main": 15, "longtail": 129}
	for suite, n := range want {
		if counts[suite] != n {
			t.Errorf("suite %s: got %d files, want %d", suite, counts[suite], n)
		}
	}
	for i := range files {
		f := &files[i]
		if len(f.Src) == 0 || len(f.Lines) == 0 {
			t.Errorf("%s/%s: empty file", f.Suite, f.Name)
		}
		if strings.Contains(f.Src, "\r\n") {
			t.Errorf("%s/%s: CRLF not normalized", f.Suite, f.Name)
		}
		if f.Suite == "longtail" && f.Name == "sample.fs" && f.TSLang != "fsharp" {
			t.Errorf("sample.fs TSLang = %q, want fsharp", f.TSLang)
		}
		if f.Suite == "longtail" && f.Name == "site.pp" && (f.Lang != "puppet" || f.TSLang != "puppet") {
			t.Errorf("site.pp mapping = %q/%q, want puppet/puppet", f.Lang, f.TSLang)
		}
	}
}

func TestEnginesTokenizeAllEngines(t *testing.T) {
	src := "package main\n\nconst answer = 42\nfunc main() { println(\"hi\") }\n"
	lines := strings.Split(strings.TrimSuffix(src, "\n"), "\n")
	f := File{
		Suite:     "inline",
		Path:      "example.go",
		Name:      "example.go",
		Src:       src,
		Lines:     lines,
		FirstLine: lines[0],
	}
	ref, ok := Grid(EngineTreeSitter, &f)
	if !ok {
		t.Fatal("tree-sitter grid unavailable for example.go")
	}
	if len(ref) != len(src) {
		t.Fatalf("grid length = %d, want %d", len(ref), len(src))
	}
	nonPlain := 0
	for _, c := range ref {
		if c != Plain {
			nonPlain++
		}
	}
	if nonPlain == 0 {
		t.Fatal("tree-sitter reference grid is all Plain")
	}
	for e := 0; e < EngineCount; e++ {
		g, ok := Grid(e, &f)
		if !ok {
			t.Errorf("engine %s: no grid for Go snippet", EngineNames[e])
			continue
		}
		if len(g) != len(src) {
			t.Errorf("engine %s: grid length %d, want %d", EngineNames[e], len(g), len(src))
		}
		g2, _ := Grid(e, &f)
		for i := range g {
			if g[i] != g2[i] {
				t.Errorf("engine %s: non-deterministic grid at byte %d", EngineNames[e], i)
				break
			}
		}
		tok, ok := Tokenizer(e, &f)
		if !ok {
			t.Errorf("engine %s: tokenizer unavailable", EngineNames[e])
			continue
		}
		if n := tok(); n != len(lines) {
			t.Errorf("engine %s: tokenizer reported %d lines, want %d", EngineNames[e], n, len(lines))
		}
	}
}

func TestScoreRowGoSample(t *testing.T) {
	fi, err := ReadFile("main", filepath.Join(corpusRoot(), "main", "sample.go"))
	if err != nil {
		t.Fatal(err)
	}
	row, ok := ScoreRow(&fi)
	if !ok {
		t.Fatal("sample.go has no tree-sitter reference")
	}
	if row.NonWS == 0 || row.NonWS > row.Bytes {
		t.Fatalf("nonws = %d, bytes = %d", row.NonWS, row.Bytes)
	}
	if row.Percent[EngineTreeSitter] != 100 {
		t.Errorf("tree-sitter self-agreement = %v, want 100", row.Percent[EngineTreeSitter])
	}
	if !row.Known[EngineCrayon] || row.Percent[EngineCrayon] <= 0 || row.Percent[EngineCrayon] > 100 {
		t.Errorf("unexpected crayon result: known=%v percent=%v", row.Known[EngineCrayon], row.Percent[EngineCrayon])
	}
	if row.Percent[EngineCrayon] < 70 {
		t.Errorf("crayon Go score unexpectedly low: %.1f", row.Percent[EngineCrayon])
	}
}

func TestSummarizeMath(t *testing.T) {
	rows := []AccuracyRow{
		{Suite: "x", NonWS: 10, RefPct: 80, Percent: [EngineCount]float64{80, 60, 40, 100}, Known: [EngineCount]bool{true, true, true, true}},
		{Suite: "x", NonWS: 10, RefPct: 40, Percent: [EngineCount]float64{100, 0, 0, 100}, Known: [EngineCount]bool{true, false, true, true}},
		{Suite: "x", NonWS: 0},
	}
	sum := Summarize("x", rows, 4)
	if sum.Files != 4 || sum.Scored != 2 {
		t.Errorf("Files=%d Scored=%d, want 4, 2", sum.Files, sum.Scored)
	}
	if sum.Avg[EngineCrayon] != 90 || sum.Avg[EngineGlint] != 30 || sum.Avg[EngineChroma] != 20 {
		t.Errorf("averages = %v, want crayon 90 glint 30 chroma 20", sum.Avg)
	}
	if sum.Known[EngineCrayon] != 2 || sum.Known[EngineGlint] != 1 || sum.Known[EngineChroma] != 2 {
		t.Errorf("known = %v, want 2/1/2", sum.Known)
	}
	if sum.KnownPct[EngineGlint] != 50 || sum.KnownPct[EngineCrayon] != 100 {
		t.Errorf("known_pct = %v, want glint 50, crayon 100", sum.KnownPct)
	}
	if sum.HighCovScored != 1 || sum.HighCovAvg[EngineCrayon] != 80 || sum.HighCovAvg[EngineChroma] != 40 {
		t.Errorf("high coverage = %d %v", sum.HighCovScored, sum.HighCovAvg)
	}
}

func TestSpeedMeasurement(t *testing.T) {
	fi, err := ReadFile("main", filepath.Join(corpusRoot(), "main", "sample.go"))
	if err != nil {
		t.Fatal(err)
	}
	rep := RunSpeed([]File{fi}, 1, 5*time.Millisecond)
	if len(rep.Rows) != 1 {
		t.Fatalf("rows = %d", len(rep.Rows))
	}
	row := rep.Rows[0]
	if row.Lines == 0 || row.Bytes == 0 {
		t.Fatalf("empty row: %+v", row)
	}
	for e := 0; e < EngineCount; e++ {
		if !row.Known[e] {
			t.Errorf("engine %s unknown for sample.go", EngineNames[e])
			continue
		}
		if row.NS[e] <= 0 {
			t.Errorf("engine %s: ns/line = %v", EngineNames[e], row.NS[e])
		}
	}
	if row.Alloc[EngineCrayon] != 0 {
		t.Errorf("crayon allocations per line = %v, want 0", row.Alloc[EngineCrayon])
	}
	if rep.GeometricMeanRatio[EngineGlint] <= 0 {
		t.Errorf("glint ratio = %v", rep.GeometricMeanRatio[EngineGlint])
	}
}

func TestUpstreamSuitesLoad(t *testing.T) {
	files, err := LoadUpstream(filepath.Join("..", "..", "testdata", "upstream"), filepath.Join("..", "..", "testdata", "conformance"))
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for i := range files {
		f := &files[i]
		counts[f.Suite]++
		if f.Lang == "" || f.TSLang == "" {
			t.Errorf("%s/%s: missing language mapping", f.Suite, f.Name)
			continue
		}
		if crayon.Lookup(f.Lang) == nil {
			t.Errorf("%s/%s: crayon has no language %q", f.Suite, f.Name, f.Lang)
		}
		if tsEntryFor(f) == nil {
			t.Errorf("%s/%s: gotreesitter has no grammar/query %q", f.Suite, f.Name, f.TSLang)
		}
	}
	if counts["bench"] != 11 {
		t.Errorf("bench suite = %d files, want 11", counts["bench"])
	}
	if counts["conformance"] != 21 {
		t.Errorf("conformance suite = %d files, want 21", counts["conformance"])
	}
	if counts["upstream"] < 200 {
		t.Errorf("upstream suite = %d files, want at least 200", counts["upstream"])
	}
}

func almostEqual(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestCoarseFallback(t *testing.T) {
	want := map[Coarse]Coarse{
		Plain:     Plain,
		Keyword:   Keyword,
		Directive: Directive,
		Type:      Type,
		Function:  Function,
		Builtin:   Function,
		String:    String,
		Number:    Number,
		Comment:   Comment,
		Operator:  Operator,
		Tag:       Tag,
		Attribute: Directive,
		Heading:   Heading,
	}
	if CoarseCount != len(want) {
		t.Fatalf("CoarseCount = %d, want %d", CoarseCount, len(want))
	}
	for c := Coarse(0); int(c) < CoarseCount; c++ {
		w, ok := want[c]
		if !ok {
			t.Fatalf("missing fallback expectation for %d", c)
		}
		if got := c.Fallback(); got != w {
			t.Errorf("%s.Fallback() = %s, want %s", c.CoarseName(), got.CoarseName(), w.CoarseName())
		}
	}
}

func TestSummarizeCoveragePRF(t *testing.T) {
	rows := []AccuracyRow{
		{
			Suite: "x", NonWS: 10, RefPct: 40, RefColoredBytes: 4,
			Percent:         [EngineCount]float64{60, 0, 0, 100},
			PercentCoarse:   [EngineCount]float64{70, 0, 0, 100},
			ColoredPct:      [EngineCount]float64{30, 0, 0, 40},
			MatchedNonPlain: [EngineCount]int{2, 0, 0, 4},
			EngineNonPlain:  [EngineCount]int{3, 0, 0, 4},
			Known:           [EngineCount]bool{true, false, false, true},
		},
		{
			Suite: "x", NonWS: 10, RefPct: 80, RefColoredBytes: 8,
			Percent:         [EngineCount]float64{90, 0, 0, 100},
			PercentCoarse:   [EngineCount]float64{95, 0, 0, 100},
			ColoredPct:      [EngineCount]float64{80, 0, 0, 80},
			MatchedNonPlain: [EngineCount]int{6, 0, 0, 8},
			EngineNonPlain:  [EngineCount]int{8, 0, 0, 8},
			Known:           [EngineCount]bool{true, false, false, true},
		},
		{Suite: "x", NonWS: 0},
	}
	sum := Summarize("x", rows, 3)
	if sum.Scored != 2 || sum.HighCovScored != 1 {
		t.Fatalf("Scored=%d HighCovScored=%d, want 2, 1", sum.Scored, sum.HighCovScored)
	}
	if !almostEqual(sum.RefCoverageMean, 60) {
		t.Errorf("RefCoverageMean = %v, want 60", sum.RefCoverageMean)
	}
	if !almostEqual(sum.CoverageMean[EngineCrayon], 55) || !almostEqual(sum.CoverageMean[EngineTreeSitter], 60) {
		t.Errorf("CoverageMean = %v, want crayon 55 ts 60", sum.CoverageMean)
	}
	if sum.RefColoredBytes != 12 || sum.MatchedNonPlain[EngineCrayon] != 8 || sum.EngineNonPlain[EngineCrayon] != 11 {
		t.Errorf("counts = ref %d matched %d engine %d, want 12/8/11",
			sum.RefColoredBytes, sum.MatchedNonPlain[EngineCrayon], sum.EngineNonPlain[EngineCrayon])
	}
	wantP := 100 * 8.0 / 11.0
	wantR := 100 * 8.0 / 12.0
	wantF := 2 * wantP * wantR / (wantP + wantR)
	if !almostEqual(sum.Precision[EngineCrayon], wantP) {
		t.Errorf("Precision = %v, want %v", sum.Precision[EngineCrayon], wantP)
	}
	if !almostEqual(sum.Recall[EngineCrayon], wantR) {
		t.Errorf("Recall = %v, want %v", sum.Recall[EngineCrayon], wantR)
	}
	if !almostEqual(sum.F1[EngineCrayon], wantF) {
		t.Errorf("F1 = %v, want %v", sum.F1[EngineCrayon], wantF)
	}
	if !almostEqual(sum.Precision[EngineTreeSitter], 100) || !almostEqual(sum.F1[EngineTreeSitter], 100) {
		t.Errorf("tree-sitter P/R/F1 = %v/%v/%v, want 100", sum.Precision[EngineTreeSitter], sum.Recall[EngineTreeSitter], sum.F1[EngineTreeSitter])
	}
	if sum.Precision[EngineGlint] != 0 || sum.Recall[EngineGlint] != 0 || sum.F1[EngineGlint] != 0 {
		t.Errorf("unknown engine P/R/F1 should be 0, got %v/%v/%v",
			sum.Precision[EngineGlint], sum.Recall[EngineGlint], sum.F1[EngineGlint])
	}
	if !almostEqual(sum.AvgCoarse[EngineCrayon], 82.5) {
		t.Errorf("AvgCoarse = %v, want 82.5", sum.AvgCoarse[EngineCrayon])
	}
	if !almostEqual(sum.HighCovAvg[EngineCrayon], 90) || !almostEqual(sum.HighCovAvgCoarse[EngineCrayon], 95) {
		t.Errorf("high-cov avg = %v coarse %v, want 90/95", sum.HighCovAvg[EngineCrayon], sum.HighCovAvgCoarse[EngineCrayon])
	}
}

func TestScoreRowCoverageAndCounts(t *testing.T) {
	fi, err := ReadFile("main", filepath.Join(corpusRoot(), "main", "sample.go"))
	if err != nil {
		t.Fatal(err)
	}
	row, ok := ScoreRow(&fi)
	if !ok {
		t.Fatal("sample.go has no tree-sitter reference")
	}
	if row.RefColoredBytes <= 0 || row.RefColoredBytes > row.NonWS {
		t.Fatalf("RefColoredBytes = %d, NonWS = %d", row.RefColoredBytes, row.NonWS)
	}
	if !almostEqual(row.RefPct, 100*float64(row.RefColoredBytes)/float64(row.NonWS)) {
		t.Errorf("RefPct = %v, does not match ref count %d/%d", row.RefPct, row.RefColoredBytes, row.NonWS)
	}
	ts := EngineTreeSitter
	if row.Percent[ts] != 100 || row.PercentCoarse[ts] != 100 {
		t.Errorf("tree-sitter percent/coarse = %v/%v, want 100", row.Percent[ts], row.PercentCoarse[ts])
	}
	if row.MatchedNonPlain[ts] != row.RefColoredBytes || row.EngineNonPlain[ts] != row.RefColoredBytes {
		t.Errorf("tree-sitter matched/engine nonplain = %d/%d, want ref %d",
			row.MatchedNonPlain[ts], row.EngineNonPlain[ts], row.RefColoredBytes)
	}
	if !almostEqual(row.ColoredPct[ts], row.RefPct) {
		t.Errorf("tree-sitter ColoredPct = %v, want RefPct %v", row.ColoredPct[ts], row.RefPct)
	}
	if !row.Known[EngineCrayon] {
		t.Fatal("crayon should know sample.go")
	}
	for e := 0; e < EngineCount; e++ {
		if !row.Known[e] {
			continue
		}
		if row.ColoredPct[e] < 0 || row.ColoredPct[e] > 100 {
			t.Errorf("%s ColoredPct = %v out of range", EngineNames[e], row.ColoredPct[e])
		}
		if row.EngineNonPlain[e] > row.NonWS {
			t.Errorf("%s EngineNonPlain = %d > NonWS %d", EngineNames[e], row.EngineNonPlain[e], row.NonWS)
		}
		if row.MatchedNonPlain[e] > row.EngineNonPlain[e] || row.MatchedNonPlain[e] > row.RefColoredBytes {
			t.Errorf("%s MatchedNonPlain = %d exceeds engine/ref totals %d/%d",
				EngineNames[e], row.MatchedNonPlain[e], row.EngineNonPlain[e], row.RefColoredBytes)
		}
		if row.Percent[e]+1e-9 < row.PercentCoarse[e] {
			t.Errorf("%s Percent = %v but Coarse = %v; rollup cannot reduce agreement",
				EngineNames[e], row.Percent[e], row.PercentCoarse[e])
		}
	}
	if row.ColoredPct[EngineCrayon] == 0 {
		t.Error("crayon colored coverage on sample.go is 0")
	}
	for i := 1; i < len(row.TopMismatches); i++ {
		a, b := row.TopMismatches[i-1], row.TopMismatches[i]
		if a.Bytes < b.Bytes || (a.Bytes == b.Bytes && a.Start > b.Start) {
			t.Errorf("TopMismatches not sorted: %+v before %+v", a, b)
		}
	}
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"colored_pct"`, `"ref_colored_bytes"`, `"matched_nonplain"`, `"engine_nonplain"`, `"percent_coarse"`} {
		if !strings.Contains(string(b), key) {
			t.Errorf("row JSON missing %s", key)
		}
	}
}

func TestRunAccuracyConfusionAndMismatchSpans(t *testing.T) {
	fi, err := ReadFile("main", filepath.Join(corpusRoot(), "main", "sample.go"))
	if err != nil {
		t.Fatal(err)
	}
	rep := RunAccuracy([]File{fi})
	if len(rep.Rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rep.Rows))
	}
	if len(rep.Confusion) == 0 {
		t.Fatal("confusion report is empty")
	}
	for i := 1; i < len(rep.Confusion); i++ {
		if rep.Confusion[i-1].Bytes < rep.Confusion[i].Bytes {
			t.Fatalf("confusion not sorted descending at %d: %+v then %+v", i, rep.Confusion[i-1], rep.Confusion[i])
		}
	}

	// Independently rebuild the expected confusion bytes from the coarse grids.
	ref, ok := treeSitterGrid(&fi)
	if !ok {
		t.Fatal("no tree-sitter grid")
	}
	grids := [EngineCount][]Coarse{}
	known := [EngineCount]bool{}
	for e := 0; e < EngineCount; e++ {
		grids[e], known[e] = Grid(e, &fi)
	}
	type key struct {
		engine int
		ref    string
		got    string
	}
	want := map[key]int{}
	for i := 0; i < len(fi.Src); i++ {
		if isWS(fi.Src[i]) {
			continue
		}
		r := ref[i]
		for e := 0; e < EngineTreeSitter; e++ {
			if !known[e] {
				continue
			}
			g := grids[e][i]
			if g != r {
				want[key{e, r.CoarseName(), g.CoarseName()}]++
			}
		}
	}
	got := map[key]int{}
	for _, c := range rep.Confusion {
		if c.Engine == EngineTreeSitter {
			t.Errorf("tree-sitter should have no confusion cells: %+v", c)
		}
		if c.Ref == "" || c.Got == "" || c.Ref == c.Got || c.Bytes <= 0 {
			t.Errorf("invalid confusion cell: %+v", c)
		}
		got[key{c.Engine, c.Ref, c.Got}] = c.Bytes
	}
	if len(got) != len(want) {
		t.Errorf("confusion cells = %d, want %d", len(got), len(want))
	}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("confusion cell %+v = %d, want %d", k, got[k], n)
		}
	}

	row := rep.Rows[0]
	if len(row.TopMismatches) > topMismatchLimit {
		t.Fatalf("TopMismatches = %d, want <= %d", len(row.TopMismatches), topMismatchLimit)
	}
	crayonGrid, crayonKnown := Grid(EngineCrayon, &fi)
	if !crayonKnown {
		t.Fatal("crayon grid unavailable")
	}
	for _, span := range row.TopMismatches {
		if span.Start < 0 || span.End > len(fi.Src) || span.End <= span.Start {
			t.Errorf("invalid span bounds: %+v (src len %d)", span, len(fi.Src))
			continue
		}
		if span.Bytes != span.End-span.Start {
			t.Errorf("span bytes = %d, want %d (%+v)", span.Bytes, span.End-span.Start, span)
		}
		if span.Ref == span.Got {
			t.Errorf("span ref and got are equal: %+v", span)
		}
		for j := span.Start; j < span.End; j++ {
			if isWS(fi.Src[j]) {
				t.Errorf("span %+v includes whitespace at byte %d", span, j)
				break
			}
			if ref[j].CoarseName() != span.Ref || crayonGrid[j].CoarseName() != span.Got {
				t.Errorf("span %+v does not match grids at byte %d: ref=%s got=%s",
					span, j, ref[j].CoarseName(), crayonGrid[j].CoarseName())
				break
			}
		}
	}
}

func TestScoreRowWhitespaceOnly(t *testing.T) {
	f := File{Suite: "inline", Path: "blank.go", Name: "blank.go", Src: "  \n\t", Lines: []string{"  ", "\t"}, FirstLine: "  "}
	if _, ok := ScoreRow(&f); ok {
		t.Fatal("whitespace-only file should not be scored")
	}
}
