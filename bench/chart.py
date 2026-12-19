#!/usr/bin/env python3
"""Render direct-comparison benchmark charts in Charm house style.

Outputs:
  - summary: accuracy by suite, suite scorecard, geomean ns/line, binary size, retained heap, KPI cards
  - <stem>_speed.png: per-language ns/line, exact value table, geomean ns/line, allocations
  - <stem>_accuracy.png: accuracy by suite, coverage scorecard, per-file crayon vs glint scatter, lowest rows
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
except Exception as exc:
    die("matplotlib is required (" + str(exc) + ")")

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
    BG = "#3A3943"; TXT = "#FFFFFF"; SUB = "#BFBCC8"; GRID = "#4D4C57"
    JULEP = "#00FFB2"; MALIBU = "#00A4FF"; CHARPLE = "#6B50FF"; DOLLY = "#FF60FF"
    ZEST = "#E8FE96"; SUNNY = "#FFD60A"; CORAL = "#FF8A5B"; LILAC = "#9D8CFF"; ASH = "#8A8795"

    def fp(kind="body", size=10):
        weight = {"title": "bold", "bold": "bold", "body": "normal"}.get(kind, "normal")
        return fm.FontProperties(size=size, weight=weight)

    def new_fig(h=6.6):
        return plt.figure(figsize=(13, h), dpi=150, facecolor=BG)

    def header(fig, title, sub=None):
        fig.text(.04, .95, title, color=TXT, fontproperties=fp("title", 25), va="top")
        if sub:
            fig.text(.04, .885, sub, color=SUB, fontproperties=fp("body", 13), va="top")

    def new_axes(fig, rect=(.06, .22, .91, .58)):
        ax = fig.add_axes(rect)
        ax.set_facecolor(BG)
        for s in ["top", "right", "left"]:
            ax.spines[s].set_visible(False)
        ax.spines["bottom"].set_color(GRID)
        ax.tick_params(colors=SUB, length=0, labelsize=9)
        ax.grid(axis="y", color=GRID, lw=.8)
        ax.set_axisbelow(True)
        return ax

    def style_ticks(ax):
        for label in ax.get_xticklabels() + ax.get_yticklabels():
            label.set_fontproperties(fp("body", 9))
            label.set_color(SUB)

    def legend(ax, **kw):
        kw.setdefault("frameon", False)
        return ax.legend(labelcolor=TXT, prop=fp("body", 10), **kw)

    def footer(fig, text, width=185):
        import textwrap
        fig.text(.04, .01, "\n".join(textwrap.wrap(text, width)), color=SUB,
                 fontproperties=fp("body", 8), va="bottom", linespacing=1.15)

NAMES = ["crayon", "glint", "chroma", "tree-sitter"]
COLORS = {"crayon": JULEP, "glint": MALIBU, "chroma": LILAC, "tree-sitter": SUNNY}
SUITE_ORDER = ["main", "longtail", "overall", "conformance", "bench", "upstream"]
SUITE_NAMES = {
    "main": "Main", "longtail": "Long tail", "overall": "Overall",
    "conformance": "Conformance", "bench": "Real bench", "upstream": "Upstream tests",
}


def chart_legend(ax, size=9.5, **kw):
    lg = legend(ax, **kw)
    for t in lg.get_texts():
        t.set_fontproperties(fp("body", size))
        t.set_color(TXT)
    return lg


def panel_title(fig, x, y, text, size=12.5):
    fig.text(x, y, text, color=TXT, fontproperties=fp("bold", size), va="top")


def panel_caption(fig, x, y, text, width=90, size=6.0):
    import textwrap
    fig.text(x, y, "\n".join(textwrap.wrap(text, width)), color=SUB,
             fontproperties=fp("body", size), va="top", linespacing=1.16)


def axes_for(fig, rect, grid="y"):
    ax = new_axes(fig, rect)
    if grid == "x":
        ax.grid(False)
        ax.grid(axis="x", color=GRID, lw=.8)
        ax.set_axisbelow(True)
    elif grid == "both":
        ax.grid(axis="x", color=GRID, lw=.8)
        ax.set_axisbelow(True)
    return ax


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


def ordered_suites(summaries):
    by = {s["suite"]: s for s in summaries}
    return [by[s] for s in SUITE_ORDER if s in by]


def draw_table(ax, cols, headers, rows, aligns, header_size=7.4, body_size=7.4,
               top=.96, row_gap=None, note=None, note_size=6.2):
    ax.set_facecolor(BG)
    ax.axis("off")
    ax.set_xlim(0, 1)
    ax.set_ylim(0, 1)
    n = max(len(rows), 1)
    step = row_gap if row_gap is not None else .78 / n
    for cx, head, align in zip(cols, headers, aligns):
        ax.text(cx, top, head, color=SUB, fontproperties=fp("bold", header_size),
                ha=align, va="top")
    for i, row in enumerate(rows):
        yy = top - .11 - i * step
        ax.plot([0, 1], [yy + step * .14, yy + step * .14], color=GRID, lw=.55)
        for cx, cell, align in zip(cols, row, aligns):
            primary, secondary = cell if isinstance(cell, tuple) else (cell, None)
            ax.text(cx, yy, primary, color=TXT, fontproperties=fp("body", body_size),
                    ha=align, va="top")
            if secondary:
                ax.text(cx, yy - step * .38, secondary, color=SUB,
                        fontproperties=fp("body", max(body_size - 1.2, 5.6)),
                        ha=align, va="top")
    if note:
        ax.text(0, .012, note, color=SUB, fontproperties=fp("body", note_size),
                va="bottom", linespacing=1.25)


def draw_suite_chart(fig, rect, suites, ylabel):
    ax = axes_for(fig, rect)
    if not suites:
        ax.text(.5, .5, "no accuracy summary", color=SUB, ha="center", va="center",
                transform=ax.transAxes, fontproperties=fp("body", 10))
        return ax
    x = np.arange(len(suites))
    w = .26
    for k, (name, idx) in enumerate([("crayon", 0), ("glint", 1), ("chroma", 2)]):
        vals = [s["avg"][idx] for s in suites]
        bars = ax.bar(x + (k - 1) * w, vals, width=w, color=COLORS[name], label=name, zorder=3)
        for b, v in zip(bars, vals):
            ax.text(b.get_x() + b.get_width() / 2, v + 2.2, f"{v:.0f}",
                    ha="center", color=TXT, fontproperties=fp("bold", 6.8))
    ax.set_ylim(0, 112)
    ax.set_xlim(-.55, len(suites) - .45)
    ax.set_xticks(x)
    ax.set_xticklabels([
        f"{SUITE_NAMES.get(s['suite'], s['suite'])}\n{s['scored']}/{s['files']}"
        for s in suites
    ], fontproperties=fp("body", 7.0), color=TXT)
    ax.set_ylabel(ylabel, fontproperties=fp("body", 7.6), color=SUB, labelpad=4)
    style_ticks(ax)
    chart_legend(ax, loc="lower left", bbox_to_anchor=(0, 1.00), ncol=3, size=8.2)
    return ax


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

    fig = new_fig(h=10.4)
    header(fig, "crayon benchmark",
           "Same files, same public APIs: accuracy, speed, binary size, retained heap \u00b7 "
           "lower/higher direction labeled on every panel")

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
        fig.text(x0, .805, big, color=color, fontproperties=fp("title", 20), va="baseline")
        fig.text(x0, .780, small, color=SUB, fontproperties=fp("body", 8.0), va="baseline")
    panel_caption(fig, .05, .765,
                  "Card colors: mint = crayon measurements, blue = crayon language count, "
                  "lilac = total fixture files across all benchmark suites.",
                  width=150, size=5.8)

    # Row 1: accuracy + scorecard.
    panel_title(fig, .07, .72, "Accuracy by suite (higher is better)")
    draw_suite_chart(fig, (.07, .45, .52, .21), suites,
                     "per-byte agreement with tree-sitter (%) \u00b7 higher is better")
    panel_caption(fig, .07, .405,
                  "Per-byte agreement vs gotreesitter v0.59.0 highlight queries (higher is better). "
                  "Suites in bench/testdata: main 15 hand-written samples, longtail 129 language "
                  "samples, overall both, conformance 21 multi-feature fixtures, real bench 11 "
                  "vscode-textmate/syntect files, upstream tests 227 tree-sitter/nvim/Sublime "
                  "assertion fixtures. Colors: mint=crayon, blue=glint, lilac=chroma.",
                  width=128, size=5.2)

    panel_title(fig, .64, .72, "Suite scorecard (higher is better)")
    axt = fig.add_axes((.64, .45, .32, .21))
    if suites:
        cols = [0.00, 0.17, 0.43, 0.68, 0.92]
        headers = ["suite", "files", "crayon", "glint", "chroma"]
        aligns = ["left", "right", "right", "right", "right"]
        table_rows = []
        for s in suites:
            cells = [SUITE_NAMES.get(s["suite"], s["suite"]), str(s["files"])]
            for k in range(3):
                cells.append((f"{s['avg'][k]:.1f}%", f"{s['known'][k]}/{s['scored']} known"))
            table_rows.append(cells)
        draw_table(axt, cols, headers, table_rows, aligns, header_size=6.8,
                   body_size=7.0, row_gap=.112, top=.97,
                   note="tree-sitter = 100% reference where a query exists.\n"
                        "known/scored = engine file coverage; higher is better.",
                   note_size=5.9)
        panel_caption(fig, .64, .405,
                      "Cells: mean accuracy + known/scored file coverage per engine; unsupported "
                      "engines count 0 in averages. Same bench/testdata suites as left chart.",
                      width=62, size=5.2)
    else:
        axt.axis("off")

    # Row 2: geomean speed, binary size, heap.
    panel_title(fig, .07, .375, "Geomean ns/line (lower is better)", size=11.2)
    axg = axes_for(fig, (.13, .18, .19, .145), grid="x")
    if rows:
        gm_vals = []
        for idx, name in enumerate(NAMES):
            vals = [r["ns_per_line"][idx] for r in rows if r["known"][idx] and r["ns_per_line"][idx] > 0]
            if vals:
                gm_vals.append((name, float(np.exp(np.mean(np.log(vals))))))
        yp = np.arange(len(gm_vals))[::-1]
        vals = [v for _, v in gm_vals]
        axg.barh(yp, vals, height=.5, color=[COLORS[n] for n, _ in gm_vals], zorder=3)
        axg.set_xscale("log")
        axg.set_xlim(10, max(vals) * 8)
        for yi, v in zip(yp, vals):
            axg.text(v * 1.16, yi, f"{v:,.1f}", color=TXT, va="center",
                     fontproperties=fp("bold", 7.2))
        axg.set_yticks(yp)
        axg.set_yticklabels([n for n, _ in gm_vals], fontproperties=fp("body", 7.6), color=TXT)
        axg.set_xticks([10, 100, 1000, 10000, 100000])
        axg.set_xticklabels(["10", "100", "1k", "10k", "100k"])
        axg.xaxis.set_minor_formatter(NullFormatter())
        style_ticks(axg)
        axg.set_xlabel("ns/line (log scale)", fontproperties=fp("body", 7), color=SUB, labelpad=2)
        panel_caption(fig, .06, .13,
                      "Speed test: median ns/line scanning the 15 main-suite files via each public API "
                      "at GOMAXPROCS=1; lower is better. Bars: mint=crayon, blue=glint, lilac=chroma, "
                      "yellow=tree-sitter.",
                      width=48, size=5.5)
    else:
        axg.text(.5, .5, "no speed rows", color=SUB, ha="center", va="center",
                 transform=axg.transAxes, fontproperties=fp("body", 9))

    panel_title(fig, .37, .375, "Stripped binary (lower is better)", size=11.2)
    axb = axes_for(fig, (.43, .18, .19, .145), grid="x")
    if deltas:
        order = [n for n in NAMES if n in deltas and deltas[n] > 0]
        yb = np.arange(len(order))[::-1]
        vals = [deltas[n] / 1024.0 for n in order]
        axb.barh(yb, vals, height=.45, color=[COLORS[n] for n in order], zorder=3)
        axb.set_xscale("log")
        axb.set_xlim(80, max(vals) * 10)
        for yi, v in zip(yb, vals):
            axb.text(v * 1.16, yi, f"{v:,.0f} KB", color=TXT, va="center",
                     fontproperties=fp("bold", 7.0))
        axb.set_yticks(yb)
        axb.set_yticklabels(order, fontproperties=fp("body", 7.6), color=TXT)
        axb.set_xticks([100, 1000, 10000, 100000])
        axb.set_xticklabels(["100 KB", "1 MB", "10 MB", "100 MB"])
        axb.xaxis.set_minor_formatter(NullFormatter())
        style_ticks(axb)
        panel_caption(fig, .36, .13,
                      "Footprint test: stripped binary delta (detect+tokenize probe minus empty Go "
                      "program; -trimpath -ldflags='-s -w', CGO_ENABLED=0); lower is better. "
                      "Bars same engine colors: mint=crayon, blue=glint, lilac=chroma, yellow=tree-sitter.",
                      width=50, size=5.5)
    else:
        axb.text(.5, .5, "no footprint", color=SUB, ha="center", va="center",
                 transform=axb.transAxes, fontproperties=fp("body", 9))

    panel_title(fig, .67, .375, "Retained heap (lower is better)", size=11.2)
    fig.text(.67, .358, "tree-sitter: n/a (parse trees per document)", color=SUB,
             fontproperties=fp("body", 6.6), va="top")
    axh = axes_for(fig, (.73, .18, .22, .145), grid="x")
    if heaps:
        order = [n for n in NAMES if n in heaps and heaps[n] > 0]
        yh = np.arange(len(order))[::-1]
        vals = [float(heaps[n]) for n in order]
        axh.barh(yh, vals, height=.45, color=[COLORS[n] for n in order], zorder=3)
        axh.set_xscale("log")
        axh.set_xlim(1000, max(vals) * 10)
        for yi, v in zip(yh, vals):
            axh.text(v * 1.16, yi, fmt_bytes(v), color=TXT, va="center",
                     fontproperties=fp("bold", 7.0))
        axh.set_yticks(yh)
        axh.set_yticklabels(order, fontproperties=fp("body", 7.6), color=TXT)
        axh.set_xticks([10000, 100000, 1000000])
        axh.set_xticklabels(["10 KB", "100 KB", "1 MB"])
        axh.xaxis.minorticks_off()
        axh.xaxis.set_minor_formatter(NullFormatter())
        style_ticks(axh)
        panel_caption(fig, .66, .13,
                      "Heap test: retained HeapAlloc after warming the main suite in a fresh process "
                      "(GC, FreeOSMemory, GC); lower is better. Bars: mint=crayon, blue=glint, "
                      "lilac=chroma, yellow=tree-sitter.",
                      width=52, size=5.5)
    else:
        axh.text(.5, .5, "no heap data", color=SUB, ha="center", va="center",
                 transform=axh.transAxes, fontproperties=fp("body", 9))

    footer(
        fig,
        "Data: bench/results/bench.json + bench/results/footprint.json on the pinned bench/testdata "
        "corpus (main, longtail, conformance, upstream tests; bench/go.mod pins engine versions). "
        "Accuracy = matching non-whitespace bytes / non-whitespace bytes vs gotreesitter v0.59.0 "
        "highlight queries, 13 coarse classes. Speed = median ns/line on the 15 main samples at "
        "GOMAXPROCS=1. Footprint = stripped probe binary minus empty binary; heap = retained HeapAlloc "
        f"after main-suite warm-up. Queried {meta.get('time', 'unknown')}.",
        width=190,
    )
    fig.savefig(out, facecolor=BG)
    print("chart: wrote", out)


def render_speed(bench, out):
    meta = bench.get("meta", {})
    speed = bench.get("speed") or {}
    rows = speed.get("rows") or []
    runs = meta.get("runs", "?")
    fig = new_fig(h=10.0)
    header(fig, "crayon speed",
           f"Median ns per line on the 15 main-corpus files \u00b7 GOMAXPROCS=1 \u00b7 median of {runs} "
           "samples \u00b7 lower is better")

    panel_title(fig, .07, .81, "Speed by language (lower is better)")
    if rows:
        ax = axes_for(fig, (.115, .46, .45, .28), grid="x")
        labels = [r["file"] for r in rows]
        y = np.arange(len(labels))[::-1]
        h = .19
        offsets = {"crayon": -1.5 * h, "glint": -.5 * h, "chroma": .5 * h, "tree-sitter": 1.5 * h}
        for name, idx in [("tree-sitter", 3), ("chroma", 2), ("glint", 1), ("crayon", 0)]:
            vals = [r["ns_per_line"][idx] if r["known"][idx] else 0 for r in rows]
            ax.barh(y + offsets[name], np.maximum(vals, .1), height=h, color=COLORS[name],
                    label=name, zorder=3)
        ax.set_xscale("log")
        ax.set_xlim(10, 2e5)
        ax.set_xticks([10, 100, 1000, 10000, 100000])
        ax.set_xticklabels(["10", "100", "1k", "10k", "100k"])
        ax.xaxis.set_minor_formatter(NullFormatter())
        ax.set_yticks(y)
        ax.set_yticklabels(labels, fontproperties=fp("body", 7.6), color=TXT)
        style_ticks(ax)
        ax.set_xlabel("ns per line (log scale, lower is better)",
                      fontproperties=fp("body", 7.6), color=SUB, labelpad=3)
        chart_legend(ax, loc="lower left", bbox_to_anchor=(0, 1.00), ncol=4, size=8.2)
        panel_caption(fig, .06, .405,
                      "Main suite: 15 hand-written files in bench/testdata/corpus/main (sample.c, "
                      ".cpp, .css, .go, .html, .java, .js, .json, .md, .py, .rs, .sh, .toml, .ts, "
                      ".yaml). Median ns/line scanning each file via each public API at GOMAXPROCS=1. "
                      "Colors: mint=crayon, blue=glint, lilac=chroma, yellow=tree-sitter.",
                      width=94, size=5.5)

        panel_title(fig, .60, .81, "Exact ns/line and fastest engine", size=11.5)
        axt = fig.add_axes((.60, .46, .37, .28))
        table_rows = []
        for r in rows:
            known = r["known"]
            vals = [f"{r['ns_per_line'][i]:,.1f}" if known[i] else "n/a" for i in range(4)]
            best_i = min((i for i in range(4) if known[i] and r["ns_per_line"][i] > 0),
                         key=lambda i: r["ns_per_line"][i], default=-1)
            best = NAMES[best_i] if best_i >= 0 else "n/a"
            table_rows.append([r["file"][:13]] + vals + [best])
        draw_table(
            axt,
            [0.00, 0.28, 0.43, 0.58, 0.76, 0.99],
            ["file", "crayon", "glint", "chroma", "tree-sit.", "fastest"],
            table_rows,
            ["left", "right", "right", "right", "right", "right"],
            header_size=6.6, body_size=6.7, row_gap=.058, top=.98,
        )
        panel_caption(fig, .60, .405,
                      "Each row is one main-corpus file; fastest = lowest ns/line among engines that "
                      "support that language; n/a = engine lacks language. Same engine colors as "
                      "the chart: mint=crayon, blue=glint, lilac=chroma, yellow=tree-sitter.",
                      width=68, size=5.5)

        panel_title(fig, .07, .345, "Geomean ns per line (lower is better)", size=11.5)
        axg = axes_for(fig, (.115, .185, .34, .125), grid="x")
        gm_vals = []
        for idx, name in enumerate(NAMES):
            vals = [r["ns_per_line"][idx] for r in rows if r["known"][idx] and r["ns_per_line"][idx] > 0]
            if vals:
                gm_vals.append((name, float(np.exp(np.mean(np.log(vals))))))
        yp = np.arange(len(gm_vals))[::-1]
        vals = [v for _, v in gm_vals]
        axg.barh(yp, vals, height=.5, color=[COLORS[n] for n, _ in gm_vals], zorder=3)
        axg.set_xscale("log")
        axg.set_xlim(10, max(vals) * 8)
        for yi, v in zip(yp, vals):
            axg.text(v * 1.16, yi, f"{v:,.1f} ns", color=TXT, va="center",
                     fontproperties=fp("bold", 7.2))
        axg.set_yticks(yp)
        axg.set_yticklabels([n for n, _ in gm_vals], fontproperties=fp("body", 7.6), color=TXT)
        axg.set_xticks([10, 100, 1000, 10000, 100000])
        axg.set_xticklabels(["10", "100", "1k", "10k", "100k"])
        axg.xaxis.set_minor_formatter(NullFormatter())
        style_ticks(axg)
        panel_caption(fig, .06, .14,
                      "Geometric mean of per-file ns/line over the 15 main samples; lower is better. "
                      "Method: warm-up, calibrated batch, median sample at GOMAXPROCS=1. Line scanners "
                      "(crayon, glint) scan line by line; whole-file tokenizers (chroma, tree-sitter) "
                      "divide file time by line count. Bars: mint=crayon, blue=glint, lilac=chroma, "
                      "yellow=tree-sitter.",
                      width=52, size=5.5)

        panel_title(fig, .53, .345, "Allocations per line (lower is better; 0 = none)", size=11.5)
        axt2 = fig.add_axes((.53, .185, .44, .125))
        alloc_rows = []
        for k, name in enumerate(NAMES):
            vals = [r["allocs_per_line"][k] for r in rows if r["known"][k]]
            if not vals:
                continue
            zero_n = sum(1 for v in vals if v == 0)
            alloc_rows.append([name, f"{np.mean(vals):.2f}", f"{max(vals):.2f}", f"{zero_n}/{len(vals)}"])
        draw_table(
            axt2,
            [0.0, .48, .70, .99],
            ["engine", "mean allocs/line", "max allocs/line", "zero-alloc files"],
            alloc_rows,
            ["left", "right", "right", "right"],
            header_size=6.9, body_size=7.2, row_gap=.125, top=.98,
            note="crayon and glint reuse per-line buffers; chroma and tree-sitter tokenize whole files.",
            note_size=6.0,
        )
        panel_caption(fig, .53, .14,
                      "Steady-state allocations per line from testing.AllocsPerRun(10) with reused "
                      "caller buffers and scanner state; zero-alloc files = files reporting 0.00 "
                      "allocations per line. Same main-corpus samples; lower is better.",
                      width=66, size=5.5)
    else:
        ax = axes_for(fig, (.07, .47, .86, .31))
        ax.text(.5, .5, "no speed rows in report", color=SUB, ha="center", va="center",
                transform=ax.transAxes, fontproperties=fp("body", 11))

    footer(
        fig,
        "Data: bench/results/bench.json (speed report). Corpus: 15 hand-written samples in "
        "bench/testdata/corpus/main. Method: each engine's public API scans or tokenizes the same "
        "text; one warm-up, calibrated batch, median of samples, GOMAXPROCS=1; allocations via "
        "testing.AllocsPerRun(10) with reused buffers; whole-file tokenizers report file time divided "
        "by line count; unsupported languages are n/a and excluded from geomean. "
        f"Queried {meta.get('time', 'unknown')}.",
        width=190,
    )
    fig.savefig(out, facecolor=BG)
    print("chart: wrote", out)


def render_accuracy(bench, out):
    meta = bench.get("meta", {})
    acc = bench.get("accuracy") or {}
    rows = acc.get("rows") or []
    summaries = acc.get("summary") or []
    suites = ordered_suites(summaries)
    langs = meta.get("languages", {})
    fig = new_fig(h=10.4)
    header(fig, "crayon accuracy",
           "Per-byte class agreement vs gotreesitter v0.59.0 highlight queries \u00b7 higher is better\n"
           "query coverage = reference bytes colored (non-Plain); higher = more complete oracle, not an engine target")

    panel_title(fig, .07, .80, "Accuracy by suite (higher is better)")
    draw_suite_chart(fig, (.07, .50, .52, .23), suites,
                     "per-byte agreement (%) \u00b7 higher is better")
    panel_caption(fig, .07, .44,
                  "Test: per-byte token-class agreement vs gotreesitter v0.59.0 highlight queries over "
                  "non-whitespace bytes. Suites from bench/testdata: main = 15 hand-written samples; "
                  "longtail = 129 remaining-language samples; overall = main+longtail; conformance = "
                  "21 multi-feature fixtures; real bench = 11 vscode-textmate/syntect files; upstream "
                  "tests = 227 tree-sitter/nvim/Sublime assertion fixtures. "
                  "Colors: mint=crayon, blue=glint, lilac=chroma.",
                  width=110, size=5.5)

    panel_title(fig, .64, .80, "Coverage: known / scored (higher is better)", size=11.5)
    axt = fig.add_axes((.64, .50, .32, .23))
    if suites:
        cols = [0.00, 0.28, 0.50, 0.73, 0.96]
        headers = ["suite", "crayon", "glint", "chroma", "tree-sitter"]
        aligns = ["left", "right", "right", "right", "right"]
        table_rows = []
        for s in suites:
            cells = [SUITE_NAMES.get(s["suite"], s["suite"])]
            for k in range(4):
                pct = 100.0 * s["known"][k] / s["scored"] if s["scored"] else 0.0
                cells.append((f"{pct:.0f}%", f"{s['known'][k]}/{s['scored']}"))
            table_rows.append(cells)
        regs = " \u00b7 ".join(f"{n} {langs.get(n, '?')}" for n in NAMES)
        draw_table(axt, cols, headers, table_rows, aligns, header_size=6.7,
                   body_size=7.0, row_gap=.105, top=.95,
                   note="Known/scored = share of scored files each engine recognizes.\n"
                        "Language registry counts: " + regs,
                   note_size=5.8)
        panel_caption(fig, .64, .44,
                      "Cells show known/scored file coverage per engine; tree-sitter covers every "
                      "scored file by construction. Corpora: bench/testdata.",
                      width=58, size=5.5)
    else:
        axt.axis("off")

    corpus_rows = [r for r in rows if r.get("suite") in ("main", "longtail")]
    panel_title(fig, .07, .395, "Crayon vs glint accuracy per file (higher is better)",
                size=11.5)
    if corpus_rows:
        both = [r for r in corpus_rows if r["known"][0] and r["known"][1]]
        axs = axes_for(fig, (.075, .18, .35, .18), grid="both")
        axs.plot([0, 100], [0, 100], color=SUB, lw=.9, ls="--", zorder=1)
        suite_colors = {"main": CHARPLE, "longtail": ZEST}
        for suite in ("main", "longtail"):
            pts = [r for r in both if r.get("suite") == suite]
            if pts:
                axs.scatter([r["percent"][1] for r in pts], [r["percent"][0] for r in pts],
                            s=20, color=suite_colors[suite], alpha=.85, edgecolors="none", zorder=3)
        higher = sum(1 for r in both if r["percent"][0] > r["percent"][1])
        lower = sum(1 for r in both if r["percent"][0] < r["percent"][1])
        tie = len(both) - higher - lower
        axs.set_xlim(0, 105)
        axs.set_ylim(0, 105)
        axs.set_xlabel("glint accuracy (%) \u00b7 higher is better",
                       fontproperties=fp("body", 7.0), color=SUB, labelpad=3)
        axs.set_ylabel("crayon accuracy (%) \u00b7 higher is better",
                       fontproperties=fp("body", 7.2), color=SUB, labelpad=3)
        style_ticks(axs)
        panel_caption(fig, .07, .14,
                      "Per-file accuracy on scored main and longtail files (bench/testdata/corpus). "
                      "Purple dots = main samples; lime/zest dots = longtail samples; dashed diagonal = "
                      f"tie; above = crayon higher, below = glint higher. Crayon higher on {higher} "
                      f"files, glint higher on {lower}, tie {tie}.",
                      width=68, size=5.5)
    else:
        axs = axes_for(fig, (.075, .18, .35, .18))

    panel_title(fig, .46, .395, "Lowest corpus accuracy rows (higher is better)", size=11.5)
    axt2 = fig.add_axes((.46, .18, .52, .18))
    if corpus_rows:
        low = sorted(corpus_rows, key=lambda r: r["percent"][0])[:12]
        cols = [0.00, 0.16, 0.27, 0.42, 0.60, 0.79, 0.99]
        headers = ["file", "suite", "nonws", "query cov", "crayon", "glint", "chroma"]
        aligns = ["left", "left", "right", "right", "right", "right", "right"]
        table_rows = []
        for r in low:
            known = r.get("known") or [True] * 4
            glint = f"{r['percent'][1]:.1f}%" if known[1] else "n/a"
            chroma = f"{r['percent'][2]:.1f}%" if known[2] else "n/a"
            table_rows.append([
                r.get("file", "")[:15], r.get("suite", ""), f"{r.get('nonws', 0):,}",
                f"{r.get('ref_nonplain_pct', 0):.1f}%",
                f"{r['percent'][0]:.1f}%", glint, chroma,
            ])
        draw_table(
            axt2, cols, headers, table_rows, aligns, header_size=6.8, body_size=6.8,
            row_gap=.060, top=.97,
            note="Sorted by crayon % (higher is better). query cov: higher = more complete reference query.",
            note_size=6.0,
        )
        panel_caption(fig, .46, .14,
                      "Twelve lowest main+longtail files by crayon accuracy. nonws = non-whitespace "
                      "bytes; query cov = share colored by the gotreesitter reference query (oracle "
                      "completeness, not an engine target); n/a = engine lacks language; all numbers are "
                      "per-byte agreement.",
                      width=78, size=5.5)
    else:
        axt2.axis("off")

    footer(
        fig,
        "Data: bench/results/bench.json (accuracy report). Test: every non-whitespace byte is mapped "
        "to one of 13 coarse classes for each engine and the reference (gotreesitter v0.59.0 highlight "
        "queries); score = matching bytes / non-whitespace bytes. Rollups: Key/Property->Attribute, "
        "Directive/Attribute->Directive, Punct/Operator->Operator, Number/Constant/Boolean->Number, "
        "String/Escape/Regex->String, Comment/Doc->Comment. Files need a tree-sitter grammar+query; "
        "unsupported engines are n/a and count 0. Query coverage is reference non-Plain bytes (oracle "
        "completeness, not an engine target); low-coverage rows are reported separately. Corpora: "
        "bench/testdata/{corpus,conformance,upstream}. "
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
        die("missing " + args.bench + "; generate a benchmark report first")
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
