#!/usr/bin/env python3
"""Render the crayon benchmark and footprint JSON reports as a Charmtone dashboard.

Uses the charm-charts skill style (Charmtone palette, Charmform fonts, header,
footer, frameless legend) when present (CHARM_CHARTS_STYLE env var or
~/.config/crush/skills/charm-charts/chart_style); otherwise falls back to the
same palette and matplotlib's default font.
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

    def footer(fig, text, width=185):
        import textwrap
        fig.text(.04, .01, "\n".join(textwrap.wrap(text, width)), color=SUB,
                 fontproperties=fp("body", 8), va="bottom", linespacing=1.15)

    def legend(ax, **kw):
        kw.setdefault("frameon", False)
        return ax.legend(labelcolor=TXT, prop=fp("body", 10), **kw)

NAMES = ["crayon", "glint", "chroma", "tree-sitter"]
COLORS = {"crayon": JULEP, "glint": MALIBU, "chroma": ASH, "tree-sitter": SUNNY}
SUITE_ORDER = ["main", "longtail", "overall", "conformance", "bench", "upstream"]
SUITE_NAMES = {
    "main": "Main",
    "longtail": "Long tail",
    "overall": "Overall",
    "conformance": "Conformance",
    "bench": "Real bench",
    "upstream": "Upstream tests",
}


def make_fig(height=19.5):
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


def style_ticklabels(ax, size=8.5):
    for label in ax.get_xticklabels() + ax.get_yticklabels():
        label.set_fontproperties(fp("body", size))
        label.set_color(SUB if label in ax.get_xticklabels() else TXT)


def panel_title(fig, x, y, text):
    ft(fig, x, y, text, kind="bold", size=13, color=TXT)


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
    kb = n / 1024.0
    return f"{kb:,.0f} KB"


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
    acc_rows = acc.get("rows") or []
    summaries = acc.get("summary") or []
    fpdata = (footprint or {}).get("footprint", {})

    fig = make_fig(19.5)

    corpus = meta.get("corpus_files", {})
    total_files = sum(v for v in corpus.values() if isinstance(v, int) and v > 0)
    langs = meta.get("languages", {})
    crayon_allocs = max([r["allocs_per_line"][0] for r in rows] or [0])
    crayon_ns = [r["ns_per_line"][0] for r in rows if r["ns_per_line"][0] > 0]

    # Header (Charm house style: bold title, muted subtitle).
    ft(fig, .04, .965, "crayon benchmark", kind="title", size=25)
    sub = (
        "Line tokenizers on identical corpora \u00b7 speed ns per line \u00b7 accuracy against "
        "gotreesitter highlight queries \u00b7 stripped binary footprint"
    )
    if crayon_ns and langs:
        med = float(np.median(crayon_ns))
        sub += f"\nMedian crayon speed {med:.1f} ns/line \u00b7 {langs.get('crayon', '?')} languages \u00b7 {total_files} fixture files"
    ft(fig, .04, .932, sub, kind="body", size=12, color=SUB, va="top", linespacing=1.5)

    # KPI cards.
    kpis = []
    deltas = fpdata.get("binary_delta_bytes", {})
    heaps = fpdata.get("retained_heap_bytes", {})
    if "crayon" in deltas:
        kpis.append((fmt_kb(deltas["crayon"]), "stripped binary delta", JULEP))
    if "crayon" in heaps:
        kpis.append((fmt_bytes(heaps["crayon"]), "retained heap, main suite", JULEP))
    if langs:
        kpis.append((str(langs.get("crayon", "?")), "languages in crayon", MALIBU))
    kpis.append((f"{crayon_allocs:.2f}", "crayon allocations per line", JULEP))
    kpis.append((str(total_files), "fixture files across suites", CHARPLE))
    for i, (big, small, color) in enumerate(kpis[:5]):
        x0 = .05 + i * .19
        ft(fig, x0, .888, big, kind="title", size=20, color=color, va="baseline")
        ft(fig, x0, .866, small, kind="body", size=8.5, color=SUB, va="baseline")

    # --- Speed by language ------------------------------------------------
    panel_title(fig, .085, .835, "Speed by language")
    if rows:
        ax = panel_axes(fig, (.085, .60, .60, .22), grid_axis="x")
        labels = [r["file"] for r in rows]
        y = np.arange(len(labels))[::-1]
        h = .19
        offsets = {"crayon": -1.5 * h, "glint": -.5 * h, "chroma": .5 * h, "tree-sitter": 1.5 * h}
        for name, idx in [("tree-sitter", 3), ("chroma", 2), ("glint", 1), ("crayon", 0)]:
            vals = [max(0.1, r["ns_per_line"][idx]) if r["known"][idx] else 0 for r in rows]
            ax.barh(y + offsets[name], vals, height=h, color=COLORS[name], label=name, zorder=3)
        ratio_x = 4.5e5
        for yi, r in zip(y, rows):
            c, g = r["ns_per_line"][0], r["ns_per_line"][1]
            if r["known"][0] and r["known"][1] and c > 0 and g > 0:
                ax.text(ratio_x, yi, f"{g / c:.2f}x", color=MALIBU, ha="right", va="center",
                        fontproperties=fp("bold", 7.5))
        ax.set_xscale("log")
        ax.set_xlim(10, 6e5)
        ax.set_xticks([10, 100, 1000, 10000, 100000])
        ax.set_xticklabels(["10", "100", "1k", "10k", "100k"])
        ax.xaxis.set_minor_formatter(NullFormatter())
        ax.set_yticks(y)
        ax.set_yticklabels([l[:18] for l in labels], fontproperties=fp("body", 8), color=TXT)
        for label in ax.get_xticklabels():
            label.set_fontproperties(fp("body", 8))
            label.set_color(SUB)
        ax.set_xlabel("ns per line (log scale); right column is glint / crayon",
                      fontproperties=fp("body", 8), color=SUB, labelpad=5)
        legend(ax, loc="lower left", bbox_to_anchor=(0, 1.01), ncol=4)
    else:
        ax = panel_axes(fig, (.085, .60, .60, .22))
        ax.text(.5, .5, "no speed rows in report", color=SUB, ha="center", va="center",
                transform=ax.transAxes, fontproperties=fp("body", 11))

    # Speed summary: geomean ratio vs crayon.
    panel_title(fig, .735, .835, "Crayon speedup factor")
    axg = panel_axes(fig, (.77, .70, .19, .085), grid_axis="x")
    gm = speed.get("geomean_crayon_over_engine") or []
    overlap = speed.get("overlap_files") or []
    gm_engines = []
    for idx in (1, 2, 3):
        if idx < len(gm) and gm[idx] > 0:
            gm_engines.append((NAMES[idx], gm[idx], overlap[idx] if idx < len(overlap) else 0))
    if gm_engines:
        ypos = np.arange(len(gm_engines))[::-1]
        vals = [v for _, v, _ in gm_engines]
        axg.barh(ypos, vals, height=.5, color=[COLORS[n] for n, _, _ in gm_engines], zorder=3)
        axg.set_xscale("log")
        axg.set_xlim(.8, max(vals) * 4)
        max_v = max(vals)
        for yi, (name, val, files) in zip(ypos, gm_engines):
            axg.text(val * 1.15, yi, f"{val:.2f}x", color=TXT, va="center", ha="left",
                     fontproperties=fp("bold", 8.5))
        axg.set_yticks(ypos)
        axg.set_yticklabels([n for n, _, _ in gm_engines], fontproperties=fp("body", 8.5), color=TXT)
        axg.set_xticks([1, 10, 100, 1000])
        axg.set_xticklabels(["1x", "10x", "100x", "1000x"])
        axg.xaxis.set_minor_formatter(NullFormatter())
        for label in axg.get_xticklabels():
            label.set_fontproperties(fp("body", 7.5))
            label.set_color(SUB)
        axg.set_xlabel("engine ns / crayon ns, geomean", fontproperties=fp("body", 7.5),
                       color=SUB, labelpad=3)
    else:
        axg.text(.5, .5, "no overlap data", color=SUB, ha="center", va="center",
                 transform=axg.transAxes, fontproperties=fp("body", 9))

    # Allocation summary text panel.
    axt = fig.add_axes((.755, .595, .205, .075))
    axt.set_facecolor(BG)
    axt.axis("off")
    axt.text(0, 1.08, "Mean allocations per line", color=TXT, fontproperties=fp("bold", 11),
             va="bottom")
    if rows:
        for k, name in enumerate(NAMES):
            vals = [r["allocs_per_line"][k] for r in rows if r["known"][k]]
            mean = float(np.mean(vals)) if vals else 0.0
            axt.text(0, .80 - k * .23, name, color=COLORS[name], fontproperties=fp("body", 9),
                     va="center")
            axt.text(1, .80 - k * .23, f"{mean:.2f}", color=TXT, fontproperties=fp("bold", 9),
                     va="center", ha="right")

    # --- Accuracy by suite ------------------------------------------------
    panel_title(fig, .085, .555, "Accuracy by suite")
    by_suite = {s["suite"]: s for s in summaries}
    suites = [by_suite[s] for s in SUITE_ORDER if s in by_suite]
    if suites:
        axa = panel_axes(fig, (.085, .345, .585, .18), grid_axis="y")
        x = np.arange(len(suites))
        w = .26
        for k, (name, idx) in enumerate([("crayon", 0), ("glint", 1), ("chroma", 2)]):
            vals = [s["avg"][idx] for s in suites]
            bars = axa.bar(x + (k - 1) * w, vals, width=w, color=COLORS[name], label=name, zorder=3)
            for b, v in zip(bars, vals):
                axa.text(b.get_x() + b.get_width() / 2, v + 2, f"{v:.0f}", ha="center",
                         color=TXT, fontproperties=fp("bold", 7.5))
        axa.set_ylim(0, 116)
        axa.set_xlim(-.55, len(suites) - .45)
        axa.set_xticks(x)
        axa.set_xticklabels([
            f"{SUITE_NAMES.get(s['suite'], s['suite'])}\n{s['scored']}/{s['files']}"
            for s in suites
        ], fontproperties=fp("body", 7.5), color=TXT)
        axa.set_ylabel("per-byte agreement with tree-sitter (%)",
                       fontproperties=fp("body", 8), color=SUB, labelpad=5)
        for label in axa.get_yticklabels():
            label.set_fontproperties(fp("body", 7.5))
            label.set_color(SUB)
        legend(axa, loc="lower left", bbox_to_anchor=(0, 1.01), ncol=3)
    else:
        axa = panel_axes(fig, (.085, .345, .585, .18))
        axa.text(.5, .5, "no accuracy summary in report", color=SUB, ha="center", va="center",
                 transform=axa.transAxes, fontproperties=fp("body", 11))

    # Full suite scorecard table.
    panel_title(fig, .70, .555, "Suite scorecard")
    axtb = fig.add_axes((.69, .345, .28, .18))
    axtb.set_facecolor(BG)
    axtb.axis("off")
    if suites:
        cols = [0.00, 0.24, 0.40, 0.59, 0.79, 1.00]
        headers = ["suite", "files", "scored", "crayon", "glint", "chroma"]
        for cx, head in zip(cols, headers):
            axtb.text(cx, .95, head, color=SUB, fontproperties=fp("body", 7.2),
                      ha="left" if cx == 0 else "right", va="top")
        step = .82 / max(len(suites), 1)
        for i, s in enumerate(suites):
            yy = .85 - i * step
            axtb.plot([0, 1], [yy + .025, yy + .025], color=GRID, lw=.6)
            vals = [SUITE_NAMES.get(s["suite"], s["suite"])[:12], str(s["files"]),
                    str(s["scored"]), f"{s['avg'][0]:.1f}%", f"{s['avg'][1]:.1f}%",
                    f"{s['avg'][2]:.1f}%"]
            for cx, val, head in zip(cols, vals, headers):
                color = TXT
                if head == "crayon":
                    color = JULEP
                elif head == "glint":
                    color = MALIBU
                elif head == "chroma":
                    color = SUB
                axtb.text(cx, yy - step * .32, val, color=color,
                          fontproperties=fp("bold" if head == "crayon" else "body", 7.2),
                          ha="left" if cx == 0 else "right", va="center")
        axtb.text(0, .03, "Unsupported languages count 0; tree-sitter is the 100% reference.",
                  color=SUB, fontproperties=fp("body", 6.8), va="bottom")

    # --- Bottom detail row -------------------------------------------------
    panel_title(fig, .085, .305, "Lowest corpus accuracy vs query coverage")
    corpus_rows = [r for r in acc_rows if r.get("suite") in ("main", "longtail")]
    corpus_rows.sort(key=lambda r: r["percent"][0])
    low = corpus_rows[:12]
    if low:
        axl = panel_axes(fig, (.155, .10, .255, .18), grid_axis="x")
        yl = np.arange(len(low))[::-1]
        hh = .34
        cray = [r["percent"][0] for r in low]
        cov = [r.get("ref_nonplain_pct", 0.0) for r in low]
        axl.barh(yl + hh / 2, cray, height=hh, color=JULEP, label="crayon", zorder=3)
        axl.barh(yl - hh / 2, cov, height=hh, color=SUNNY, label="query coverage", zorder=3)
        for yi, r, c, q in zip(yl, low, cray, cov):
            axl.text(max(c, 0) + 1.5, yi + hh / 2, f"{c:.0f}", color=TXT, va="center",
                     fontproperties=fp("bold", 6.8))
            axl.text(max(q, 0) + 1.5, yi - hh / 2, f"{q:.0f}", color=SUB, va="center",
                     fontproperties=fp("body", 6.5))
        axl.set_xlim(0, 112)
        axl.set_yticks(yl)
        lang_counts = {}
        for r in low:
            lang_counts[r.get("lang")] = lang_counts.get(r.get("lang"), 0) + 1

        def low_label(r):
            lang = r.get("lang") or r.get("file") or ""
            file = r.get("file") or ""
            label = f"{lang} ({file})" if lang_counts.get(lang, 0) > 1 and file else lang
            if len(label) > 22:
                label = label[:21] + "\u2026"
            return label
        axl.set_yticklabels([low_label(r) for r in low],
                            fontproperties=fp("body", 7), color=TXT)
        for label in axl.get_xticklabels():
            label.set_fontproperties(fp("body", 7))
            label.set_color(SUB)
        legend(axl, loc="lower left", bbox_to_anchor=(0, 1.01), ncol=2)

    panel_title(fig, .435, .305, "Stripped binary delta")
    if deltas:
        axb = panel_axes(fig, (.46, .10, .21, .18), grid_axis="x")
        order = [n for n in NAMES if n in deltas and deltas[n] > 0]
        yb = np.arange(len(order))[::-1]
        vals = [deltas[n] / 1024.0 for n in order]
        axb.barh(yb, vals, height=.45, color=[COLORS[n] for n in order], zorder=3)
        axb.set_xscale("log")
        axb.set_xlim(80, max(vals) * 6)
        for yi, n, v in zip(yb, order, vals):
            axb.text(v * 1.15, yi, f"{v:,.0f} KB", color=TXT, va="center",
                     fontproperties=fp("bold", 8))
        axb.set_yticks(yb)
        axb.set_yticklabels(order, fontproperties=fp("body", 8), color=TXT)
        axb.set_xticks([100, 1000, 10000, 100000])
        axb.set_xticklabels(["100 KB", "1 MB", "10 MB", "100 MB"])
        axb.xaxis.set_minor_formatter(NullFormatter())
        for label in axb.get_xticklabels():
            label.set_fontproperties(fp("body", 6.8))
            label.set_color(SUB)
    else:
        axb = fig.add_axes((.46, .10, .21, .18))
        axb.axis("off")
        axb.text(.5, .5, "no footprint report", color=SUB, ha="center", va="center",
                 transform=axb.transAxes, fontproperties=fp("body", 10))

    panel_title(fig, .70, .305, "Retained heap after main suite")
    if heaps:
        axh = panel_axes(fig, (.725, .10, .235, .18), grid_axis="x")
        order = [n for n in NAMES if n in heaps and heaps[n] > 0]
        yh = np.arange(len(order))[::-1]
        vals = [float(heaps[n]) for n in order]
        axh.barh(yh, vals, height=.45, color=[COLORS[n] for n in order], zorder=3)
        axh.set_xscale("log")
        axh.set_xlim(1000, max(vals) * 6)
        for yi, n, v in zip(yh, order, vals):
            axh.text(v * 1.15, yi, fmt_bytes(v), color=TXT, va="center",
                     fontproperties=fp("bold", 8))
        axh.set_yticks(yh)
        axh.set_yticklabels(order, fontproperties=fp("body", 8), color=TXT)
        axh.set_xticks([10000, 100000, 1000000])
        axh.set_xticklabels(["10 KB", "100 KB", "1 MB"])
        axh.xaxis.set_minor_formatter(NullFormatter())
        for label in axh.get_xticklabels():
            label.set_fontproperties(fp("body", 6.8))
            label.set_color(SUB)
        if "tree-sitter" not in heaps:
            axh.text(1.0, .02, "tree-sitter: n/a (per-document parse)", color=SUB,
                     ha="right", va="bottom", transform=axh.transAxes,
                     fontproperties=fp("body", 7))
    else:
        axh = fig.add_axes((.725, .10, .235, .18))
        axh.axis("off")
        axh.text(.5, .5, "no heap data", color=SUB, ha="center", va="center",
                 transform=axh.transAxes, fontproperties=fp("body", 10))

    corpus_txt = ", ".join(f"{k} {v}" for k, v in sorted(corpus.items()) if v)
    footer_text = (
        "Source: bench/results/bench.json and footprint.json produced by ./run.sh all. "
        "Speed: GOMAXPROCS=1, median ns per line across samples, with mean allocations per line. "
        "Accuracy: per-byte token agreement over non-whitespace bytes against gotreesitter v0.59.0 "
        "highlight queries; tree-sitter is the reference. Engine coverage is shown as "
        "scored/files in the suite table. Footprint: stripped binary delta from "
        "go build -trimpath -ldflags=\"-s -w\" minus an empty binary; retained heap is HeapAlloc "
        "delta after the main suite with runtime.KeepAlive. Corpus files: "
        f"{corpus_txt}. Queried {meta.get('time', 'unknown')}."
    )
    footer(fig, footer_text, width=205)

    out_dir = os.path.dirname(os.path.abspath(args.out))
    if out_dir:
        os.makedirs(out_dir, exist_ok=True)
    fig.savefig(args.out, facecolor=BG)
    print("chart: wrote", args.out)


if __name__ == "__main__":
    main()
