# Corpus

The corpus is checked into this directory so results stay comparable while the
runtime code changes. Every file is small and self-contained.

| Suite | Directory | Files | Scored | Content |
|---|---|---:|---:|---|
| main | `main/` | 15 | 15 | Headline language samples: Go, Rust, Python, JavaScript, TypeScript, Bash, JSON, YAML, TOML, Markdown, C, C++, Java, HTML, CSS |
| longtail | `longtail/` | 129 | 121 | The rest of `crayon/testdata` plus the 50-language expansion (one sample per language, `fuzz/` excluded) |

"Scored" counts files for which the gotreesitter grammar in go.mod provides a
highlight query. The remaining files are listed in `Files` but excluded from
accuracy averages.

## Provenance

- `main/` files are the `sample.*` files from `crayon/testdata`.
- `longtail/` files are the remaining regular files from `crayon/testdata`
  (copied at commit `06c8644`) plus the 50-language expansion samples extracted
  from the earlier harness's inline sample table.

`overrides.json` records, for each file whose name is misleading, the
crayon/glint language name (`lang`) and the gotreesitter grammar name (`ts`).
It pins the two longtail files whose extension is ambiguous (`sample.fs` is F#
not Forth, `sample.m` is Objective-C not MATLAB) and the 50-language expansion
files where filename detection would guess wrong (for example `site.pp` would
resolve to Pascal instead of Puppet). Vala has no highlight query in
gotreesitter v0.59.0 and therefore has an empty `ts` entry. Every other file in
`main/` and `longtail/` relies on normal filename, shebang, and `nginx.conf`
detection.

## Adding a corpus or using your own files

For speed runs, `-speed-dir /path/to/dir` benchmarks every regular file in a
directory you provide. For accuracy runs the corpus root must contain `main/` and
`longtail/` subdirectories plus `overrides.json`; copy or extend the existing
directories when adding samples. All corpus text is part of the twig
repository and covered by its license.
