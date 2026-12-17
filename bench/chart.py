#!/usr/bin/env python3
"""Render the crayon benchmark and footprint JSON reports as a Charmtone PNG.

Uses the charm-charts skill style when present (CHARM_CHARTS_STYLE env var or
~/.config/crush/skills/charm-charts/chart_style); otherwise falls back to the
same Charmtone palette with the default matplotlib font.
"""
import argparse
import json
import os
import sys


def die(msg):
    print("chart: " + msg, file=sys.stderr)
    sys.exit(1)


try:
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.font_manager as fm
    import matplotlib.pyplot as plt
    from matplotlib.ticker import NullFormatter
    import numpy as np
except Exception as exc:  # pragma: no cover - environment dependent
    die("matplotlib is required to render the chart (" + str(exc) + ")")

STYLE_DIR = os.environ.get("CHARM_CHARTS_STYLE") or os.path.expanduser(
    "~/.config/crush/skills/charm-charts/chart_style"
)
HAS_CHARM = False
if os.path.isfile(os.path.join(STYLE_DIR, "charm_style.py")):
    sys.path.insert(0, STYLE_DIR)
    try:
        from charm_style import *  # noqa: F401,F403
        HAS_CHARM = True
    except Exception:
        HAS_CHARM = False

if not HAS_CHARM:
    BG = "#3A3943"
    TXT = "#FFFFFF"
    SUB = "#BFBCC8"
    GRID = "#4D4C57"
    JULEP = "#00FFB2"
    MALIBU = "#00A4FF"
    CHARPLE = "#6B50FF"
    DOLLY = "#FF60FF"
    ZEST = "#E8FE96"
    SUNNY = "#FFD60A"
    CORAL = "#FF8A5B"
    LILAC = "#9D8CFF"
    ASH = "#8A8795"

    def fp(kind="body", size=10):
        weight = {"title": "bold", "bold": "bold", "body": "normal"}.get(kind, "normal")
        return fm.FontProperties(size=size, weight=weight)

    def header(fig, title, sub=None):
        fig.text(.04, .95, title, color=TXT, fontproperties=fp("title", 25), va="top")
        if sub:
            fig.text(.04, .885, sub, color=SUB, fontproperties=fp("body", 13), va="top")

    def footer(fig, text, width=185):
        import textwrap
        fig.text(.04, .01, "\n".join(textwrap.wrap(text, width)), color=SUB,
                 fontproperties=fp("body", 8), va="bottom", linespacing=1.15)

    def legend(ax, **kw):
        kw.setdefault("frameon", False)
        return ax.legend(labelcolor=TXT, prop=fp("body", 10), **kw)

COLOR = {"crayon": JULEP, "glint": MALIBU, "chroma": ASH, "tree-sitter": SUNNY}
SUITE_LABELS = {
    "main": "Main\\n(15 files)",
    "longtail": "Long tail\\n(72 files)",
    "overall": "Overall\\n(87 files)",
    "new50": "50 new\\n(49 files)",
    "conformance": "Conformance\\n(21 files)",
    "bench": "Real bench\\n(11 files)",
    "upstream": "Upstream tests\\n(227 files)",
}


def load(path):
    with open(path, "r", encoding="utf-8") as fh:
        return json.load(fh)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--bench", default="results/bench.json")
    ap.add_argument("--footprint", default="results/footprint.json")
    ap.add_argument("--out", default="results/crayon_benchmark.png")
    args = ap.parse_args()

    if not os.path.exists(args.bench):
        die("missing " + args.bench + "; run ./run.sh all first")
    bench = load(args.bench)
    footprint = load(args.footprint) if os.path.exists(args.footprint) else None

    meta = bench.get("meta", {})
    speed = bench.get("speed") or {}
    rows = speed.get("rows") or []
    acc = bench.get("accuracy") or {}
    summaries = acc.get("summary") or []

    fig = plt.figure(figsize=(13, 9.2), dpi=200, facecolor=BG)
    header(fig, "crayon benchmark",
           "Line tokenizers on the same files. Speed: log scale, lower is better. Mint is crayon.")

    # --- Speed panel ---------------------------------------------------
    ax = fig.add_axes((.155, .385, .40, .395))
    ax.set_facecolor(BG)
    for side in ["top", "right", "left"]:
        ax.spines[side].set_visible(False)
    ax.spines["bottom"].set_color(GRID)
    ax.grid(axis="x", color=GRID, lw=.8)
    ax.set_axisbelow(True)
    ax.tick_params(colors=SUB, length=0)

    if rows:
        labels = [r["file"] for r in rows]
        y = np.arange(len(labels))[::-1]
        h = .19
        series = [("tree-sitter", "ns_per_line", 3), ("chroma", "ns_per_line", 2),
                  ("glint", "ns_per_line", 1), ("crayon", "ns_per_line", 0)]
        for name, key, idx in series:
            vals = [max(0.1, r[key][idx]) for r in rows]
            off = (3 - list(COLOR).index(name) - 1.5) * h
            ax.barh(y + off, vals, height=h, color=COLOR[name], label=name, zorder=3)
        right = 4.2e5
        for yi, r in zip(y, rows):
            c, g = r["ns_per_line"][0], r["ns_per_line"][1]
            if c > 0 and g > 0:
                ax.text(right, yi, f"{g / c:.1f}x", color=JULEP, ha="right",
                        va="center", fontproperties=fp("bold", 8.5))
        ax.set_xscale("log")
        ax.set_xlim(20, right)
        ax.set_xticks([100, 1000, 10000, 100000])
        ax.set_xticklabels(["100", "1k", "10k", "100k"], fontproperties=fp("body", 8.5), color=SUB)
        ax.xaxis.set_minor_formatter(NullFormatter())
        ax.set_yticks(y)
        ax.set_yticklabels(labels, fontproperties=fp("body", 8.5), color=TXT)
        ax.set_xlabel("ns per line (log scale), right column is glint / crayon",
                      fontproperties=fp("body", 8.5), color=SUB, labelpad=6)
        legend(ax, loc="upper right", ncol=1)
    else:
        ax.text(.5, .5, "no speed rows in report", color=SUB, ha="center", va="center",
                transform=ax.transAxes)
    ax.set_title("Speed", fontproperties=fp("bold", 13), color=TXT, loc="left", pad=12)

    # --- Accuracy panel ------------------------------------------------
    ax2 = fig.add_axes((.615, .385, .33, .395))
    ax2.set_facecolor(BG)
    for side in ["top", "right", "left"]:
        ax2.spines[side].set_visible(False)
    ax2.spines["bottom"].set_color(GRID)
    ax2.grid(axis="y", color=GRID, lw=.8)
    ax2.set_axisbelow(True)
    ax2.tick_params(colors=SUB, length=0)

    if summaries:
        groups = []
        for s in summaries:
            name = s.get("suite", "")
            if name == "overall":
                continue
            groups.append(s)
        labels = [SUITE_LABELS.get(s["suite"], s["suite"]) for s in groups]
        x = np.arange(len(groups))
        w = .26
        for k, (name, idx) in enumerate([("crayon", 0), ("glint", 1), ("chroma", 2)]):
            vals = [s["avg"][idx] for s in groups]
            bars = ax2.bar(x + (k - 1) * w, vals, width=w, color=COLOR[name], label=name, zorder=3)
            for b, v in zip(bars, vals):
                ax2.text(b.get_x() + b.get_width() / 2, v + 1.8, f"{v:.0f}", ha="center",
                         color=TXT, fontproperties=fp("bold", 7))
        ax2.set_ylim(0, 118)
        ax2.set_xlim(-.55, len(groups) - .45)
        ax2.set_xticks(x)
        ax2.set_xticklabels(labels, fontproperties=fp("body", 7.5), color=TXT)
        ax2.set_ylabel("token agreement with tree-sitter (%)",
                       fontproperties=fp("body", 8.5), color=SUB, labelpad=6)
        legend(ax2, loc="upper right", ncol=1)
    else:
        ax2.text(.5, .5, "no accuracy summary in report", color=SUB, ha="center", va="center",
                 transform=ax2.transAxes)
    ax2.set_title("Accuracy", fontproperties=fp("bold", 13), color=TXT, loc="left", pad=12)

    # --- KPI row -------------------------------------------------------
    kpis = []
    if footprint and "footprint" in footprint:
        fpdata = footprint["footprint"]
        deltas = fpdata.get("binary_delta_bytes", {})
        heaps = fpdata.get("retained_heap_bytes", {})
        if "crayon" in deltas:
            kb = int(round(deltas["crayon"] / 1024))
            gl = int(round(deltas.get("glint", 0) / 1024))
            kpis.append((f"{kb} KB", f"stripped binary, glint {gl} KB"))
        if "crayon" in heaps:
            kpis.append((f"{int(heaps['crayon']):,} B",
                         f"retained heap, glint {int(heaps.get('glint', 0)):,} B"))
    langs = meta.get("languages", {})
    if langs:
        kpis.append((str(langs.get("crayon", "")), "languages in crayon"))
    if rows:
        allocs = [r["allocs_per_line"][0] for r in rows]
        if allocs:
            kpis.append((f"{max(allocs):.2f}", "crayon allocations per line"))
    for i, (big, small) in enumerate(kpis[:4]):
        x0 = .055 + i * .235
        fig.text(x0, .245, big, color=JULEP, fontproperties=fp("title", 21), va="baseline")
        fig.text(x0, .216, small, color=SUB, fontproperties=fp("body", 8.5), va="baseline")

    corpus = meta.get("corpus_files", {})
    corpus_txt = ", ".join(f"{k}={v}" for k, v in sorted(corpus.items()))
    footer(fig, "Source: crayon benchmark and footprint reports. Speed measured at GOMAXPROCS=1, median samples, "
                "0.00 allocations per line on the sample corpus. Accuracy is per-byte token agreement against "
                "gotreesitter v0.59.0 highlight queries; tree-sitter is the reference. Corpus: " + corpus_txt +
                ". Binary delta is go build -trimpath -ldflags=\"-s -w\" minus an empty binary; retained heap is "
                "after the main suite with runtime.KeepAlive. Queried " + meta.get("time", "") + ".")

    out_dir = os.path.dirname(os.path.abspath(args.out))
    if out_dir:
        os.makedirs(out_dir, exist_ok=True)
    fig.savefig(args.out, facecolor=BG)
    print("chart: wrote", args.out)


if __name__ == "__main__":
    main()
