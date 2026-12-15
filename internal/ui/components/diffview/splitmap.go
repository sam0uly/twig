package diffview

import "samouly.fun/twig/internal/diff"

type splitPlan struct {
	sources  []int32
	lineRows []int32
	left     []int32
	right    []int32
}

type splitPlanBuilder struct {
	plan splitPlan
	dels []int
	adds []int
}

func newSplitPlan(count int) *splitPlanBuilder {
	return &splitPlanBuilder{plan: splitPlan{
		lineRows: make([]int32, count),
		sources:  make([]int32, 0, count),
		left:     make([]int32, 0, count),
		right:    make([]int32, 0, count),
	}}
}

func (b *splitPlanBuilder) add(kind diff.LineKind, index int) {
	switch kind {
	case diff.Deletion:
		b.dels = append(b.dels, index)
	case diff.Addition:
		b.adds = append(b.adds, index)
	default:
		b.flush()
		b.plan.lineRows[index] = int32(len(b.plan.sources))
		b.appendPair(int32(index), int32(index), int32(index))
	}
}

func (b *splitPlanBuilder) flush() {
	if len(b.dels) == 0 && len(b.adds) == 0 {
		return
	}
	for row := 0; row < max(len(b.dels), len(b.adds)); row++ {
		left, right, canonical := int32(-1), int32(-1), int32(-1)
		if row < len(b.dels) {
			left = int32(b.dels[row])
			canonical = left
			b.plan.lineRows[b.dels[row]] = int32(len(b.plan.sources))
		}
		if row < len(b.adds) {
			right = int32(b.adds[row])
			if canonical < 0 {
				canonical = right
			}
			b.plan.lineRows[b.adds[row]] = int32(len(b.plan.sources))
		}
		b.appendPair(canonical, left, right)
	}
	b.dels = b.dels[:0]
	b.adds = b.adds[:0]
}

func (b *splitPlanBuilder) appendPair(canonical int32, left, right int32) {
	b.plan.sources = append(b.plan.sources, canonical)
	b.plan.left = append(b.plan.left, left)
	b.plan.right = append(b.plan.right, right)
}

func (b *splitPlanBuilder) finish() *splitPlan {
	b.flush()
	return &b.plan
}

func buildFileSplitPlan(f *diff.File) *splitPlan {
	b := newSplitPlan(f.NLines())
	for start := 0; start < f.NLines(); start += docBlockLines {
		for i, line := range f.LinesRange(start, min(f.NLines(), start+docBlockLines)) {
			b.add(line.Kind, start+i)
		}
	}
	return b.finish()
}

func buildBlockSplitPlan(b *docBlock, f *diff.File) *splitPlan {
	count := 0
	if b.lines != nil {
		count = len(b.lines)
	} else {
		count = b.lineCount
		if b.sep != nil {
			count--
		}
	}
	band := 0
	if b.sep != nil {
		band = 1
	}
	plan := newSplitPlan(count)
	if band != 0 {
		plan.plan.sources = append(plan.plan.sources, 0)
		plan.plan.left = append(plan.plan.left, 0)
		plan.plan.right = append(plan.plan.right, 0)
	}
	for start := 0; start < count; start += docBlockLines {
		var lines []diff.Line
		if b.lines != nil {
			lines = b.lines[start:min(count, start+docBlockLines)]
		} else {
			lines = f.LinesRange(b.first+start, b.first+min(count, start+docBlockLines))
		}
		for i, line := range lines {
			plan.add(line.Kind, start+i)
		}
	}
	return plan.finish()
}

func splitPlanRow(plan *splitPlan, row int, l diff.Line, flat int) contentRow {
	left, right := plan.left[row], plan.right[row]
	if left >= 0 && left == right {
		return contentRow{
			fullWidth: l.Kind == diff.HunkHeader || l.Kind == diff.NoNewline || l.Kind == diff.Note,
			line:      l,
			flat:      flat + int(left),
			hunk:      l.Kind == diff.HunkHeader,
			left:      l,
			right:     l,
			hasLeft:   true,
			hasRight:  true,
			leftFlat:  flat + int(left),
			rightFlat: flat + int(right),
		}
	}
	var out contentRow
	if left >= 0 {
		out.hasLeft, out.leftFlat = true, flat+int(left)
	}
	if right >= 0 {
		out.hasRight, out.rightFlat = true, flat+int(right)
	}
	return out
}
