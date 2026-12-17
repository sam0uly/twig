#!/usr/bin/env python3
"""Render direct-comparison crayon benchmark charts in Charm house style.

Outputs three PNGs derived from --out (default results/crayon_benchmark.png):
  - summary: accuracy by suite, suite scorecard, geomean ns/line, binary size,
    retained heap, KPI cards
  - <stem>_speed.png: per-language ns/line for all four engines, exact value
    table, geomean ns/line, allocation table
  - <stem>_accuracy.png: accuracy by suite, engine coverage table, per-file
    crayon vs glint accuracy scatter, lowest corpus rows table

Uses the charm-charts skill module (Charmtone palette, Charmform fonts,
new_fig/header/new_axes/style_ticks/legend/footer) when available; falls back
to the same palette with matplotlib defaults.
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
               top=.96, row_gap=None, note=None, note_size=6.4):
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
        yy = top - .13 - i * step
        ax.plot([0, 1], [yy + step * .14, yy + step * .14], color=GRID, lw=.55)
        for cx, cell, align in zip(cols, row, aligns):
            primary, secondary = cell if isinstance(cell, tuple) else (cell, None)
            ax.text(cx, yy, primary, color=TXT, fontproperties=fp("body", body_size),
                    ha=align, va="top")
            if secondary:
                ax.text(cx, yy - step * .40, secondary, color=SUB,
                        fontproperties=fp("body", max(body_size - 1.2, 5.8)),
                        ha=align, va="top")
    if note:
        ax.text(0, .015, note, color=SUB, fontproperties=fp("body", note_size),
                va="bottom", linespacing=1.3)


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

    fig = new_fig(h=10.2)
    header(fig, "crayon benchmark",
           "Direct comparison of crayon, glint, chroma, and tree-sitter on the same files \u00b7 "
           "accuracy, speed, binary size, and retained heap")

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
        fig.text(x0, .822, big, color=color, fontproperties=fp("title", 20), va="baseline")
        fig.text(x0, .799, small, color=SUB, fontproperties=fp("body", 8.3), va="baseline")

    # Accuracy by suite.
    panel_title(fig, .07, .762, "Accuracy by suite (higher is better)")
    if suites:
        ax = axes_for(fig, (.07, .445, .52, .25))
        x = np.arange(len(suites))
        w = .26
        for k, (name, idx) in enumerate([("crayon", 0), ("glint", 1), ("chroma", 2)]):
            vals = [s["avg"][idx] for s in suites]
            bars = ax.bar(x + (k - 1) * w, vals, width=w, color=COLORS[name], label=name, zorder=3)
            for b, v in zip(bars, vals):
                ax.text(b.get_x() + b.get_width() / 2, v + 2.2, f"{v:.0f}",
                        ha="center", color=TXT, fontproperties=fp("bold", 7.2))
        ax.set_ylim(0, 118)
        ax.set_xlim(-.55, len(suites) - .45)
        ax.set_xticks(x)
        ax.set_xticklabels([
            f"{SUITE_NAMES.get(s['suite'], s['suite'])}\n{s['scored']}/{s['files']} files"
            for s in suites
        ], fontproperties=fp("body", 7.2), color=TXT)
        ax.set_ylabel("per-byte agreement with tree-sitter (%) \u00b7 higher is better",
                      fontproperties=fp("body", 7.8), color=SUB, labelpad=5)
        style_ticks(ax)
        chart_legend(ax, loc="lower left", bbox_to_anchor=(0, 1.00), ncol=3, size=8.4)
    else:
        ax = axes_for(fig, (.07, .445, .52, .25))
        ax.text(.5, .5, "no accuracy summary", color=SUB, ha="center", va="center",
                transform=ax.transAxes, fontproperties=fp("body", 10))

    # Suite scorecard (direct accuracy + coverage).
    panel_title(fig, .625, .762, "Suite scorecard (higher is better)")
    axt = fig.add_axes((.625, .445, .35, .25))
    if suites:
        cols = [0.00, 0.22, 0.47, 0.70, 0.95]
        headers = ["suite", "files", "crayon", "glint", "chroma"]
        aligns = ["left", "right", "right", "right", "right"]
        table_rows = []
        for s in suites:
            cells = [SUITE_NAMES.get(s["suite"], s["suite"]), str(s["files"])]
            for k in range(3):
                cells.append((f"{s['avg'][k]:.1f}%", f"{s['known'][k]}/{s['scored']} known"))
            table_rows.append(cells)
        draw_table(axt, cols, headers, table_rows, aligns, header_size=7.0,
                   body_size=7.2, row_gap=.118, top=.97,
                   note="tree-sitter is the 100% reference where a query exists.\n"
                        "known/scored: file coverage per engine, higher is better.",
                   note_size=6.1)
    else:
        axt.axis("off")

    # Bottom row: direct geomean ns/line, binary delta, heap (all absolute values).
    panel_title(fig, .07, .398, "Geomean ns/line (lower is better)", size=11.2)
    axg = axes_for(fig, (.12, .135, .19, .195), grid="x")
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
                     fontproperties=fp("bold", 7.4))
        axg.set_yticks(yp)
        axg.set_yticklabels([n for n, _ in gm_vals], fontproperties=fp("body", 7.8), color=TXT)
        axg.set_xticks([10, 100, 1000, 10000, 100000])
        axg.set_xticklabels(["10", "100", "1k", "10k", "100k"])
        axg.xaxis.set_minor_formatter(NullFormatter())
        style_ticks(axg)
        axg.set_xlabel("ns/line (log scale)", fontproperties=fp("body", 7), color=SUB, labelpad=3)
    else:
        axg.text(.5, .5, "no speed rows", color=SUB, ha="center", va="center",
                 transform=axg.transAxes, fontproperties=fp("body", 9))

    panel_title(fig, .355, .398, "Stripped binary (lower is better)", size=11.2)
    axb = axes_for(fig, (.405, .135, .20, .195), grid="x")
    if deltas:
        order = [n for n in NAMES if n in deltas and deltas[n] > 0]
        yb = np.arange(len(order))[::-1]
        vals = [deltas[n] / 1024.0 for n in order]
        axb.barh(yb, vals, height=.45, color=[COLORS[n] for n in order], zorder=3)
        axb.set_xscale("log")
        axb.set_xlim(80, max(vals) * 10)
        for yi, v in zip(yb, vals):
            axb.text(v * 1.16, yi, f"{v:,.0f} KB", color=TXT, va="center",
                     fontproperties=fp("bold", 7.2))
        axb.set_yticks(yb)
        axb.set_yticklabels(order, fontproperties=fp("body", 7.8), color=TXT)
        axb.set_xticks([100, 1000, 10000, 100000])
        axb.set_xticklabels(["100 KB", "1 MB", "10 MB", "100 MB"])
        axb.xaxis.set_minor_formatter(NullFormatter())
        style_ticks(axb)
    else:
        axb.text(.5, .5, "no footprint", color=SUB, ha="center", va="center",
                 transform=axb.transAxes, fontproperties=fp("body", 9))

    panel_title(fig, .65, .398, "Retained heap (lower is better)", size=11.2)
    fig.text(.65, .379, "tree-sitter: n/a (per-document parse)", color=SUB,
             fontproperties=fp("body", 7.0), va="top")
    axh = axes_for(fig, (.71, .135, .25, .195), grid="x")
    if heaps:
        order = [n for n in NAMES if n in heaps and heaps[n] > 0]
        yh = np.arange(len(order))[::-1]
        vals = [float(heaps[n]) for n in order]
        axh.barh(yh, vals, height=.45, color=[COLORS[n] for n in order], zorder=3)
        axh.set_xscale("log")
        axh.set_xlim(1000, max(vals) * 10)
        for yi, v in zip(yh, vals):
            axh.text(v * 1.16, yi, fmt_bytes(v), color=TXT, va="center",
                     fontproperties=fp("bold", 7.2))
        axh.set_yticks(yh)
        axh.set_yticklabels(order, fontproperties=fp("body", 7.8), color=TXT)
        axh.set_xticks([10000, 100000, 1000000])
        axh.set_xticklabels(["10 KB", "100 KB", "1 MB"])
        axh.xaxis.set_minor_formatter(NullFormatter())
        style_ticks(axh)
    else:
        axh.text(.5, .5, "no heap data", color=SUB, ha="center", va="center",
                 transform=axh.transAxes, fontproperties=fp("body", 9))

    corpus_txt = ", ".join(f"{k} {v}" for k, v in sorted(corpus.items()) if v)
    footer(
        fig,
        "Source: bench/results/bench.json and footprint.json produced by ./run.sh all. "
        "Accuracy: per-byte token agreement over non-whitespace bytes against gotreesitter v0.59.0 "
        "highlight queries; tree-sitter is the reference and unsupported engines count as 0. "
        "Speed: ns per line at GOMAXPROCS=1, geometric mean across the main 15 files. "
        "Footprint: stripped binary delta from go build -trimpath -ldflags=\"-s -w\" minus an empty "
        "binary; retained heap is HeapAlloc delta after the main suite with runtime.KeepAlive. "
        f"Corpus files: {corpus_txt}. Queried {meta.get('time', 'unknown')}.",
        width=190,
    )
    fig.savefig(out, facecolor=BG)
    print("chart: wrote", out)


# --------------------------------------------------------------------------
def render_speed(bench, out):
    meta = bench.get("meta", {})
    speed = bench.get("speed") or {}
    rows = speed.get("rows") or []
    runs = meta.get("runs", "?")
    fig = new_fig(h=10.2)
    header(fig, "crayon speed",
           f"Nanoseconds per line for all four engines on the main {len(rows)}-file corpus \u00b7 "
           f"GOMAXPROCS=1 \u00b7 median of {runs} samples \u00b7 lower is better")

    panel_title(fig, .07, .835, "Speed by language (lower is better)")
    if rows:
        ax = axes_for(fig, (.115, .385, .45, .40), grid="x")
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
                      fontproperties=fp("body", 7.8), color=SUB, labelpad=4)
        chart_legend(ax, loc="lower left", bbox_to_anchor=(0, 1.00), ncol=4, size=8.2)

        # Exact ns/line table next to chart.
        panel_title(fig, .60, .835, "Exact ns/line and fastest engine", size=11.5)
        axt = fig.add_axes((.60, .385, .37, .40))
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
            [0.00, 0.30, 0.45, 0.60, 0.78, 0.99],
            ["file", "crayon", "glint", "chroma", "tree-sit.", "fastest"],
            table_rows,
            ["left", "right", "right", "right", "right", "right"],
            header_size=6.6, body_size=6.7, row_gap=.057, top=.98,
        )

        panel_title(fig, .07, .345, "Geomean ns per line (lower is better)", size=11.5)
        axg = axes_for(fig, (.115, .12, .34, .17), grid="x")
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
                     fontproperties=fp("bold", 7.4))
        axg.set_yticks(yp)
        axg.set_yticklabels([n for n, _ in gm_vals], fontproperties=fp("body", 7.8), color=TXT)
        axg.set_xticks([10, 100, 1000, 10000, 100000])
        axg.set_xticklabels(["10", "100", "1k", "10k", "100k"])
        axg.xaxis.set_minor_formatter(NullFormatter())
        style_ticks(axg)

        panel_title(fig, .53, .345, "Allocations per line (lower is better; 0 = none)", size=11.5)
        axt2 = fig.add_axes((.53, .12, .44, .17))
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
            header_size=6.9, body_size=7.4, row_gap=.13, top=.98,
            note="crayon and glint reuse per-line buffers; chroma and tree-sitter tokenize whole files.",
            note_size=6.2,
        )
    else:
        ax = axes_for(fig, (.07, .385, .86, .40))
        ax.text(.5, .5, "no speed rows in report", color=SUB, ha="center", va="center",
                transform=ax.transAxes, fontproperties=fp("body", 11))

    footer(
        fig,
        "Source: bench/results/bench.json (speed report) produced by ./run.sh all. "
        "Warm-up then median ns/line samples at GOMAXPROCS=1; whole-file tokenizers divide file time "
        "by line count. Allocations per line use testing.AllocsPerRun with reused caller buffers; "
        "fewer is better. Fastest engine is the lowest ns/line per file among engines that know the "
        f"language. Queried {meta.get('time', 'unknown')}.",
        width=190,
    )
    fig.savefig(out, facecolor=BG)
    print("chart: wrote", out)


# --------------------------------------------------------------------------
def render_accuracy(bench, out):
    meta = bench.get("meta", {})
    acc = bench.get("accuracy") or {}
    rows = acc.get("rows") or []
    summaries = acc.get("summary") or []
    suites = ordered_suites(summaries)
    langs = meta.get("languages", {})
    fig = new_fig(h=11.0)
    header(fig, "crayon accuracy",
           "Per-byte agreement vs gotreesitter v0.59.0 highlight queries (higher is better)\n"
           "query coverage = reference bytes colored (non-Plain); higher = more trustworthy oracle, not an engine target")

    panel_title(fig, .07, .825, "Accuracy by suite (higher is better)")
    if suites:
        ax = axes_for(fig, (.07, .52, .51, .235))
        x = np.arange(len(suites))
        w = .26
        for k, (name, idx) in enumerate([("crayon", 0), ("glint", 1), ("chroma", 2)]):
            vals = [s["avg"][idx] for s in suites]
            bars = ax.bar(x + (k - 1) * w, vals, width=w, color=COLORS[name], label=name, zorder=3)
            for b, v in zip(bars, vals):
                ax.text(b.get_x() + b.get_width() / 2, v + 2.2, f"{v:.0f}",
                        ha="center", color=TXT, fontproperties=fp("bold", 7.2))
        ax.set_ylim(0, 118)
        ax.set_xlim(-.55, len(suites) - .45)
        ax.set_xticks(x)
        ax.set_xticklabels([
            f"{SUITE_NAMES.get(s['suite'], s['suite'])}\n{s['scored']}/{s['files']} files"
            for s in suites
        ], fontproperties=fp("body", 7.2), color=TXT)
        ax.set_ylabel("per-byte agreement (%) \u00b7 higher is better",
                      fontproperties=fp("body", 7.8), color=SUB, labelpad=5)
        style_ticks(ax)
        chart_legend(ax, loc="lower left", bbox_to_anchor=(0, 1.00), ncol=3, size=8.4)
    else:
        ax = axes_for(fig, (.07, .52, .51, .235))
        ax.text(.5, .5, "no accuracy summary", color=SUB, ha="center", va="center",
                transform=ax.transAxes, fontproperties=fp("body", 10))

    panel_title(fig, .625, .825, "Coverage: known / scored (higher is better)", size=11.5)
    axt = fig.add_axes((.625, .52, .35, .235))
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
        regs = " \u00b7 ".join(f"{n} {langs.get(n, '?')}" for n in NAMES)
        draw_table(axt, cols, headers, table_rows, aligns, header_size=6.9,
                   body_size=7.2, row_gap=.108, top=.93,
                   note="Coverage is the share of scored files each engine recognizes.\n"
                        "Registry/query counts: " + regs,
                   note_size=6.0)
    else:
        axt.axis("off")

    # Per-file direct accuracy comparison: crayon vs glint (where each wins, and how much).
    corpus_rows = [r for r in rows if r.get("suite") in ("main", "longtail")]
    panel_title(fig, .07, .47, "Crayon vs glint accuracy per file (higher is better)",
                size=11.5)
    if corpus_rows:
        both = [r for r in corpus_rows if r["known"][0] and r["known"][1]]
        axs = axes_for(fig, (.075, .17, .35, .26), grid="both")
        axs.plot([0, 100], [0, 100], color=SUB, lw=.9, ls="--", zorder=1)
        suite_colors = {"main": CHARPLE, "longtail": ZEST}
        for suite in ("main", "longtail"):
            pts = [r for r in both if r.get("suite") == suite]
            if pts:
                axs.scatter([r["percent"][1] for r in pts], [r["percent"][0] for r in pts],
                            s=22, color=suite_colors[suite], alpha=.85, edgecolors="none", zorder=3)
        higher = sum(1 for r in both if r["percent"][0] > r["percent"][1])
        lower = sum(1 for r in both if r["percent"][0] < r["percent"][1])
        tie = len(both) - higher - lower
        axs.set_xlim(0, 105)
        axs.set_ylim(0, 105)
        axs.set_xlabel("glint accuracy (%) \u00b7 higher is better\n"
                       "above diagonal: crayon higher \u00b7 below: glint higher\n"
                       "purple: main \u00b7 zest: long tail\n"
                       f"crayon higher on {higher} files \u00b7 glint higher on {lower} \u00b7 tie {tie}",
                       fontproperties=fp("body", 6.9), color=SUB, labelpad=4)
        axs.set_ylabel("crayon accuracy (%) \u00b7 higher is better",
                       fontproperties=fp("body", 7.3), color=SUB, labelpad=4)
        style_ticks(axs)
    else:
        axs = axes_for(fig, (.075, .17, .35, .26))

    panel_title(fig, .46, .47, "Lowest corpus accuracy rows (higher is better)", size=11.5)
    axt2 = fig.add_axes((.46, .17, .52, .26))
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
            axt2, cols, headers, table_rows, aligns, header_size=6.9, body_size=6.9,
            row_gap=.064, top=.96,
            note="Sorted by crayon % (higher is better). query cov: higher = more complete reference query.",
            note_size=6.1,
        )

    footer(
        fig,
        "Source: bench/results/bench.json (accuracy report) produced by ./run.sh all. "
        "Accuracy is per-byte agreement between each engine and gotreesitter v0.59.0 highlight "
        "queries over non-whitespace bytes, scored only for files with a tree-sitter grammar and "
        "highlight query. Query coverage is the percentage of non-whitespace bytes that the reference "
        "query assigns a non-Plain class; low coverage means a sparse oracle where agreement mostly "
        "reflects Plain text. Query coverage is a property of the reference, not a target the engine "
        "must match. Unsupported engines are shown as n/a and count as 0 in suite averages. "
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
