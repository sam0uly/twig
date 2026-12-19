package crayon

import (
	"os"
	"strings"
	"testing"
)

func loadPhaseLines(tb testing.TB, path string) []string {
	tb.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		tb.Fatal(err)
	}
	return strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
}

func BenchmarkPhase4(b *testing.B) {
	cases := []struct {
		name string
		lang *Language
		path string
	}{
		{"go", goLang, "testdata/sample.go"},
		{"c", cLang, "testdata/sample.c"},
		{"cpp", cppLang, "testdata/sample.cpp"},
		{"java", javaLang, "testdata/sample.java"},
		{"html", htmlLang, "testdata/sample.html"},
		{"css", cssLang, "testdata/sample.css"},
		{"js", javascriptLang, "testdata/sample.js"},
		{"ts", typescriptLang, "testdata/sample.ts"},
		{"python", pythonLang, "testdata/sample.py"},
		{"rust", rustLang, "testdata/sample.rs"},
		{"json", jsonLang, "testdata/sample.json"},
		{"yaml", yamlLang, "testdata/sample.yaml"},
		{"md", markdownLang, "testdata/sample.md"},
		{"sh", shellLang, "testdata/sample.sh"},
	}
	for _, tc := range cases {
		lines := loadPhaseLines(b, tc.path)
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			buf := make([]Span, 0, 64)
			totalBytes := 0
			for _, l := range lines {
				totalBytes += len(l) + 1
			}
			b.SetBytes(int64(totalBytes))
			b.ResetTimer()
			for b.Loop() {
				s := NewScanner(tc.lang)
				for _, line := range lines {
					buf = s.ScanLine(buf[:0], line)
				}
			}
			_ = buf
		})
	}
}
