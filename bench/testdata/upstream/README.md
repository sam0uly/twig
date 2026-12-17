# Pinned upstream syntax corpora

This directory contains unmodified upstream fixtures used by the syntax tests and benchmarks:

| Local tree | Upstream corpus | Purpose |
| --- | --- | --- |
| `treesitter/` and `nvim_treesitter/` | Tree-sitter grammar and nvim-treesitter highlight tests | 95 files with independent token assertions |
| `sublime/` | sublimehq/Packages `syntax_test_*` files | 140 files: 137 with highlight assertions and 3 symbol-only files tracked separately |
| `bench/` | microsoft/vscode-textmate and trishume/syntect benchmark inputs | 11 real-world benchmark files |

`manifest.json` is the provenance source of truth. It records every upstream
repository, exact commit, original path, license attribution, and SHA-256 for
each vendored file and license notice. The manifest, this README, the license notices, and the fixture payloads are
checked into this benchmark branch. `go test ./tools/synccorpus` verifies every
fixture against the pinned SHA-256, and the sync tool can restore them.

## Verify offline

From the `bench/` directory (or after `cd bench`):

```sh
./run.sh sync-upstream
```

This checks every required local file against the pinned SHA-256 and fails on
missing or changed content without using the network.

## Verify upstream content

```sh
./run.sh sync-upstream -remote
```

This compares the pinned raw upstream files with the manifest without modifying
the worktree. `--remote` requires network access.

## Restore or deliberately update

```sh
./run.sh sync-upstream -sync
```

`-sync` downloads only the paths in the manifest, validates every download
before replacing a file, and never advances a revision. To update upstream,
first review and edit the commit and path entries in `manifest.json`, update the
SHA-256 hashes and license notices, then run `-sync` and verify it with
`-remote` before executing the complete conformance suite. Do not replace fixtures with their
latest upstream versions without reviewing expected-token changes.
