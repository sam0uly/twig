package crayon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Syntax highlighting benchmarks modeled after syntect, vscode-textmate, and
// Tree-sitter workloads.
//
// Each benchmark reports byte throughput (MB/s via b.SetBytes), line throughput
// (lines/s via b.ReportMetric), bytes/op, and allocs/op.

// buildSyntheticCorpus repeats template lines until the total byte count
// reaches at least targetBytes.
func buildSyntheticCorpus(template []string, targetBytes int) ([]string, int) {
	lines := make([]string, 0, targetBytes/40)
	total := 0
	for total < targetBytes {
		for _, ln := range template {
			lines = append(lines, ln)
			total += len(ln) + 1
			if total >= targetBytes {
				break
			}
		}
	}
	return lines, total
}

func sumLineBytes(lines []string) int {
	n := 0
	for _, ln := range lines {
		n += len(ln) + 1
	}
	return n
}

// BenchmarkIndustrialRealCodebase measures zero-allocation line-by-line lexer
// throughput across real and synthetic workloads:
//
//   - Go_SyntaxEngine_RealFile: crayon's own lexer.go
//   - TypeScript_CheckerScale_1MB: ~1.18 MB TypeScript generics/TSX/templates
//   - JavaScript_JQueryScale_300KB: ~300 KB JavaScript closures/regex/comments
//   - Polyglot_AllFixtures: every fixture under testdata/ scanned with state
func BenchmarkIndustrialRealCodebase(b *testing.B) {
	b.Run("Go_SyntaxEngine_RealFile", func(b *testing.B) {
		lines := loadFile(b, "lexer.go")
		totalBytes := sumLineBytes(lines)
		buf := make([]Span, 0, 128)
		b.SetBytes(int64(totalBytes))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			var st scanState
			for _, ln := range lines {
				buf, st = goLang.line(buf[:0], ln, st)
			}
		}
		b.ReportMetric(float64(len(lines)*b.N)/b.Elapsed().Seconds(), "lines/s")
	})

	b.Run("TypeScript_CheckerScale_1MB", func(b *testing.B) {
		tpl := []string{
			`/** Resolves conditional and mapped types across compiler nodes. */`,
			`export type ResolveType<T extends { kind: number; flags?: readonly string[] }> = T extends Promise<infer U> ? U : T;`,
			`interface CheckerState<K extends string = "default"> {`,
			`    readonly cache: Map<K, Node | undefined>;`,
			`    diagnostics: Array<{ code: number; message: string; span?: [number, number] }>;`,
			`}`,
			`export function checkExpression<const T extends Node>(node: T, state: CheckerState): TypeResult {`,
			`    const pattern = /^([a-zA-Z_$][\w$-]*)(?:<([^>]+)>)?$/gu;`,
			`    const label = ` + "`node#${node.id}: ${/* inline } */ state.cache.get(node.name) ?? \"unknown\"}`" + `;`,
			`    const ok = node.flags !== 0 && (node.kind === 42 ? !node.escaped : node.value > 0x10_ff);`,
			`    if (!ok || pattern.test(label)) {`,
			`        return { kind: "error", detail: label, retry: false };`,
			`    }`,
			`    return state.cache.get(node.name) ?? { kind: "ok", value: node.id * 1.5e2 };`,
			`}`,
		}
		lines, totalBytes := buildSyntheticCorpus(tpl, 1_180_000)
		buf := make([]Span, 0, 128)
		b.SetBytes(int64(totalBytes))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			var st scanState
			for _, ln := range lines {
				buf, st = typescriptLang.line(buf[:0], ln, st)
			}
		}
		b.ReportMetric(float64(len(lines)*b.N)/b.Elapsed().Seconds(), "lines/s")
	})

	b.Run("JavaScript_JQueryScale_300KB", func(b *testing.B) {
		tpl := []string{
			`/*! jQuery-style DOM & selector engine workload */`,
			`function matchSelector(elem, expr, seed) {`,
			`    var rquickExpr = /^(?:\s*(<[\w\W]+>)[^>]*|#([\w-]+))$/,`,
			`        rmsPrefix = /^-ms-/,`,
			`        rdashAlpha = /-([a-z])/g;`,
			`    if (typeof expr === "string" && expr[0] === "<" && expr[expr.length - 1] === ">") {`,
			`        return parseHTML(expr, elem && elem.ownerDocument || document, true);`,
			`    }`,
			`    var m = rquickExpr.exec(expr);`,
			`    for (var i = 0, len = seed ? seed.length : 0; i < len; i++) {`,
			`        if (seed[i] && seed[i].nodeType === 1 && !/^(?:input|select|textarea)$/i.test(seed[i].nodeName)) {`,
			`            elem.setAttribute("data-matched", "yes\n\t" + (i + 1));`,
			`        }`,
			`    }`,
			`    return m ? m[1] || m[2] : null;`,
			`}`,
		}
		lines, totalBytes := buildSyntheticCorpus(tpl, 300_000)
		buf := make([]Span, 0, 128)
		b.SetBytes(int64(totalBytes))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			var st scanState
			for _, ln := range lines {
				buf, st = javascriptLang.line(buf[:0], ln, st)
			}
		}
		b.ReportMetric(float64(len(lines)*b.N)/b.Elapsed().Seconds(), "lines/s")
	})

	b.Run("Polyglot_AllFixtures", func(b *testing.B) {
		type fixture struct {
			lang  *Language
			lines []string
		}
		entries, err := filepath.Glob("testdata/*")
		if err != nil || len(entries) == 0 {
			b.Fatal("no testdata fixtures")
		}
		var corpus []fixture
		totalBytes, totalLines := 0, 0
		for _, p := range entries {
			info, err := os.Stat(p)
			if err != nil || info.IsDir() {
				continue
			}
			lang := Detect(p, "")
			if lang == nil {
				continue
			}
			lines := loadFile(b, p)
			corpus = append(corpus, fixture{lang: lang, lines: lines})
			totalBytes += sumLineBytes(lines)
			totalLines += len(lines)
		}
		buf := make([]Span, 0, 128)
		b.SetBytes(int64(totalBytes))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			for _, fx := range corpus {
				var st scanState
				for _, ln := range fx.lines {
					buf, st = fx.lang.line(buf[:0], ln, st)
				}
			}
		}
		b.ReportMetric(float64(totalLines*b.N)/b.Elapsed().Seconds(), "lines/s")
	})
}

// BenchmarkIndustrialIndexWorkloads measures IndexBuilder and Index
// construction across context, mixed-edit, and embedded-script diff profiles.
func BenchmarkIndustrialIndexWorkloads(b *testing.B) {
	goLines := loadFile(b, "testdata/sample.go")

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
			bld := NewIndexBuilder(goLang)
			for i := range rows {
				bld.Add(goLines[i%len(goLines)], i+1)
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
			bld := NewIndexBuilderCap(goLang, rows)
			for i := range rows {
				bld.Add(goLines[i%len(goLines)], i+1)
			}
			_ = bld.Build()
		}
		b.ReportMetric(float64(rows*b.N)/b.Elapsed().Seconds(), "lines/s")
	})

	b.Run("EmbeddedHTML_TS_CSS_10k", func(b *testing.B) {
		tpl := []string{
			`<section class="card" data-id="42">`,
			`  <h2>Hello &amp; Welcome!</h2>`,
			`  <script lang="ts">`,
			`    const render = (items: string[]) => items.map(x => ` + "`<li>${x}</li>`" + `);`,
			`    export const total = render(["a", "b"]).length;`,
			`  </script>`,
			`  <style>`,
			`    .card { color: var(--fg); background: url(https://example.com/bg.png); padding: 12px; }`,
			`  </style>`,
			`</section>`,
		}
		const rows = 10_000
		totalBytes := 0
		for i := range rows {
			totalBytes += len(tpl[i%len(tpl)]) + 1
		}
		b.SetBytes(int64(totalBytes))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			bld := NewIndexBuilderCap(htmlLang, rows)
			for i := range rows {
				bld.Add(tpl[i%len(tpl)], i+1)
			}
			_ = bld.Build()
		}
		b.ReportMetric(float64(rows*b.N)/b.Elapsed().Seconds(), "lines/s")
	})
}

// BenchmarkIndustrialPathologicalReDoS tests adversarial inputs (minified code,
// repeated quotes, long comment chains, and nested brackets) to verify linear
// runtime without regex backtracking.
func BenchmarkIndustrialPathologicalReDoS(b *testing.B) {
	b.Run("MinifiedBundle_100KB_SingleLine", func(b *testing.B) {
		chunk := `function e(t,n){return t&&n?t.map((r=>({id:r.id,ok:!0,re:/[a-z0-9_-]+/gi,msg:"hello\\n"+r.v}))):null;}`
		line := strings.Repeat(chunk, 100_000/len(chunk))
		buf := make([]Span, 0, 8192)
		b.SetBytes(int64(len(line)))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			buf, _ = javascriptLang.line(buf[:0], line, 0)
		}
	})

	b.Run("DeepGenericNesting_4KB", func(b *testing.B) {
		line := "type Deep = " + strings.Repeat("Map<string, ", 250) + "number" + strings.Repeat(">", 250) + ";"
		buf := make([]Span, 0, 2048)
		b.SetBytes(int64(len(line)))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			buf, _ = typescriptJSX.line(buf[:0], line, 0)
		}
	})

	b.Run("ChainedOperators_10KB", func(b *testing.B) {
		line := strings.Repeat("a+=b<<=c?!d:e&&f||g==h/*c*/", 370)
		buf := make([]Span, 0, 4096)
		b.SetBytes(int64(len(line)))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			buf, _ = javascriptLang.line(buf[:0], line, 0)
		}
	})

	b.Run("UnterminatedTemplateStorm_10KB", func(b *testing.B) {
		line := "const s = `" + strings.Repeat(`hello ${a + "x\"y"} \n %s `, 400)
		buf := make([]Span, 0, 4096)
		b.SetBytes(int64(len(line)))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			buf, _ = javascriptLang.line(buf[:0], line, 0)
		}
	})
}

// BenchmarkIndustrialDetectMatrix benchmarks realistic mixed-repository file
// detection across extensions, case-insensitive filenames, Windows paths, and
// shebangs.
func BenchmarkIndustrialDetectMatrix(b *testing.B) {
	cases := []struct {
		path  string
		first string
	}{
		{"internal/syntax/syntax.go", ""},
		{"web/src/components/Table.tsx", ""},
		{"crates/core/src/lib.rs", ""},
		{"deploy/Dockerfile.prod", ""},
		{"DOCKERFILE", ""},
		{"build/CMakeLists.txt", ""},
		{`src\Makefile`, ""},
		{".env.local", ""},
		{"config/settings.TOML", ""},
		{"templates/index.html.heex", ""},
		{"scripts/deploy", "#!/usr/bin/env python3"},
		{"scripts/release", "#!/usr/bin/env -S PYTHONPATH=src ruby"},
		{"docs/README.mdx", ""},
		{"sql/001_init.sql", ""},
		{".editorconfig", ""},
		{"notes/todo.txt", ""},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		for _, tc := range cases {
			_ = Detect(tc.path, tc.first)
		}
	}
	b.ReportMetric(float64(len(cases)*b.N)/b.Elapsed().Seconds(), "files/s")
}

// BenchmarkUpstreamVSCodeTextMate runs the upstream vscode-textmate benchmark
// files when present under testdata/upstream/bench.
func BenchmarkUpstreamVSCodeTextMate(b *testing.B) {
	cases := []struct {
		name string
		file string
		lang *Language
	}{
		{"jQuery_v2.0.3", "vscode_large.js.txt", javascriptLang},
		{"Bootstrap_CSS_v3.1.1", "vscode_bootstrap.css.txt", cssLang},
		{"vscode_d_ts", "vscode_vscode.d.ts.txt", typescriptLang},
		{"JavaScript_tmLanguage_json", "vscode_JavaScript.tmLanguage.json.txt", jsonLang},
		{"Bootstrap_CSS_minified", "vscode_bootstrap.min.css.txt", cssLang},
		{"jQuery_v2.0.3_minified", "vscode_large.min.js.txt", javascriptLang},
		{"Bootstrap_multibyte_minified", "vscode_main.08642f99.css.txt", cssLang},
		{"Simple_minified_js", "vscode_minified.js.txt", javascriptLang},
	}
	dir := filepath.Join("testdata", "upstream", "bench")
	for _, tc := range cases {
		path := filepath.Join(dir, tc.file)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		b.Run(tc.name, func(b *testing.B) {
			lines := loadFile(b, path)
			totalBytes := sumLineBytes(lines)
			buf := make([]Span, 0, 256)
			b.SetBytes(int64(totalBytes))
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				var st scanState
				for _, ln := range lines {
					buf, st = tc.lang.line(buf[:0], ln, st)
				}
			}
			b.ReportMetric(float64(len(lines)*b.N)/b.Elapsed().Seconds(), "lines/s")
		})
	}
}

// BenchmarkUpstreamSyntect runs the upstream syntect benchmark fixtures when
// present under testdata/upstream/bench.
func BenchmarkUpstreamSyntect(b *testing.B) {
	cases := []struct {
		name string
		file string
		lang *Language
	}{
		{"parser_rs_243KB", "syntect_parser.rs", rustLang},
		{"jquery_js_248KB", "syntect_jquery.js", javascriptLang},
		{"highlight_test_erb", "syntect_highlight_test.erb", erbLang},
	}
	dir := filepath.Join("testdata", "upstream", "bench")
	for _, tc := range cases {
		path := filepath.Join(dir, tc.file)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		b.Run(tc.name, func(b *testing.B) {
			lines := loadFile(b, path)
			totalBytes := sumLineBytes(lines)
			b.SetBytes(int64(totalBytes))
			b.ReportAllocs()
			b.ResetTimer()
			if len(tc.lang.embed) > 0 {
				for b.Loop() {
					bld := NewIndexBuilderCap(tc.lang, len(lines))
					for i, ln := range lines {
						bld.Add(ln, i+1)
					}
					_ = bld.Build()
				}
			} else {
				buf := make([]Span, 0, 256)
				for b.Loop() {
					var st scanState
					for _, ln := range lines {
						buf, st = tc.lang.line(buf[:0], ln, st)
					}
				}
			}
			b.ReportMetric(float64(len(lines)*b.N)/b.Elapsed().Seconds(), "lines/s")
		})
	}
}
