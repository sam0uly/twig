package crayon

import (
	"os"
	"strings"
	"testing"
)

// loadFile returns a fixture split into lines.
func loadFile(tb testing.TB, path string) []string {
	tb.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("%s: %v", path, err)
	}
	return strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
}

// BenchmarkLine measures single-line Go tokenization throughput.
func BenchmarkLine(b *testing.B) {
	lang := goLang
	src := "func handler(w http.ResponseWriter, r *http.Request) error {"
	buf := make([]Span, 0, 64)
	b.ResetTimer()
	b.ReportAllocs()
	for b.Loop() {
		buf, _ = lang.line(buf[:0], src, 0)
	}
	_ = buf
}

// BenchmarkViewport measures multi-line Go scanning with carried state across
// a fixture file.
func BenchmarkViewport(b *testing.B) {
	lang := goLang
	lines := loadFile(b, "testdata/sample.go")
	buf := make([]Span, 0, 64)
	b.ResetTimer()
	b.ReportAllocs()
	for b.Loop() {
		var st scanState
		for _, line := range lines {
			buf, st = lang.line(buf[:0], line, st)
		}
	}
}

// BenchmarkIndex measures building a single-document Index across 20,000 Go
// lines.
func BenchmarkIndex(b *testing.B) {
	lang := goLang
	lines := loadFile(b, "testdata/sample.go")
	const rows = 20_000
	b.ResetTimer()
	b.ReportAllocs()
	for b.Loop() {
		bld := NewIndexBuilder(lang)
		for i := range rows {
			line := lines[i%len(lines)]
			bld.Add(line, i+1)
		}
		_ = bld.Build()
	}
}

// BenchmarkDetect measures file-path language detection.
func BenchmarkDetect(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if Detect("internal/syntax/syntax.go", "") == nil {
			b.Fatal("no language")
		}
	}
}
