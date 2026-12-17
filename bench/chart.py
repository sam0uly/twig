#!/usr/bin/env python3
"""Render crayon benchmark reports as three Charm-styled PNGs.

Outputs (derived from --out, default results/crayon_benchmark.png):
  - summary overview: KPIs, accuracy by suite, scorecard, geomean speedup,
    binary delta, retained heap
  - <name>_speed.png: per-language speed, geomean speedup, allocation table
  - <name>_accuracy.png: accuracy by suite, engine coverage scorecard, query
    coverage scatter, lowest corpus rows table

Uses the charm-charts skill style (Charmtone palette, Charmform fonts, header,
footer, frameless legend) when present (CHARM_CHARTS_STYLE or
~/.config/crush/skills/charm-charts/chart_style), with a palette/font fallback.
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
except Exception as exc:  # pragma: no cover
    die("matplotlib is required to render charts (" + str(exc) + ")")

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

    def footer(fig, text, width=185):
        import textwrap
        fig.text(.04, .01, "\n".join(textwrap.wrap(text, width)), color=SUB,
                 fontproperties=fp("body", 8), va="bottom", linespacing=1.15)

    def legend(ax, **kw):
        kw.setdefault("frameon", False)
        return ax.legend(labelcolor=TXT, prop=fp("body", 10), **kw)

def chart_legend(ax, size=8.8, **kw):
    kw.setdefault("frameon", False)
    lg = ax.legend(labelcolor=TXT, prop=fp("body", size), **kw)
    for t in lg.get_texts():
        t.set_fontproperties(fp("body", size))
        t.set_color(TXT)
    return lg


NAMES = ["crayon", "glint", "chroma", "tree-sitter"]
COLORS = {"crayon": JULEP, "glint": MALIBU, "chroma": LILAC, "tree-sitter": SUNNY}
COVERAGE_COLOR = CORAL
SUITE_ORDER = ["main", "longtail", "overall", "conformance", "bench", "upstream"]
SUITE_NAMES = {
    "main": "Main",
    "longtail": "Long tail",
    "overall": "Overall",
    "conformance": "Conformance",
    "bench": "Real bench",
    "upstream": "Upstream tests",
}


def make_fig(height):
    if HAS_CHARM:
        return new_fig(h=height)
    return plt.figure(figsize=(13, height), dpi=150, facecolor=BG)


def ft(fig, x, y, text, kind="body", size=10, color=None, **kw):
    fig.text(x, y, text, color=color or TXT, fontproperties=fp(kind, size), **kw)


def panel_axes(fig, rect, grid_axis="y"):
    ax = fig.add_axes(rect)
    ax.set_facecolor(BG)
    for side in ["top", "right", "left"]:
        ax.spines[side].set_visible(False)
    ax.spines["bottom"].set_color(GRID)
    ax.grid(axis=grid_axis, color=GRID, lw=.8)
    ax.set_axisbelow(True)
    ax.tick_params(colors=SUB, length=0)
    return ax


def panel_title(fig, x, y, text, size=13):
    ft(fig, x, y, text, kind="bold", size=size, color=TXT)


def load(path):
    with open(path, "r", encoding="utf-8") as fh:
        return json.load(fh)


def fmt_bytes(n):
    n = float(n)
    if n >= 1_000_000:
        return f"{n / 1_000_000:.2f} MB"
    if n >= 1_000:
        return f"{n / 1_000:.1f} KB"
    return f"{int(n)} B"


def fmt_kb(n):
    return f"{n / 1024.0:,.0f} KB"


def style_ax_ticks(ax, axis="x", size=7.5):
    labels = ax.get_xticklabels() if axis == "x" else ax.get_yticklabels()
    for label in labels:
        label.set_fontproperties(fp("body", size))
        label.set_color(SUB if axis == "x" else TXT)


def ordered_suites(summaries):
    by_suite = {s["suite"]: s for s in summaries}
    return [by_suite[s] for s in SUITE_ORDER if s in by_suite]


def draw_grid_table(ax, cols, headers, rows, aligns, header_size=7.4, body_size=7.4,
                    row_gap=None, top=.95, line_color=None):
    """rows: list of lists of (primary, secondary_or_None)."""
    line_color = line_color or GRID
    ax.set_xlim(0, 1)
    ax.set_ylim(0, 1)
    n = max(len(rows), 1)
    step = row_gap if row_gap is not None else .82 / n
    for cx, head, align in zip(cols, headers, aligns):
        ax.text(cx, top, head, color=SUB, fontproperties=fp("bold", header_size),
                ha=align, va="top")
    for i, row in enumerate(rows):
        yy = top - .12 - i * step
        ax.plot([0, 1], [yy + step * .16, yy + step * .16], color=line_color, lw=.55)
        for cx, cell, align in zip(cols, row, aligns):
            primary, secondary = cell if isinstance(cell, tuple) else (cell, None)
            ax.text(cx, yy, primary, color=TXT, fontproperties=fp("body", body_size),
                    ha=align, va="top")
            if secondary:
                ax.text(cx, yy - step * .38, secondary, color=SUB,
                        fontproperties=fp("body", max(body_size - 1.2, 5.8)),
                        ha=align, va="top")


# --------------------------------------------------------------------------
# Image 1: summary overview
# --------------------------------------------------------------------------
def render_summary(bench, footprint, out):
    meta = bench.get("meta", {})
    speed = bench.get("speed") or {}
    rows = speed.get("rows") or []
    summaries = (bench.get("accuracy") or {}).get("summary") or []
    suites = ordered_suites(summaries)
    fpdata = (footprint or {}).get("footprint", {})
    deltas = fpdata.get("binary_delta_bytes", {})
    heaps = fpdata.get("retained_heap_bytes", {})
    langs = meta.get("languages", {})
    corpus = meta.get("corpus_files", {})
    total_files = sum(v for v in corpus.values() if isinstance(v, int) and v > 0)
    max_alloc = max([r["allocs_per_line"][0] for r in rows] or [0])

    fig = make_fig(10.5)
    ft(fig, .04, .965, "crayon benchmark", kind="title", size=25)
    ft(fig, .04, .925,
       "Line tokenizers on identical files \u00b7 accuracy vs gotreesitter highlight queries \u00b7 "
       "GOMAXPROCS=1 speed \u00b7 stripped binary footprint",
       kind="body", size=11.5, color=SUB, va="top")

    kpis = []
    if "crayon" in deltas:
        kpis.append((fmt_kb(deltas["crayon"]), "crayon stripped binary delta", JULEP))
    if "crayon" in heaps:
        kpis.append((fmt_bytes(heaps["crayon"]), "retained heap, main suite", JULEP))
    if langs:
        kpis.append((str(langs.get("crayon", "?")), "languages in crayon registry", MALIBU))
    kpis.append((f"{max_alloc:.2f}", "crayon allocations per line", JULEP))
    kpis.append((str(total_files), "fixture files across all suites", CHARPLE))
    for i, (big, small, color) in enumerate(kpis[:5]):
        x0 = .05 + i * .19
        ft(fig, x0, .868, big, kind="title", size=20, color=color, va="baseline")
        ft(fig, x0, .845, small, kind="body", size=8.3, color=SUB, va="baseline")

    # Accuracy by suite.
    panel_title(fig, .07, .80, "Accuracy by suite (higher is better)")
    if suites:
        ax = panel_axes(fig, (.07, .465, .52, .30))
        x = np.arange(len(suites))
        w = .26
        for k, (name, idx) in enumerate([("crayon", 0), ("glint", 1), ("chroma", 2)]):
            vals = [s["avg"][idx] for s in suites]
            bars = ax.bar(x + (k - 1) * w, vals, width=w, color=COLORS[name], label=name, zorder=3)
            for b, v in zip(bars, vals):
                ax.text(b.get_x() + b.get_width() / 2, v + 2.2, f"{v:.0f}", ha="center",
                        color=TXT, fontproperties=fp("bold", 7.2))
        ax.set_ylim(0, 118)
        ax.set_xlim(-.55, len(suites) - .45)
        ax.set_xticks(x)
        ax.set_xticklabels([
            f"{SUITE_NAMES.get(s['suite'], s['suite'])}\n{s['scored']}/{s['files']} files"
            for s in suites
        ], fontproperties=fp("body", 7.2), color=TXT)
        ax.set_ylabel("per-byte agreement with tree-sitter (%) \u00b7 higher is better",
                      fontproperties=fp("body", 8.0), color=SUB, labelpad=5)
        style_ax_ticks(ax, "y", 7.2)
        chart_legend(ax, loc="lower left", bbox_to_anchor=(0, 1.00), ncol=3, size=8.5)
    else:
        ax = panel_axes(fig, (.07, .465, .52, .30))
        ax.text(.5, .5, "no accuracy summary in report", color=SUB, ha="center", va="center",
                transform=ax.transAxes, fontproperties=fp("body", 11))

    # Suite scorecard with coverage.
    panel_title(fig, .625, .80, "Suite scorecard (higher is better \u00b7 known/scored)")
    axt = fig.add_axes((.625, .465, .34, .30))
    axt.set_facecolor(BG)
    axt.axis("off")
    if suites:
        cols = [0.00, 0.23, 0.47, 0.70, 0.95]
        headers = ["suite", "files", "crayon", "glint", "chroma"]
        aligns = ["left", "right", "right", "right", "right"]
        table_rows = []
        for s in suites:
            cells = [SUITE_NAMES.get(s["suite"], s["suite"]), (str(s["files"]), None)]
            for k in range(3):
                pct = f"{s['avg'][k]:.1f}%"
                cov = f"{s['known'][k]}/{s['scored']} known"
                cells.append((pct, cov))
            table_rows.append(cells)
        draw_grid_table(axt, cols, headers, table_rows, aligns, header_size=7.0,
                        body_size=7.2, row_gap=.118, top=.97)
        axt.text(0, .02, "tree-sitter is the 100% reference where a query exists.\n"
                         "engine %: higher is better; known/scored: coverage, higher = more languages supported.",
                 color=SUB, fontproperties=fp("body", 6.2), va="bottom", linespacing=1.3)
    else:
        axt.text(.5, .5, "no summary", color=SUB, ha="center", va="center",
                 transform=axt.transAxes, fontproperties=fp("body", 10))

    # Bottom row: geomean, binary delta, heap.
    panel_title(fig, .07, .398, "Crayon speedup factor (higher = crayon faster)", size=11.5)
    axg = panel_axes(fig, (.11, .135, .19, .20), grid_axis="x")
    gm = speed.get("geomean_crayon_over_engine") or []
    overlap = speed.get("overlap_files") or []
    gm_engines = [(NAMES[i], gm[i], overlap[i] if i < len(overlap) else 0)
                  for i in (1, 2, 3) if i < len(gm) and gm[i] > 0]
    if gm_engines:
        ypos = np.arange(len(gm_engines))[::-1]
        vals = [v for _, v, _ in gm_engines]
        axg.barh(ypos, vals, height=.5, color=[COLORS[n] for n, _, _ in gm_engines], zorder=3)
        axg.set_xscale("log")
        axg.set_xlim(.8, max(vals) * 5)
        for yi, (name, val, files) in zip(ypos, gm_engines):
            axg.text(val * 1.18, yi, f"{val:.2f}x", color=TXT, va="center",
                     fontproperties=fp("bold", 7.5))
        axg.set_yticks(ypos)
        axg.set_yticklabels([f"{n}" for n, _, _ in gm_engines],
                            fontproperties=fp("body", 8), color=TXT)
        axg.set_xticks([1, 10, 100, 1000])
        axg.set_xticklabels(["1x", "10x", "100x", "1000x"])
        axg.xaxis.set_minor_formatter(NullFormatter())
        style_ax_ticks(axg, "x", 6.8)
        axg.set_xlabel(f"engine ns / crayon ns over {gm_engines[0][2]} files \u00b7 >1x means crayon is faster",
                       fontproperties=fp("body", 6.8), color=SUB, labelpad=3)
    else:
        axg.text(.5, .5, "no overlap data", color=SUB, ha="center", va="center",
                 transform=axg.transAxes, fontproperties=fp("body", 9))

    panel_title(fig, .355, .398, "Stripped binary delta (lower is better)", size=11.5)
    axb = panel_axes(fig, (.395, .135, .205, .20), grid_axis="x")
    if deltas:
        order = [n for n in NAMES if n in deltas and deltas[n] > 0]
        yb = np.arange(len(order))[::-1]
        vals = [deltas[n] / 1024.0 for n in order]
        axb.barh(yb, vals, height=.45, color=[COLORS[n] for n in order], zorder=3)
        axb.set_xscale("log")
        axb.set_xlim(80, max(vals) * 8)
        for yi, v in zip(yb, vals):
            axb.text(v * 1.18, yi, f"{v:,.0f} KB", color=TXT, va="center",
                     fontproperties=fp("bold", 7.2))
        axb.set_yticks(yb)
        axb.set_yticklabels(order, fontproperties=fp("body", 7.8), color=TXT)
        axb.set_xticks([100, 1000, 10000, 100000])
        axb.set_xticklabels(["100 KB", "1 MB", "10 MB", "100 MB"])
        axb.set_xlabel("smaller is better", fontproperties=fp("body", 6.8), color=SUB, labelpad=3)
        axb.xaxis.set_minor_formatter(NullFormatter())
        style_ax_ticks(axb, "x", 6.5)
    else:
        axb.text(.5, .5, "no footprint", color=SUB, ha="center", va="center",
                 transform=axb.transAxes, fontproperties=fp("body", 9))

    panel_title(fig, .65, .398, "Retained heap, main suite (lower is better)", size=11.5)
    ft(fig, .65, .382, "tree-sitter: n/a (per-document parse)", kind="body", size=7.2, color=SUB)
    axh = panel_axes(fig, (.695, .135, .265, .20), grid_axis="x")
    if heaps:
        order = [n for n in NAMES if n in heaps and heaps[n] > 0]
        yh = np.arange(len(order))[::-1]
        vals = [float(heaps[n]) for n in order]
        axh.barh(yh, vals, height=.45, color=[COLORS[n] for n in order], zorder=3)
        axh.set_xscale("log")
        axh.set_xlim(1000, max(vals) * 8)
        for yi, v in zip(yh, vals):
            axh.text(v * 1.18, yi, fmt_bytes(v), color=TXT, va="center",
                     fontproperties=fp("bold", 7.2))
        axh.set_yticks(yh)
        axh.set_yticklabels(order, fontproperties=fp("body", 7.8), color=TXT)
        axh.set_xticks([10000, 100000, 1000000])
        axh.set_xticklabels(["10 KB", "100 KB", "1 MB"])
        axh.xaxis.set_minor_formatter(NullFormatter())
        style_ax_ticks(axh, "x", 6.5)
        axh.set_xlabel("smaller is better", fontproperties=fp("body", 6.8), color=SUB, labelpad=3)
    else:
        axh.text(.5, .5, "no heap data", color=SUB, ha="center", va="center",
                 transform=axh.transAxes, fontproperties=fp("body", 9))

    corpus_txt = ", ".join(f"{k} {v}" for k, v in sorted(corpus.items()) if v)
    footer(
        fig,
        "Source: bench/results/bench.json and footprint.json from ./run.sh all. "
        "Accuracy is per-byte token agreement over non-whitespace bytes against gotreesitter v0.59.0 "
        "highlight queries (tree-sitter is the reference; unsupported engines score 0 and are shown "
        "as known/scored). Speed is ns per line at GOMAXPROCS=1; footprint is stripped binary delta "
        "from go build -trimpath -ldflags=\"-s -w\" minus an empty binary; retained heap is HeapAlloc "
        "delta after the main suite with runtime.KeepAlive. Corpus files: "
        f"{corpus_txt}. Queried {meta.get('time', 'unknown')}.",
        width=190,
    )
    fig.savefig(out, facecolor=BG)
    print("chart: wrote", out)


# --------------------------------------------------------------------------
# Image 2: speed and allocations
# --------------------------------------------------------------------------
def render_speed(bench, out):
    meta = bench.get("meta", {})
    speed = bench.get("speed") or {}
    rows = speed.get("rows") or []
    runs = meta.get("runs", "?")
    fig = make_fig(10.2)
    ft(fig, .04, .965, "crayon speed", kind="title", size=25)
    ft(fig, .04, .928,
       f"Nanoseconds per line on the main {len(rows)}-file corpus \u00b7 GOMAXPROCS=1 \u00b7 "
       f"median of {runs} samples \u00b7 log scale, lower is better \u00b7 allocations measured separately",
       kind="body", size=11, color=SUB, va="top")

    panel_title(fig, .07, .875, "Speed by language (lower is better)")
    if rows:
        ax = panel_axes(fig, (.135, .375, .80, .45), grid_axis="x")
        labels = [r["file"] for r in rows]
        y = np.arange(len(labels))[::-1]
        h = .19
        offsets = {"crayon": -1.5 * h, "glint": -.5 * h, "chroma": .5 * h, "tree-sitter": 1.5 * h}
        for name, idx in [("tree-sitter", 3), ("chroma", 2), ("glint", 1), ("crayon", 0)]:
            vals = [r["ns_per_line"][idx] if r["known"][idx] else 0 for r in rows]
            ax.barh(y + offsets[name], np.maximum(vals, .1), height=h, color=COLORS[name],
                    label=name, zorder=3)
        ratio_x = 4.8e5
        ax.text(ratio_x, y[0] + .85, "glint / crayon (>1x = crayon faster)", color=SUB, ha="right", va="bottom",
                fontproperties=fp("body", 7.0))
        for yi, r in zip(y, rows):
            c, g = r["ns_per_line"][0], r["ns_per_line"][1]
            if r["known"][0] and r["known"][1] and c > 0 and g > 0:
                ax.text(ratio_x, yi, f"{g / c:.2f}x", color=MALIBU, ha="right", va="center",
                        fontproperties=fp("bold", 7.8))
        ax.set_xscale("log")
        ax.set_xlim(10, 7e5)
        ax.set_xticks([10, 100, 1000, 10000, 100000])
        ax.set_xticklabels(["10", "100", "1k", "10k", "100k"])
        ax.xaxis.set_minor_formatter(NullFormatter())
        ax.set_yticks(y)
        ax.set_yticklabels(labels, fontproperties=fp("body", 8.6), color=TXT)
        style_ax_ticks(ax, "x", 8)
        ax.set_xlabel("nanoseconds per line, log scale (lower is better)",
                      fontproperties=fp("body", 8.2), color=SUB, labelpad=5)
        chart_legend(ax, loc="lower left", bbox_to_anchor=(0, 1.01), ncol=4, size=9.2)
    else:
        ax = panel_axes(fig, (.07, .375, .86, .45))
        ax.text(.5, .5, "no speed rows in report", color=SUB, ha="center", va="center",
                transform=ax.transAxes, fontproperties=fp("body", 11))

    # Geomean speedup.
    panel_title(fig, .07, .31, "Geomean speedup vs crayon (higher = crayon faster)", size=11.5)
    axg = panel_axes(fig, (.135, .12, .30, .15), grid_axis="x")
    gm = speed.get("geomean_crayon_over_engine") or []
    overlap = speed.get("overlap_files") or []
    gm_engines = [(NAMES[i], gm[i], overlap[i] if i < len(overlap) else 0)
                  for i in (1, 2, 3) if i < len(gm) and gm[i] > 0]
    if gm_engines:
        ypos = np.arange(len(gm_engines))[::-1]
        vals = [v for _, v, _ in gm_engines]
        axg.barh(ypos, vals, height=.5, color=[COLORS[n] for n, _, _ in gm_engines], zorder=3)
        axg.set_xscale("log")
        axg.set_xlim(.8, max(vals) * 5)
        for yi, (name, val, files) in zip(ypos, gm_engines):
            axg.text(val * 1.18, yi, f"{val:.2f}x  ({files} files)", color=TXT, va="center",
                     fontproperties=fp("bold", 7.6))
        axg.set_yticks(ypos)
        axg.set_yticklabels([n for n, _, _ in gm_engines],
                            fontproperties=fp("body", 8.2), color=TXT)
        axg.set_xticks([1, 10, 100, 1000])
        axg.set_xticklabels(["1x", "10x", "100x", "1000x"])
        axg.xaxis.set_minor_formatter(NullFormatter())
        style_ax_ticks(axg, "x", 7)
    else:
        axg.text(.5, .5, "no overlap data", color=SUB, ha="center", va="center",
                 transform=axg.transAxes, fontproperties=fp("body", 9))

    # Allocations table.
    panel_title(fig, .50, .31, "Allocations per line (lower is better, 0 = none)", size=11.5)
    axt = fig.add_axes((.50, .12, .45, .15))
    axt.set_facecolor(BG)
    axt.axis("off")
    if rows:
        alloc_rows = []
        for k, name in enumerate(NAMES):
            vals = [r["allocs_per_line"][k] for r in rows if r["known"][k]]
            if not vals:
                continue
            mean = float(np.mean(vals))
            mx = float(max(vals))
            zero_n = sum(1 for v in vals if v == 0)
            alloc_rows.append([name, f"{mean:.2f}", f"{mx:.2f}", f"{zero_n}/{len(vals)}"])
        draw_grid_table(
            axt,
            [0.0, .48, .72, .99],
            ["engine", "mean (lower)", "max (lower)", "zero-alloc (more)"],
            alloc_rows,
            ["left", "right", "right", "right"],
            header_size=7.4,
            body_size=8,
            row_gap=.13,
            top=.98,
        )
        axt.text(0, .005,
                 "Lower mean/max is better; more zero-alloc files is better. crayon and glint reuse per-line buffers; chroma and tree-sitter tokenize whole files.",
                 color=SUB, fontproperties=fp("body", 6.5), va="bottom")

    footer(
        fig,
        "Source: bench/results/bench.json (speed report) produced by ./run.sh all. "
        "Warm-up then median of samples at GOMAXPROCS=1; each whole-file tokenizer's time is divided "
        "by the file's line count. Allocations per line come from testing.AllocsPerRun with reused "
        "caller buffers. The right column is glint ns/line divided by crayon ns/line. "
        f"Queried {meta.get('time', 'unknown')}.",
        width=190,
    )
    fig.savefig(out, facecolor=BG)
    print("chart: wrote", out)


# --------------------------------------------------------------------------
# Image 3: accuracy and coverage
# --------------------------------------------------------------------------
def render_accuracy(bench, out):
    meta = bench.get("meta", {})
    acc = bench.get("accuracy") or {}
    rows = acc.get("rows") or []
    summaries = acc.get("summary") or []
    suites = ordered_suites(summaries)
    langs = meta.get("languages", {})
    fig = make_fig(11.2)
    ft(fig, .04, .970, "crayon accuracy and coverage", kind="title", size=25)
    ft(fig, .04, .936,
       "Per-byte agreement over non-whitespace bytes vs gotreesitter v0.59.0 highlight queries\n"
       "query coverage = share of non-whitespace bytes the tree-sitter query actually colors (non-Plain)",
       kind="body", size=10.5, color=SUB, va="top", linespacing=1.45)

    # Accuracy by suite.
    panel_title(fig, .07, .865, "Accuracy by suite (higher is better)")
    if suites:
        ax = panel_axes(fig, (.07, .53, .52, .285))
        x = np.arange(len(suites))
        w = .26
        for k, (name, idx) in enumerate([("crayon", 0), ("glint", 1), ("chroma", 2)]):
            vals = [s["avg"][idx] for s in suites]
            bars = ax.bar(x + (k - 1) * w, vals, width=w, color=COLORS[name], label=name, zorder=3)
            for b, v in zip(bars, vals):
                ax.text(b.get_x() + b.get_width() / 2, v + 2.0, f"{v:.0f}", ha="center",
                        color=TXT, fontproperties=fp("bold", 7.2))
        ax.set_ylim(0, 118)
        ax.set_xlim(-.55, len(suites) - .45)
        ax.set_xticks(x)
        ax.set_xticklabels([
            f"{SUITE_NAMES.get(s['suite'], s['suite'])}\n{s['scored']}/{s['files']} files"
            for s in suites
        ], fontproperties=fp("body", 7.2), color=TXT)
        ax.set_ylabel("per-byte agreement (%) \u00b7 higher is better",
                      fontproperties=fp("body", 8.0), color=SUB, labelpad=5)
        style_ax_ticks(ax, "y", 7.2)
        chart_legend(ax, loc="lower left", bbox_to_anchor=(0, 1.00), ncol=3, size=8.5)
    else:
        ax = panel_axes(fig, (.07, .56, .52, .27))
        ax.text(.5, .5, "no accuracy summary", color=SUB, ha="center", va="center",
                transform=ax.transAxes, fontproperties=fp("body", 11))

    # Coverage scorecard: known/scored per engine, including tree-sitter.
    panel_title(fig, .625, .865, "Coverage: known / scored (higher is better)", size=11.5)
    axt = fig.add_axes((.625, .53, .34, .285))
    axt.set_facecolor(BG)
    axt.axis("off")
    if suites:
        cols = [0.00, 0.30, 0.53, 0.76, 0.99]
        headers = ["suite", "crayon", "glint", "chroma", "tree-sitter"]
        aligns = ["left", "right", "right", "right", "right"]
        table_rows = []
        for s in suites:
            cells = [SUITE_NAMES.get(s["suite"], s["suite"])]
            for k in range(4):
                pct = 100.0 * s["known"][k] / s["scored"] if s["scored"] else 0.0
                cells.append((f"{pct:.0f}%", f"{s['known'][k]}/{s['scored']}"))
            table_rows.append(cells)
        draw_grid_table(axt, cols, headers, table_rows, aligns, header_size=7.0,
                        body_size=7.3, row_gap=.108, top=.93)
        regs = " \u00b7 ".join(f"{n} {langs.get(n, '?')}" for n in NAMES)
        axt.text(0, .02, "tree-sitter is 100% on scored files.\nRegistry/query counts: " + regs,
                 color=SUB, fontproperties=fp("body", 6.0), va="bottom", linespacing=1.3)
    else:
        axt.text(.5, .5, "no coverage summary", color=SUB, ha="center", va="center",
                 transform=axt.transAxes, fontproperties=fp("body", 10))

    # Scatter: query coverage vs crayon accuracy for corpus rows.
    panel_title(fig, .07, .485, "Query coverage vs crayon accuracy (up and right better)", size=11.5)
    corpus_rows = [r for r in rows if r.get("suite") in ("main", "longtail")]
    if corpus_rows:
        axs = panel_axes(fig, (.075, .118, .345, .33), grid_axis="both")
        suite_colors = {"main": CHARPLE, "longtail": ZEST}
        for suite in ("main", "longtail"):
            vals = [r for r in corpus_rows if r.get("suite") == suite]
            if vals:
                axs.scatter([r.get("ref_nonplain_pct", 0) for r in vals],
                            [r["percent"][0] for r in vals],
                            s=22, color=suite_colors[suite], alpha=.85,
                            edgecolors="none", zorder=3)
        axs.set_xlim(0, 105)
        axs.set_ylim(0, 105)
        axs.set_xlabel("query coverage: reference bytes colored (%) \u00b7 right = more complete oracle\n"
                       "purple: main suite (15 files) \u00b7 zest: long tail (121 files)",
                       fontproperties=fp("body", 7.2), color=SUB, labelpad=4)
        axs.set_ylabel("crayon accuracy (%) \u00b7 up = better",
                       fontproperties=fp("body", 7.6), color=SUB, labelpad=4)
        style_ax_ticks(axs, "x", 7)
        style_ax_ticks(axs, "y", 7)
    else:
        axs = panel_axes(fig, (.075, .118, .345, .33))
        axs.text(.5, .5, "no corpus rows", color=SUB, ha="center", va="center",
                 transform=axs.transAxes, fontproperties=fp("body", 10))

    # Lowest corpus accuracy table.
    panel_title(fig, .46, .485, "Lowest corpus accuracy rows (higher % better)", size=11.5)
    axt2 = fig.add_axes((.46, .118, .52, .33))
    axt2.set_facecolor(BG)
    axt2.axis("off")
    if corpus_rows:
        corpus_rows.sort(key=lambda r: r["percent"][0])
        low = corpus_rows[:12]
        cols = [0.00, 0.16, 0.27, 0.42, 0.60, 0.79, 0.99]
        headers = ["file", "suite", "nonws", "query cov", "crayon", "glint", "chroma"]
        aligns = ["left", "left", "right", "right", "right", "right", "right"]
        table_rows = []
        for r in low:
            known = r.get("known") or [True] * 4
            glint = f"{r['percent'][1]:.1f}%" if known[1] else "n/a"
            chroma = f"{r['percent'][2]:.1f}%" if known[2] else "n/a"
            table_rows.append([
                r.get("file", "")[:15],
                r.get("suite", ""),
                f"{r.get('nonws', 0):,}",
                f"{r.get('ref_nonplain_pct', 0):.1f}%",
                f"{r['percent'][0]:.1f}%",
                glint,
                chroma,
            ])
        draw_grid_table(axt2, cols, headers, table_rows, aligns, header_size=7.1,
                        body_size=7.1, row_gap=.064, top=.95)
        axt2.text(0, .005,
                  "Sorted by crayon agreement (higher engine % is better). Query cov: higher means a more complete reference query.",
                  color=SUB, fontproperties=fp("body", 6.2), va="bottom")

    footer(
        fig,
        "Source: bench/results/bench.json (accuracy report) produced by ./run.sh all. "
        "Accuracy is per-byte agreement between each engine and gotreesitter v0.59.0 highlight queries "
        "over non-whitespace bytes, scored only for files with a tree-sitter grammar and highlight query. "
        "Query coverage is the percentage of non-whitespace bytes that the reference query assigns a "
        "non-Plain class. Higher query coverage makes the reference oracle more trustworthy; low coverage "
        "means a sparse query leaving most tokens Plain, so agreement there reflects the query more than "
        "the lexer. Query coverage is a property of the reference, not a target the engine must match. "
        "Unsupported engines are shown as n/a "
        "in the table and count as 0 in suite averages. "
        f"Queried {meta.get('time', 'unknown')}.",
        width=190,
    )
    fig.savefig(out, facecolor=BG)
    print("chart: wrote", out)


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
    out_dir = os.path.dirname(os.path.abspath(args.out))
    if out_dir:
        os.makedirs(out_dir, exist_ok=True)
    stem, _ = os.path.splitext(args.out)
    render_summary(bench, footprint, args.out)
    render_speed(bench, stem + "_speed.png")
    render_accuracy(bench, stem + "_accuracy.png")


if __name__ == "__main__":
    main()
