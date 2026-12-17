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
./run.sh help
```

Every subcommand passes extra flags to the runner, for example:

```sh
./run.sh speed -runs 10 -speed-dir ~/src/some-go-project
./run.sh accuracy -accuracy-set main
./run.sh accuracy -json results/accuracy.json
./run.sh speed -speed-set all -runs 6 -target 200ms
```

Flags:

| Flag | Default | Meaning |
|---|---|---|
| `-mode` | `all` | `speed`, `accuracy`, `all`, `footprint`, `heap` |
| `-corpus` | `testdata/corpus` | Corpus root with `main/`, `longtail/`, `new50/` and `new50.json` |
| `-speed-set` | `main` | `main` (15 files) or `all` (144 files) |
| `-speed-dir` | empty | Any directory of files for speed runs; overrides `-speed-set` |
| `-accuracy-set` | `all` | `all`, `main`, `longtail`, or `new50` |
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

Notes that affect reading the numbers:

- The reference is the highlight query that ships in gotreesitter v0.59.0, not a hand-labeled ground truth. Some bundled queries are incomplete, so a language can score low even when the lexer is reasonable; `cmd/bench` originally listed those languages (for example wat, verilog, cobol, promql, forth).
- Files for which gotreesitter has no grammar or no highlight query are counted in `Files` but not in `Scored` (the `known(c/g/ch/ts)` column shows coverage for each engine). An engine that does not know a language scores 0 for that file and is not in its `Known` count.
- Crayon `Key` and `Property` share `Attribute` because tree-sitter grammars disagree on key vs property captures; `Directive` and `Attribute` share `Directive`; `Punct` and `Operator` share `Operator`; `Number`, `Constant`, and `Boolean` share `Number`; `String`, `Escape`, and `Regex` share `String`; `Comment` and `Doc` share `Comment`. The same conceptual mapping is applied to glint and chroma (see `coarse_map.go`).
- Suites mirror the original repository reports: `main` is the 15 headline languages, `longtail` the remaining 72 scorable files of `crayon/testdata` (79 files total), `overall` combines main and longtail (87 scorable files of 94), and `new50` is the 50-language expansion (49 with queries). Manifest files supply explicit language and grammar names where filename detection or the upstream grammar mapping would guess wrong:
  - `testdata/corpus/overrides.json` pins two longtail sample files: `sample.fs` is F# (`fsharp`) and `sample.m` is Objective-C (`objc`). The gotreesitter filename heuristics map `.fs` to Forth and `.m` to MATLAB, which would score against the wrong reference grammar.
  - `testdata/corpus/new50.json` maps each new-language file to its language name and grammar name (for example `site.pp` to Puppet rather than Pascal, and `vala` to an empty grammar because no Vala grammar exists).
- Each row records `ref_nonplain_pct`: the percentage of non-whitespace bytes that the tree-sitter query actually colors. Rows where the reference query colors under 50% are listed after the lowest scores; their percentages mostly measure agreement with a sparse or broken query, not lexer quality. Crayon and the other engines still report numbers for them, and the JSON contains the coverage value per row.
- An engine that does not know a language is reported as `n/a` in printed tables, counts as 0 in that row's percentage, and is excluded from its `Known` coverage count. The summary prints per-engine known counts (`known(c/g/ch/ts)`) next to the averages.

### Footprint

- **Binary size:** builds one tiny `main` program per engine plus an empty program (`go build -trimpath -ldflags="-s -w"`, `CGO_ENABLED=0`) and reports `probe size - empty size` in bytes. Probes are shown in `cmd/crayonbench/main.go` (`probes` map): crayon uses `Detect` + `Tokenize`; glint `Detect` + `Line`; chroma `lexers.Match` + `Tokenise`; tree-sitter `grammars.DetectLanguage` + `NewHighlighter` + `Highlight` (which pulls in the grammar registry).
- **Retained heap:** runs each engine over the `main` suite in a fresh subprocess (`-mode heap`), then `runtime.GC()`, `debug.FreeOSMemory()`, `runtime.GC()`, and reports `after.HeapAlloc - before.HeapAlloc` in bytes with `runtime.KeepAlive(files)` for the corpus. It measures state the engine retains after warm-up (lazy tables, caches, registries), not peak memory. Tree-sitter is not included because its highlighter allocates parse trees per document and has no persistent line-scanning state comparable to the other three.

## Fairness and transparency rules

- Public APIs only. `internal/harness` references no engine internals and no twig package other than `crayon`.
- Pinned versions in `go.mod` and `go.sum`: chroma v2.27.0, gotreesitter v0.59.0, glint `v0.0.0-20261216122705-c2649299e521`, crayon from `../` (the checked-out tree).
- All mappings, formulas, warm-up rules, and engine detection fallbacks are in `internal/harness` and listed above.
- `go test ./...` checks the mapping tables, corpus integrity, deterministic engine output, scoring arithmetic, and that a speed run produces real values; run it before trusting a result.
- Allocations per line are steady-state with reused caller buffers and scanner state, which is why crayon and glint report 0.00; this is documented in the `AllocsPerLine` helper and is not a fresh-buffer measurement.

## Limits worth knowing

- The built-in corpus is small, hand-written sample files (one per language), good for regression tracking and comparisons across engines on identical input, not a statistical sample of real-world code. For real-code speed, pass `-speed-dir` to a directory of your choosing. For accuracy on a real corpus, extend `testdata/corpus` and keep `new50.json` in sync.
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
  testdata/corpus/        checked-in samples: main/, longtail/, new50/,
                          new50.json manifest, README.md
  results/                default output directory (gitignored)
```
