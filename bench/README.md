# crayon benchmarks

A self-contained benchmark module comparing **crayon**, **glint**, **chroma**, and **tree-sitter** (both the [gotreesitter](https://github.com/odvcencio/gotreesitter) Go port and its bundled upstream grammars and highlight queries) on the same corpus, through each project's own public API.

This directory is its own Go module (`samouly.fun/twig/bench`) with a `replace samouly.fun/twig => ../` directive. It imports only `samouly.fun/twig/crayon` from this repository, never internal packages, and never modifies any other file. It is meant to live on the `bench/crayon` branch so the rest of the repository can change without merge conflicts.

## Run

Requirements: Go 1.27.3 or newer (matching `go.mod`) and network access only for the first module download.

```sh
./run.sh            # test, then speed, accuracy, and footprint; writes results/*.json
./run.sh test       # go vet + go test
./run.sh speed      # per-line speed and allocations
./run.sh accuracy   # token agreement against tree-sitter highlight queries
./run.sh footprint  # stripped binary size and retained heap
./run.sh chart      # render results/*.json to results/crayon_benchmark.png
./run.sh all --png  # run all and render the PNG at the end
./run.sh sync-upstream        # verify the pinned upstream corpus hashes
./run.sh sync-upstream -sync  # restore missing/changed upstream fixtures from the manifest
./run.sh help
```

Every subcommand passes extra flags to the runner, for example:

```sh
./run.sh speed -runs 10 -speed-dir ~/src/some-go-project
./run.sh speed -speed-set upstream
./run.sh accuracy -accuracy-set upstream
./run.sh accuracy -accuracy-set main -json results/accuracy.json
./run.sh speed -speed-set all -runs 6 -target 200ms
./run.sh chart --out my.png --bench results/bench.json --footprint results/footprint.json
```

Flags:

| Flag | Default | Meaning |
|---|---|---|
| `-mode` | `all` | `speed`, `accuracy`, `all`, `footprint`, `heap` |
| `-corpus` | `testdata/corpus` | Corpus root with `main/`, `longtail/`, and `overrides.json` |
| `-speed-set` | `main` | `main` (15 files), `longtail` (129 files), `conformance`, `bench`, `upstream`, or `all` (everything except the upstream highlight-test tree) |
| `-speed-dir` | empty | Any directory of files for speed runs; overrides `-speed-set` |
| `-accuracy-set` | `all` | `all`, `main`, `longtail`, `conformance`, `bench`, or `upstream` |
| `-upstream` | `testdata/upstream` | Pinned upstream corpus root (manifest, licenses, bench, treesitter, nvim_treesitter, sublime) |
| `-conformance` | `testdata/conformance` | Multi-feature conformance fixtures |
| `-runs` | `6` | Number of median samples per file for speed |
| `-target` | `120ms` | Target duration of one median sample |
| `-json` | empty | Write a JSON report containing all rows and metadata |

The JSON report records Go version, `GOMAXPROCS`, corpus file counts, module versions from `debug.ReadBuildInfo`, timestamps, and every per-file row so any table can be recomputed.

## What is measured

### Speed

For each file in the speed set:

1. One warm-up tokenization so lazy tables are initialized.
2. `testing.AllocsPerRun(10, ...)` divided by the file's line count gives heap allocations per line.
3. `MeasureMedian` calibrates a batch size so one sample runs for about `-target`, takes `-runs` samples (default 6), and reports the median nanoseconds per line.

`runtime.GOMAXPROCS(1)` is set before measuring. All engines receive the same text with CRLF normalized and one trailing newline removed. Line-incremental tokenizers (crayon, glint) reset state per file and scan line by line. Whole-file tokenizers (chroma, tree-sitter) tokenize the whole file; their time is divided by the file's line count, and chroma receives the text plus a trailing newline.

Unsupported languages report `n/a` and are excluded from the geometric mean. `geomean_crayon_over_engine` is the geometric mean of `engine ns/line / crayon ns/line` over files known to both engines; values above 1 mean crayon is faster.

### Accuracy

Token classes are compared with a fixed 13-value coarse vocabulary defined in `internal/harness/coarse.go`:

```
Plain, Keyword, Directive, Type, Function, Builtin, String, Number,
Comment, Operator, Tag, Attribute, Heading
```

For each file:

1. Build a per-byte coarse class grid for the reference: gotreesitter `Highlight` ranges mapped through `FromTreeSitterCapture` (`internal/harness/coarse_map.go`, documented there in full).
2. Build the same grid for crayon, glint, and chroma from their public tokenization APIs using `FromCrayon`, `FromGlint`, and `FromChroma`.
3. Compare every non-whitespace byte (`' '`, `'\t'`, `'\n'`, `'\r'` skipped on both sides). Score = `100 * matches / nonWhitespaceBytes`.

Derived per-byte metrics recorded on every row (all denominators are non-whitespace bytes unless noted):

- `percent` is full per-byte agreement, including agreement on Plain bytes.
- `percent_coarse` is full agreement after applying `Coarse.Fallback()`. The 13 coarse classes in `coarse.go` are already a fixed rollup of each engine's vocabulary (see `coarse_map.go`); `Fallback()` performs the documented coarse rollup for `percent_coarse` / `avg_coarse` by folding `Attribute` into `Directive` and `Builtin` into `Function`. All other coarse classes, including `Plain`, are unchanged.
- `ref_colored_bytes` and `ref_nonplain_pct` measure reference query coverage: bytes the tree-sitter query colors (non-Plain) and their percentage of non-whitespace bytes.
- `colored_pct` is engine colored-byte coverage: `100 * engine non-Plain bytes / non-whitespace bytes` for each engine. It is 0 when the engine does not know the language. Engine coverage measures how much of the file the engine colors, regardless of whether the class matches; it is distinct from reference query coverage, which measures the oracle.
- `matched_nonplain` is the colored-byte true-positive count: bytes where the reference is non-Plain and the engine's class equals the reference's class. `engine_nonplain` counts all engine non-Plain bytes. Thus `engine_nonplain - matched_nonplain` is false-positive colored bytes and `ref_colored_bytes - matched_nonplain` is false-negative reference colored bytes.
- Per suite and engine, the summary adds mean engine colored coverage (`colored_coverage_avg`), mean reference coverage (`ref_coverage_avg`), and micro-averaged colored-byte precision (`100 * matched_nonplain / engine_nonplain`), recall (`100 * matched_nonplain / ref_colored_bytes`), and F1 (`2PR/(P+R)`). A zero denominator yields 0. Coverage means average per-row `colored_pct` over scored rows, with unknown-language rows contributing 0 like `avg`; precision/recall/F1 sum counts over scored rows. `avg_coarse` and `high_coverage_avg_coarse` hold the fallback-rollup averages.
- `confusion` aggregates mismatched non-whitespace bytes across all scored rows by engine and coarse class pair (`engine`, `ref`, `got`, `bytes`), sorted descending by bytes. It covers both Plain/non-Plain and colored/colored disagreements for crayon, glint, and chroma against the reference. Per row, `top_mismatches` stores up to three longest contiguous crayon-vs-reference mismatch runs with byte offsets (`start` inclusive, `end` exclusive), byte length, and the coarse reference/engine class names (not raw query capture names). `suite_confusion` repeats the sorted confusion list per suite (and for `overall`) so weak languages can be diagnosed without re-running the whole report.

Notes that affect reading the numbers:

- The reference is the highlight query that ships in gotreesitter v0.59.0, not a hand-labeled ground truth. Some bundled queries are incomplete, so a language can score low even when the lexer is reasonable; `cmd/bench` originally listed those languages (for example wat, verilog, cobol, promql, forth).
- Files for which gotreesitter has no grammar or no highlight query are counted in `Files` but not in `Scored` (the `known(c/g/ch/ts)` column shows coverage for each engine). An engine that does not know a language scores 0 for that file and is not in its `Known` count.
- Crayon `Key` and `Property` share `Attribute` because tree-sitter grammars disagree on key vs property captures; `Directive` and `Attribute` share `Directive`; `Punct` and `Operator` share `Operator`; `Number`, `Constant`, and `Boolean` share `Number`; `String`, `Escape`, and `Regex` share `String`; `Comment` and `Doc` share `Comment`. The same conceptual mapping is applied to glint and chroma (see `coarse_map.go`).
- Suites: `main` is the 15 headline languages (15 scorable), `longtail` holds all remaining samples including the 50-language expansion (129 files, 121 scorable), and `overall` combines main and longtail (144 files, 136 scorable). `conformance`, `bench`, and `upstream` come from `testdata/conformance` and `testdata/upstream`. `overrides.json` supplies explicit language and grammar names wherever filename detection or the upstream grammar mapping would guess wrong: `sample.fs` is F# (`fsharp`), `sample.m` is Objective-C (`objc`), and the 50-language expansion files (for example `site.pp` to Puppet rather than Pascal, and `vala` to an empty grammar because no Vala grammar exists).
- Each row records `ref_nonplain_pct`: the percentage of non-whitespace bytes that the tree-sitter query actually colors. Rows where the reference query colors under 50% (`ref_nonplain_pct < 50`, including zero-coverage/low-ref rows) are listed after the lowest scores; their percentages mostly measure agreement with a sparse or broken query, not lexer quality. Crayon and the other engines still report numbers for them, and the JSON contains the coverage value per row. The JSON and printed output also include a `high_coverage_*` summary for rows at or above 50% reference coverage, so sparse-query rows do not blur the main comparison; this high-coverage subset and the full summary are the two aggregation views (no separate dense-query filter is applied). The printed CLI additionally shows a per-suite coverage/precision/recall/F1 table, the coarse-rollup averages, and the top crayon-vs-reference confusion pairs; the JSON retains every per-row field and the full sorted confusion table.
- `known_pct` is `known / scored` (the share of scored files each engine recognizes); `known` is the count of scored files where the engine recognizes the language.
- An engine that does not know a language is reported as `n/a` in printed tables, counts as 0 in that row's percentage, and is excluded from its `Known` coverage count. The summary prints per-engine known counts (`known(c/g/ch/ts)`) next to the averages.

### Footprint

- **Binary size:** builds one tiny `main` program per engine plus an empty program (`go build -trimpath -ldflags="-s -w"`, `CGO_ENABLED=0`) and reports `probe size - empty size` in bytes. Probes are shown in `cmd/crayonbench/main.go` (`probes` map): crayon uses `Detect` + `Tokenize`; glint `Detect` + `Line`; chroma `lexers.Match` + `Tokenise`; tree-sitter `grammars.DetectLanguage` + `NewHighlighter` + `Highlight` (which pulls in the grammar registry).
- **Retained heap:** runs each engine over the `main` suite in a fresh subprocess (`-mode heap`), then `runtime.GC()`, `debug.FreeOSMemory()`, `runtime.GC()`, and reports `after.HeapAlloc - before.HeapAlloc` in bytes with `runtime.KeepAlive(files)` for the corpus. It measures state the engine retains after warm-up (lazy tables, caches, registries), not peak memory. Tree-sitter is not included because its highlighter allocates parse trees per document and has no persistent line-scanning state comparable to the other three.

## Chart output

`./run.sh chart` renders three PNGs from `results/bench.json` and `results/footprint.json`; `./run.sh all --png` runs the full benchmark and renders them at the end. The renderer is `chart.py` and uses the charm-charts style (Charmtone palette and Charmform fonts) when the skill directory is present, or an equivalent built-in palette fallback otherwise:

- `results/crayon_benchmark.png`: summary with KPI cards, direct accuracy by suite for crayon/glint/chroma, suite scorecard with per-engine known/scored coverage, absolute geometric-mean ns/line for all four engines, stripped binary delta, and retained heap.
- `results/crayon_benchmark_speed.png`: direct per-language ns/line bars for crayon/glint/chroma/tree-sitter, exact ns/line table with the fastest engine per file, geometric-mean ns/line for all four engines, and the allocations-per-line table.
- `results/crayon_benchmark_accuracy.png`: accuracy comparison by suite, coverage scorecard for all four engines (including tree-sitter), per-file crayon vs glint accuracy scatter with win/loss counts, and the lowest corpus accuracy rows table with non-whitespace bytes, query coverage, and each engine's percentage.

Every panel has a short caption beneath it describing the test performed, its units and better direction, the corpus or fixture family it uses, and the data source. Every colored series is named on the chart and in its caption: mint = crayon, blue = glint, lilac = chroma, yellow = tree-sitter (the per-file scatter uses purple for main-suite files and lime/zest for long-tail files). The captions identify the suites and corpora used by the reports: main (15 hand-written samples, one per headline language), longtail (129 remaining-language samples including the 50-language expansion), overall (main + longtail), conformance (21 multi-feature fixtures), real bench (11 vscode-textmate and syntect benchmark inputs), and upstream tests (227 mapped assertion fixtures from tree-sitter, nvim-treesitter, and sublimehq/Packages), all under `bench/testdata/`.

Charts use the charm-charts skill helpers directly (`new_fig`, `header`, `new_axes`, `style_ticks`, `legend`, `footer`, Charmtone palette, Charmform fonts) and label every panel with its better direction. No chart uses a ratio-to-crayon-only view; each shows absolute engine measurements side by side so the fastest or most accurate engine is visible directly.

"Query coverage" is the percentage of non-whitespace bytes in a file that the gotreesitter highlight query actually assigns a non-Plain capture. A high-crayon score on a low-coverage file mostly reflects agreement on Plain text, so the chart flags those rows explicitly. Engine coverage counts files where each engine recognizes the language, scored against the files with a tree-sitter query. Each chart labels its direction: accuracy, coverage, and speedup ratios are higher-is-better; ns/line, allocations, binary size, and heap are lower-is-better. Query coverage measures the quality of the reference oracle, not a required target for the engine itself.

Chart rendering needs a Python with matplotlib. The script uses `CHART_PYTHON` if set, then `python3`, then `results/.venv/bin/python`; if none has matplotlib it creates `results/.venv` and installs matplotlib on first use (network needed once). On NixOS it also finds `libstdc++.so.6` from the Nix store for numpy. The chart reads whatever suites are present in `bench.json`, so a quick run (`-accuracy-set conformance`) produces a smaller chart.

## Upstream and conformance corpora

Besides `testdata/corpus/` (main and longtail), the module carries the restored upstream fixture families under `testdata/upstream/` with their LICENSE notices and pinned manifest:

| Tree | Files | What it is |
|---|---:|---|
| `testdata/upstream/treesitter/` | 58 | Tree-sitter `test/highlight` fixtures |
| `testdata/upstream/nvim_treesitter/` | 37 | nvim-treesitter highlight tests |
| `testdata/upstream/sublime/` | 140 | sublimehq/Packages `syntax_test_*` files |
| `testdata/upstream/bench/` | 11 | Real-world vscode-textmate and syntect benchmark inputs (about 2.4 MB; large.js, jquery, bootstrap, parser.rs, vscode.d.ts, and minified variants) |
| `testdata/conformance/` | 21 | Multi-feature conformance fixtures (embeds, templates, scss, tsx, prisma, wgsl, etc.) |

That is roughly 226,000 lines and 11 MB on disk. `testdata/upstream/manifest.json` records every upstream repository, exact revision, original path, license attribution, and SHA-256; LICENSE files are kept under `testdata/upstream/licenses/`. The fixtures themselves are checked into this branch, and `tools/synccorpus` plus `./run.sh sync-upstream` verify them offline or restore them (`-sync`) from the pinned revisions. `go test ./tools/synccorpus` fails if any file differs from the manifest.

Suite loading:

- `upstream` suite: all mapped files under the three highlight-test trees (227 files scored; languages without a gotreesitter grammar such as batch, latex, and zsh are skipped). These files contain their native assertion comments; the byte-agreement metric scores the whole file against gotreesitter highlight queries rather than parsing Sublime/Tree-sitter assertion syntax.
- `bench` suite: the 11 real-world benchmark inputs, mapped by manifest to languages and grammars. This exercises large files and minified lines, including behavior at crayon's per-line span cap.
- `conformance` suite: the 21 multi-feature conformance fixtures.

`./run.sh all` (the default) runs accuracy over every suite, including upstream, conformance, and bench. Speed still defaults to `main`; use `-speed-set bench` for real-world files, `-speed-set upstream` for the highlight-test tree, or `-speed-set all`.

## Fairness and transparency rules

- Public APIs only. `internal/harness` references no engine internals and no twig package other than `crayon`.
- Pinned versions in `go.mod` and `go.sum`: chroma v2.27.0, gotreesitter v0.59.0, glint `v0.0.0-20261218195248-964cb9760a52`, crayon from `../` (the checked-out tree).
- All mappings, formulas, warm-up rules, and engine detection fallbacks are in `internal/harness` and listed above.
- `go test ./...` checks the mapping tables, corpus integrity, deterministic engine output, scoring arithmetic, and that a speed run produces real values; run it before trusting a result.
- Allocations per line are steady-state with reused caller buffers and scanner state, which is why crayon and glint report 0.00; this is documented in the `AllocsPerLine` helper and is not a fresh-buffer measurement.

## Limits worth knowing

- The `testdata/corpus` files are small, hand-written samples (one per language) for regression tracking and cross-engine comparison on identical input; `testdata/conformance` and `testdata/upstream/bench` add multi-feature and real-world files, and `testdata/upstream` adds the pinned upstream syntax tests. For your own code, pass `-speed-dir`.
- The upstream highlight-test files are assertion fixtures, not ordinary programs; the scorer treats them as source text, so comment assertions are part of the input and gotreesitter's query output is the oracle for every byte.
- A high agreement score is not proof of perfect highlighting: it measures agreement with the gotreesitter highlight queries, and those queries themselves contain gaps.
- Tree-sitter runs a full parse (plus injections) per file; chroma has no line-level state API, so whole-file tokenization amortizes differently from crayon and glint.
- Host load directly affects ns/line; run speed measurements on an idle machine and compare medians across runs.
- Tests and benchmarks live on the `bench/crayon` branch; `main` does not contain this module and the parent `go test ./...` skips it because it is a nested module.

## Layout

```
bench/
  go.mod, go.sum          its own module, replaces samouly.fun/twig with ../
  run.sh                  test / speed / accuracy / footprint wrappers
  README.md               this file
  cmd/crayonbench/        CLI, probes, tables, JSON report
  internal/harness/       corpus loader, engine adapters, coarse mapping,
                          accuracy and speed measurement, tests
  chart.py                charm-styled PNG renderer for results/*.json
  tools/synccorpus/       verify/sync the pinned upstream fixtures by SHA-256
  testdata/corpus/        checked-in samples: main/, longtail/,
                          overrides.json manifest, README.md
  testdata/conformance/   multi-feature conformance fixtures
  testdata/upstream/      pinned upstream corpus: manifest.json, README.md,
                          licenses/, bench/, treesitter/, nvim_treesitter/,
                          sublime/
  results/                default output directory (gitignored)
```
