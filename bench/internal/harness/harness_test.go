package harness

import (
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
