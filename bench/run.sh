#!/usr/bin/env bash
# Run crayon, glint, chroma, and tree-sitter benchmarks from the bench module.
# Usage: ./run.sh [test|speed|accuracy|footprint|chart|sync-upstream|all|help] [flags...]
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"

usage() {
  cat <<'EOF'
Usage: ./run.sh [command] [flags...]

Commands:
  all            Run tests, speed, accuracy, and footprint (default); add --png to render the chart
  test           go vet ./... and go test -count=1 ./...
  speed          Per-line speed and allocations
  accuracy       Per-byte agreement with tree-sitter highlight queries
  footprint      Stripped binary size and retained heap
  chart          Render results/bench.json and results/footprint.json to results/crayon_benchmark.png
  sync-upstream  Verify the pinned upstream corpus (add -sync to restore missing files)
  help           Show this message

Any other flags are passed to the runner, for example:
  ./run.sh speed -runs 10 -speed-set upstream
  ./run.sh speed -speed-dir ~/src/project
  ./run.sh accuracy -accuracy-set upstream -json results/accuracy.json
  ./run.sh all --png
  ./run.sh chart --out my.png --bench results/bench.json --footprint results/footprint.json

Chart rendering uses the charm-charts style when present and needs a Python with
matplotlib. Set CHART_PYTHON to pick the interpreter, or let this script create
results/.venv and install matplotlib on first use.
EOF
}

PY_BIN=""
CHART_LD=""

find_python() {
  local libdir cand
  libdir=$(dirname "$(ls -d /nix/store/*gcc-*-lib/lib/libstdc++.so.6 2>/dev/null | head -n 1)" 2>/dev/null || true)
  for cand in "${CHART_PYTHON:-}" python3 "$PWD/results/.venv/bin/python"; do
    [ -n "$cand" ] || continue
    if [ ! -x "$cand" ] && ! command -v "$cand" >/dev/null 2>&1; then
      continue
    fi
    if "$cand" -c 'import matplotlib' >/dev/null 2>&1; then
      PY_BIN="$cand"
      return 0
    fi
    if [ -n "$libdir" ] && LD_LIBRARY_PATH="$libdir${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}" "$cand" -c 'import matplotlib' >/dev/null 2>&1; then
      PY_BIN="$cand"
      CHART_LD="$libdir"
      return 0
    fi
  done
  if [ -z "${CHART_PYTHON:-}" ]; then
    echo "chart: no python with matplotlib found; creating results/.venv and installing matplotlib..." >&2
    python3 -m venv results/.venv
    results/.venv/bin/pip install -q matplotlib
    PY_BIN="$PWD/results/.venv/bin/python"
    CHART_LD="$libdir"
    return 0
  fi
  return 1
}

run_chart() {
  local bench="results/bench.json"
  local footprint="results/footprint.json"
  local out="results/crayon_benchmark.png"
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --bench) bench="${2:?--bench needs a path}"; shift 2 ;;
      --footprint) footprint="${2:?--footprint needs a path}"; shift 2 ;;
      --out|-o) out="${2:?--out needs a path}"; shift 2 ;;
      *) echo "chart: unknown argument: $1" >&2; return 2 ;;
    esac
  done
  if [ ! -f "$bench" ]; then
    echo "chart: missing $bench; run './run.sh all' first" >&2
    return 1
  fi
  mkdir -p "$(dirname "$out")"
  find_python || { echo "chart: could not find or install a Python with matplotlib" >&2; return 1; }
  if [ -n "$CHART_LD" ]; then
    LD_LIBRARY_PATH="$CHART_LD${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}" "$PY_BIN" chart.py --bench "$bench" --footprint "$footprint" --out "$out"
  else
    "$PY_BIN" chart.py --bench "$bench" --footprint "$footprint" --out "$out"
  fi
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
  chart)
    run_chart "$@"
    ;;
  sync-upstream)
    exec go run ./tools/synccorpus "$@"
    ;;
  all)
    mkdir -p results
    want_png=0
    has_json=0
    args=()
    for arg in "$@"; do
      case "$arg" in
        --png|--chart) want_png=1 ;;
        -json|--json|-json=*|--json=*) has_json=1; args+=("$arg") ;;
        *) args+=("$arg") ;;
      esac
    done
    go vet ./...
    go test -count=1 ./...
    if [ "$has_json" = 0 ]; then
      go run ./cmd/crayonbench -mode all -json results/bench.json "${args[@]}"
      go run ./cmd/crayonbench -mode footprint -json results/footprint.json
    else
      go run ./cmd/crayonbench -mode all "${args[@]}"
      go run ./cmd/crayonbench -mode footprint
    fi
    if [ "$want_png" = 1 ]; then
      if [ "$has_json" = 0 ]; then
        run_chart
      else
        run_chart --bench results/bench.json --footprint results/footprint.json --out results/crayon_benchmark.png
      fi
    fi
    ;;
  *)
    usage >&2
    exit 2
    ;;
esac
