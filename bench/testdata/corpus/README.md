# Corpus

The corpus is checked into this directory so results stay comparable while the
runtime code changes. Every file is small and self-contained.

| Suite | Directory | Files | Scored | Content |
|---|---|---:|---:|---|
| main | `main/` | 15 | 15 | Headline language samples: Go, Rust, Python, JavaScript, TypeScript, Bash, JSON, YAML, TOML, Markdown, C, C++, Java, HTML, CSS |
| longtail | `longtail/` | 79 | 72 | The rest of `crayon/testdata` (one sample per language, plus `nginx.conf` and `fuzz/` excluded) |
| new50 | `new50/` | 50 | 49 | One sample per language added in the 150-language expansion |

"Scored" counts files for which the gotreesitter grammar in go.mod provides a
highlight query. The remaining files are listed in `Files` but excluded from
accuracy averages.

## Provenance

- `main/` files are the `sample.*` files from `crayon/testdata`.
- `longtail/` files are the remaining regular files from `crayon/testdata`
  (copied at commit `06c8644`).
- `new50/` files were extracted from the inline 50-language sample table used
  by the earlier benchmark harness in the same repository. `new50.json` records,
  for each file, the crayon/glint language name (`lang`) and the gotreesitter
  grammar name (`ts`). Vala has no highlight query in gotreesitter v0.59.0 and
  therefore has an empty `ts` entry.

`new50.json` is a manifest. Without it, filename-based detection picks the
wrong grammar for some files (for example `site.pp` resolves to Pascal instead
of Puppet). `overrides.json` pins the two `longtail/` files whose extension is
ambiguous to the gotreesitter grammar detector: `sample.fs` is F# (`fsharp`,
not Forth) and `sample.m` is Objective-C (`objc`, not MATLAB). Other files in
`main/` and `longtail/` rely on filename, shebang, and `nginx.conf` detection
exactly like a normal caller would.

## Adding a corpus or using your own files

For speed runs, `-speed-dir /path/to/dir` benchmarks every regular file in a
directory you provide. For accuracy runs the corpus root must contain `main/`,
`longtail/`, and `new50/` subdirectories plus `new50.json`; copy or extend the
existing directories when adding samples. All corpus text is part of the twig
repository and covered by its license.
