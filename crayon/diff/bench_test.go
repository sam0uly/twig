package diff_test

import (
	"path/filepath"
	"testing"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/diff"
)

func BenchmarkDiffIndex(b *testing.B) {
	goLang := crayon.Lookup("go")
	goLines := loadFixtureLines(b, filepath.Join("..", "testdata", "sample.go"))

	b.Run("ContextOnly_20k", func(b *testing.B) {
		const rows = 20_000
		totalBytes := 0
		for i := range rows {
			totalBytes += len(goLines[i%len(goLines)]) + 1
		}
		b.SetBytes(int64(totalBytes))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			bld := diff.NewBuilder(goLang)
			for i := range rows {
				bld.Context(goLines[i%len(goLines)], i+1, i+1)
			}
			_ = bld.Build()
		}
		b.ReportMetric(float64(rows*b.N)/b.Elapsed().Seconds(), "lines/s")
	})

	b.Run("RealisticDiff_20k_10pctEdits", func(b *testing.B) {
		const rows = 20_000
		totalBytes := 0
		for i := range rows {
			totalBytes += len(goLines[i%len(goLines)]) + 1
		}
		b.SetBytes(int64(totalBytes))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			bld := diff.NewBuilder(goLang)
			oldLn, newLn := 1, 1
			for i := range rows {
				ln := goLines[i%len(goLines)]
				switch i % 20 {
				case 0:
					bld.Old(ln, oldLn)
					oldLn++
				case 1:
					bld.New(ln, newLn)
					newLn++
				default:
					bld.Context(ln, oldLn, newLn)
					oldLn++
					newLn++
				}
			}
			_ = bld.Build()
		}
		b.ReportMetric(float64(rows*b.N)/b.Elapsed().Seconds(), "lines/s")
	})

	b.Run("AddedFile_20k_NewBuilderCap", func(b *testing.B) {
		const rows = 20_000
		totalBytes := 0
		for i := range rows {
			totalBytes += len(goLines[i%len(goLines)]) + 1
		}
		b.SetBytes(int64(totalBytes))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			bld := diff.NewBuilderCap(goLang, rows)
			for i := range rows {
				bld.New(goLines[i%len(goLines)], i+1)
			}
			_ = bld.Build()
		}
		b.ReportMetric(float64(rows*b.N)/b.Elapsed().Seconds(), "lines/s")
	})
}
