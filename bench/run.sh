#!/usr/bin/env bash
# Run crayon, glint, chroma, and tree-sitter benchmarks from the bench module.
# Usage: ./run.sh [test|speed|accuracy|footprint|all|help] [flags...]
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"

usage() {
  cat <<'EOF'
Usage: ./run.sh [command] [flags...]

Commands:
  all        Run tests, speed, accuracy, and footprint (default)
  test       go vet ./... and go test -count=1 ./...
  speed      Per-line speed and allocations
  accuracy   Per-byte agreement with tree-sitter highlight queries
  footprint  Stripped binary size and retained heap
  help       Show this message

Any flags after the command are passed to the runner, for example:
  ./run.sh speed -runs 10 -speed-dir ~/src/project
  ./run.sh accuracy -accuracy-set main -json results/accuracy.json

Reports are written to results/ by default when the command is all.
EOF
}

cmd="${1:-all}"
if [ "$#" -gt 0 ]; then
  shift
fi

case "$cmd" in
  help|-h|--help)
    usage
    exit 0
    ;;
  test)
    go vet ./...
    go test -count=1 ./...
    ;;
  speed)
    exec go run ./cmd/crayonbench -mode speed "$@"
    ;;
  accuracy)
    exec go run ./cmd/crayonbench -mode accuracy "$@"
    ;;
  footprint)
    exec go run ./cmd/crayonbench -mode footprint "$@"
    ;;
  all)
    mkdir -p results
    has_json=0
    for arg in "$@"; do
      case "$arg" in
        -json|--json|-json=*|--json=*) has_json=1 ;;
      esac
    done
    go vet ./...
    go test -count=1 ./...
    if [ "$has_json" = 0 ]; then
      go run ./cmd/crayonbench -mode all -json results/bench.json "$@"
      go run ./cmd/crayonbench -mode footprint -json results/footprint.json
    else
      go run ./cmd/crayonbench -mode all "$@"
      go run ./cmd/crayonbench -mode footprint
    fi
    ;;
  *)
    usage >&2
    exit 2
    ;;
esac
