package diffview

import "samouly.fun/twig/internal/diff"

func (d *blockDoc) windowRow(b *docBlock, off int) contentRow {
	mode := d.mode
	if off < 0 || off >= b.rows[mode] {
		return contentRow{}
	}
	if rows := b.built[mode]; rows != nil {
		from := b.builtFrom[mode]
		if off >= from && off < from+len(rows) {
			return rows[off-from]
		}
	}
	f := d.source(b)
	if f == nil {
		return contentRow{}
	}
	if mode == modeSplit {
		return d.windowSplitRow(b, f, off)
	}

	band := 0
	if b.sep != nil {
		band = 1
	}
	count := d.sourceLineCount(b)
	pos := max(0, off-band)
	start := min(pos/docBlockLines*docBlockLines, count)
	from := band + start
	if start == 0 {
		from = 0
	}
	if start >= count && count > 0 {
		return contentRow{}
	}
	end := min(count, start+docBlockLines)
	var lines []diff.Line
	if b.lines != nil {
		lines = b.lines[start:end]
	} else {
		lines = f.LinesRange(b.first+start, b.first+end)
	}
	var sep *diff.Line
	flat := d.base + b.lineStart + start
	if start == 0 {
		sep = b.sep
	} else {
		flat += band
	}
	clear(b.built[mode])
	b.built[mode] = docRows(lines, flat, false, sep)
	b.builtFrom[mode] = from
	local := off - from
	if local < 0 || local >= len(b.built[mode]) {
		return contentRow{}
	}
	return b.built[mode][local]
}

func (d *blockDoc) windowSplitRow(b *docBlock, f *diff.File, off int) contentRow {
	mode := modeSplit
	from := off / docBlockLines * docBlockLines
	end := min(b.rows[mode], from+docBlockLines)
	rows := make([]contentRow, 0, end-from)
	plan := d.split
	if d.src == nil {
		d.splitSources(b, f)
		plan = b.plan
	}
	for row := from; row < end; row++ {
		planRow := row
		flat := d.base + b.lineStart
		if d.src != nil {
			planRow = int(d.split.lineRows[b.first]) + row
			flat = d.rowOffset()
		} else if b.sep != nil {
			if row == 0 {
				line := *b.sep
				rows = append(rows, contentRow{
					fullWidth: true,
					line:      line,
					flat:      flat,
					hunk:      true,
					left:      line,
					right:     line,
					hasLeft:   true,
					hasRight:  true,
					leftFlat:  flat,
					rightFlat: flat,
				})
				continue
			}
			flat++
		}
		if planRow < 0 || planRow >= len(plan.sources) {
			return contentRow{}
		}
		left, right := plan.left[planRow], plan.right[planRow]
		sourceBase := b.first
		if d.src != nil {
			sourceBase = 0
		}
		var canonical diff.Line
		switch {
		case b.sep != nil && row == 0:
			canonical = *b.sep
		case left >= 0:
			canonical, _ = f.LineAt(sourceBase + int(left))
		case right >= 0:
			canonical, _ = f.LineAt(sourceBase + int(right))
		default:
			canonical, _ = f.LineAt(sourceBase + int(plan.sources[planRow]))
		}
		out := splitPlanRow(plan, planRow, canonical, flat)
		if !out.fullWidth {
			if out.hasLeft {
				out.left, _ = f.LineAt(sourceBase + int(left))
			}
			if out.hasRight {
				out.right, _ = f.LineAt(sourceBase + int(right))
			}
		}
		rows = append(rows, out)
	}
	clear(b.built[mode])
	b.built[mode] = rows
	b.builtFrom[mode] = from
	local := off - from
	if local < 0 || local >= len(rows) {
		return contentRow{}
	}
	return rows[local]
}

func (d *blockDoc) sourceLineCount(b *docBlock) int {
	count := b.lineCount
	if b.sep != nil {
		count--
	}
	if b.lines != nil {
		return len(b.lines)
	}
	return count
}

func (d *blockDoc) splitSources(b *docBlock, f *diff.File) []int32 {
	if b.plan == nil {
		b.plan = buildBlockSplitPlan(b, f)
		b.rowSources = b.plan.sources
		b.lineRows = b.plan.lineRows
	}
	return b.rowSources
}
