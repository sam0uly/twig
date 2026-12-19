package crayon

import "testing"

// spansOf renders an index line as classes and text for comparison.
func spansOf(run []Token, src string) []tok {
	out := make([]tok, 0, len(run))
	for _, w := range run {
		start, end, class := w.Unpack()
		out = append(out, tok{class, src[start:end]})
	}
	return out
}

func TestUnpackToken(t *testing.T) {
	cases := []Span{
		{0, 1, Keyword},
		{3, 9, String},
		{0, 8192, Comment},
		{16382, 16383, Punct},
		{10000, 16383, Escape},
		{0, 8192, Directive},
		{5, 10, Builtin},
	}
	for _, s := range cases {
		w, ok := s.Pack()
		if !ok {
			t.Fatalf("%v did not pack", s)
		}
		start, end, class := w.Unpack()
		if start != s.Start || end != s.End || class != s.Class {
			t.Fatalf("unpacked %v, want %v", Span{start, end, class}, s)
		}
	}
	if _, ok := (Span{0, 8193, String}).Pack(); ok {
		t.Fatal("a span past the length limit packed")
	}
	if _, ok := (Span{16384, 16385, String}).Pack(); ok {
		t.Fatal("a span past the offset limit packed")
	}
	if _, ok := (Span{4, 4, String}).Pack(); ok {
		t.Fatal("an empty span packed")
	}
}

// TestIndexMatchesLines checks that Index tokens match sequential
// line-by-line scanning.
func TestIndexMatchesLines(t *testing.T) {
	lines := loadFile(t, "testdata/sample.go")
	b := NewIndexBuilder(goLang)
	var st scanState
	var buf []Span
	for i, line := range lines {
		buf, st = goLang.line(buf[:0], line, st)
		b.Add(line, i+1)
		if want, got := buf, spansOf(b.Build().Line(i+1), line); !equalTokens(got, tokens(line, want)) {
			t.Fatalf("line %d: index %v, direct %v", i+1, got, tokens(line, want))
		}
	}
}

// TestIndexMissingLine checks that looking up an unindexed line returns nil.
func TestIndexMissingLine(t *testing.T) {
	b := NewIndexBuilder(goLang)
	b.Add("x := 1", 1)
	idx := b.Build()
	if got := idx.Line(9); got != nil {
		t.Fatalf("line 9 = %v, want nil", got)
	}
	if n := idx.Bytes(); n <= 0 {
		t.Fatalf("Bytes() = %d", n)
	}
	if idx.Language() != goLang {
		t.Fatal("wrong language")
	}
	var nilIdx *Index
	if nilIdx.Line(1) != nil || nilIdx.Bytes() != 0 || nilIdx.Language() != nil {
		t.Fatal("a nil index must be harmless")
	}
	if NewIndexBuilder(nil) != nil {
		t.Fatal("a nil language must yield a nil builder")
	}
}

func TestIndexSlabsReanchoringAndClear(t *testing.T) {
	// 1. Overwriting a recorded line with an empty line clears its slot.
	b := NewIndexBuilder(goLang)
	b.Add("x := 1", 10)
	b.Add("", 10)
	if got := b.Build().Line(10); got != nil {
		t.Fatalf("cleared line 10 = %v, want nil", got)
	}

	// 2. Out-of-order line < base re-anchoring across geometric page boundaries.
	b = NewIndexBuilder(goLang)
	b.Add("v600 := 600", 600)
	b.Add("v1000 := 1000", 1000)
	b.Add("v10 := 10", 10)
	b.Add("v1 := 1", 1)
	idx := b.Build()
	for _, tc := range []struct {
		ln  int
		src string
		num string
	}{
		{1, "v1 := 1", "1"},
		{10, "v10 := 10", "10"},
		{600, "v600 := 600", "600"},
		{1000, "v1000 := 1000", "1000"},
	} {
		got := spansOf(idx.Line(tc.ln), tc.src)
		if len(got) != 2 || got[1] != (tok{Number, tc.num}) {
			t.Fatalf("re-anchored line %d = %v", tc.ln, got)
		}
	}
	if idx.Line(500) != nil || idx.Line(999) != nil {
		t.Fatal("unrecorded lines must return nil after re-anchoring")
	}

	// 3. Multi-slab crossing (> 65,536 packed tokens across multiple slabs).
	line := "func handler(w http.ResponseWriter, r *http.Request) error {"
	wantSpans, _ := goLang.line(nil, line, 0)
	want := tokens(line, wantSpans)
	const totalLines = 16000
	b = NewIndexBuilder(goLang)
	for i := 1; i <= totalLines; i++ {
		b.Add(line, i)
	}
	idx = b.Build()
	for _, ln := range []int{1, 255, 256, 257, 511, 512, 513, 4096, 8192, 12000, totalLines} {
		if got := spansOf(idx.Line(ln), line); !equalTokens(got, want) {
			t.Fatalf("slab line %d = %v, want %v", ln, got, want)
		}
	}
}

func TestDetectEdgeCasesAndZeroAlloc(t *testing.T) {
	cases := []struct {
		path string
		line string
		want *Language
	}{
		{"deploy/Dockerfile/", "", dockerfileLang},
		{"src/main.go/", "", goLang},
		{"a/b/FOO.BAR.GO", "", goLang},
		{"a.go/notes", "", nil},
		{"a/b/.env.staging", "", shellLang},
		{"Makefile.local", "", makefileLang},
		{"/", "", nil},
		{".", "", nil},
		{"script", "#!/usr/bin/env Rscript", rLang},
		{"script", "#!/usr/bin/env python3", pythonLang},
	}
	for _, c := range cases {
		if got := Detect(c.path, c.line); got != c.want {
			t.Errorf("Detect(%q, %q) = %v, want %v", c.path, c.line, name(got), name(c.want))
		}
	}
	for _, tc := range []struct {
		path string
		line string
	}{
		{"internal/syntax/syntax.go", ""},
		{"conf.TOML", ""},
		{"deploy/Dockerfile", ""},
		{"script", "#!/usr/bin/env python3"},
	} {
		if n := testing.AllocsPerRun(100, func() {
			if Detect(tc.path, tc.line) == nil {
				t.Fatal("nil lang")
			}
		}); n != 0 {
			t.Fatalf("Detect(%q, %q) allocated %v times, want 0", tc.path, tc.line, n)
		}
	}
}
