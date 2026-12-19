package diff

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"

	"samouly.fun/twig/crayon"
)

// LineRange is a half-open range [Start, End) of 0-based line indices.
type LineRange struct {
	Start, End int
}

// Len returns the number of lines in r, or zero for an inverted range.
func (r LineRange) Len() int {
	if r.End <= r.Start {
		return 0
	}
	return r.End - r.Start
}

// Empty reports whether r contains no lines.
func (r LineRange) Empty() bool {
	return r.Len() == 0
}

// RangeKind classifies one contiguous range in a [RangeDiff] summary.
type RangeKind uint8

const (
	// RangeEqual marks identical lines on both sides.
	RangeEqual RangeKind = iota
	// RangeModified marks paired lines whose text changed.
	RangeModified
	// RangeDeleted marks old-only lines; New is an empty range at the
	// corresponding insertion point.
	RangeDeleted
	// RangeAdded marks new-only lines; Old is an empty range at the
	// corresponding insertion point.
	RangeAdded
)

// String returns the human-readable name of k.
func (k RangeKind) String() string {
	switch k {
	case RangeEqual:
		return "equal"
	case RangeModified:
		return "modified"
	case RangeDeleted:
		return "deleted"
	case RangeAdded:
		return "added"
	default:
		return "unknown"
	}
}

// RangeChange maps one contiguous old line range to one contiguous new line
// range. Empty ranges locate pure insertions or deletions.
type RangeChange struct {
	Kind     RangeKind
	Old, New LineRange
}

// RangeDiff summarizes oldLines and newLines as a deterministic sequence of
// contiguous ranges mapping old ranges to new ranges, using [PairLines] for
// syntax-aware alignment.
func RangeDiff(lang *crayon.Language, oldLines, newLines []string) []RangeChange {
	pairs := PairLines(lang, oldLines, newLines)
	var out []RangeChange
	oldPos, newPos := 0, 0
	for _, p := range pairs {
		switch {
		case p.Old < 0:
			if p.New < 0 {
				continue
			}
			oldR := LineRange{Start: oldPos, End: oldPos}
			newR := LineRange{Start: p.New, End: p.New + 1}
			newPos = p.New + 1
			appendRangeChange(&out, RangeAdded, oldR, newR)
		case p.New < 0:
			oldR := LineRange{Start: p.Old, End: p.Old + 1}
			newR := LineRange{Start: newPos, End: newPos}
			oldPos = p.Old + 1
			appendRangeChange(&out, RangeDeleted, oldR, newR)
		default:
			kind := RangeEqual
			if oldLines[p.Old] != newLines[p.New] {
				kind = RangeModified
			}
			oldR := LineRange{Start: p.Old, End: p.Old + 1}
			newR := LineRange{Start: p.New, End: p.New + 1}
			oldPos = p.Old + 1
			newPos = p.New + 1
			appendRangeChange(&out, kind, oldR, newR)
		}
	}
	return out
}

func appendRangeChange(out *[]RangeChange, kind RangeKind, oldR, newR LineRange) {
	if n := len(*out); n > 0 {
		prev := &(*out)[n-1]
		if prev.Kind == kind && prev.Old.End == oldR.Start && prev.New.End == newR.Start {
			prev.Old.End = oldR.End
			prev.New.End = newR.End
			return
		}
	}
	*out = append(*out, RangeChange{Kind: kind, Old: oldR, New: newR})
}

// Anchor identifies a line by content plus nearby context rather than by its
// line number, so unrelated insertions elsewhere in the file leave ID stable.
type Anchor struct {
	Line int
	ID   string
}

const anchorContextLines = 2

// AnchorID returns a stable content-and-context digest for the 0-based line in
// lines, or "" when line is out of range. The digest covers line plus up to
// two neighboring lines on each side with unambiguous length framing.
func AnchorID(lines []string, line int) string {
	if line < 0 || line >= len(lines) {
		return ""
	}
	lo := max(0, line-anchorContextLines)
	hi := min(len(lines), line+anchorContextLines+1)
	h := sha256.New()
	var buf [8]byte
	binary.LittleEndian.PutUint32(buf[:4], uint32(line-lo))
	h.Write(buf[:4])
	for i := lo; i < hi; i++ {
		binary.LittleEndian.PutUint32(buf[:4], uint32(len(lines[i])))
		h.Write(buf[:4])
		h.Write([]byte(lines[i]))
	}
	sum := h.Sum(nil)
	return hex.EncodeToString(sum[:8])
}

// LineAnchors returns the stable anchor for every line in lines.
func LineAnchors(lines []string) []Anchor {
	if len(lines) == 0 {
		return nil
	}
	out := make([]Anchor, len(lines))
	for i := range lines {
		out[i] = Anchor{Line: i, ID: AnchorID(lines, i)}
	}
	return out
}

// MovedBlock describes a contiguous block of lines found on both sides of a
// diff at different positions. Renamed is true when the paired lines are
// token-similar rather than byte-identical; Similarity is the average line
// similarity in [0,1].
type MovedBlock struct {
	Old, New   LineRange
	Renamed    bool
	Similarity float64
}

const (
	moveLineThreshold  = 0.65
	maxMoveCandidates  = 64
	maxMoveBucketItems = 128
)

// MovedBlocks detects contiguous equal or renamed blocks that [PairLines]
// reports as deleted from one location and inserted at another. Blocks are
// returned in ascending old-line order, and unmatched blank-only blocks are
// ignored.
func MovedBlocks(lang *crayon.Language, oldLines, newLines []string) []MovedBlock {
	pairs, oldTok, newTok := pairLinesTokens(lang, oldLines, newLines)
	pairedOld := make([]bool, len(oldLines))
	pairedNew := make([]bool, len(newLines))
	for _, p := range pairs {
		if p.Old >= 0 && p.New >= 0 {
			if p.Old < len(pairedOld) {
				pairedOld[p.Old] = true
			}
			if p.New < len(pairedNew) {
				pairedNew[p.New] = true
			}
		}
	}
	var oldUn, newUn []int
	for i := range oldLines {
		if !pairedOld[i] {
			oldUn = append(oldUn, i)
		}
	}
	for j := range newLines {
		if !pairedNew[j] {
			newUn = append(newUn, j)
		}
	}
	if len(oldUn) == 0 || len(newUn) == 0 {
		return nil
	}

	exactNew := make(map[string][]int, len(newUn))
	shapeNew := make(map[string][]int, len(newUn))
	for _, j := range newUn {
		line := newLines[j]
		if len(exactNew[line]) < maxMoveBucketItems {
			exactNew[line] = append(exactNew[line], j)
		}
		shape := lineShape(newTok[j])
		if len(shapeNew[shape]) < maxMoveBucketItems {
			shapeNew[shape] = append(shapeNew[shape], j)
		}
	}

	usedOld := make([]bool, len(oldLines))
	usedNew := make([]bool, len(newLines))
	var blocks []MovedBlock
	for _, i := range oldUn {
		if usedOld[i] {
			continue
		}
		candidates := moveCandidates(i, oldLines, oldTok, exactNew, shapeNew)
		bestLen, bestJ := 0, -1
		bestSim := 0.0
		for _, j := range candidates {
			if usedNew[j] {
				continue
			}
			length := 0
			sumSim := 0.0
			for k := 0; ; k++ {
				oi, nj := i+k, j+k
				if oi >= len(oldLines) || nj >= len(newLines) {
					break
				}
				if pairedOld[oi] || pairedNew[nj] || usedOld[oi] || usedNew[nj] {
					break
				}
				if !moveLineMatch(oldLines, newLines, oldTok, newTok, oi, nj) {
					break
				}
				sumSim += lineSimilarity(oldTok[oi], newTok[nj])
				length++
			}
			if length == 0 {
				continue
			}
			avg := sumSim / float64(length)
			if length > bestLen ||
				(length == bestLen && (avg > bestSim || (avg == bestSim && (bestJ < 0 || j < bestJ)))) {
				bestLen, bestJ, bestSim = length, j, avg
			}
		}
		if bestLen == 0 {
			continue
		}
		if blankLinesOnly(oldLines, i, i+bestLen) || blankLinesOnly(newLines, bestJ, bestJ+bestLen) {
			continue
		}
		exact := true
		for k := 0; k < bestLen; k++ {
			usedOld[i+k] = true
			usedNew[bestJ+k] = true
			if oldLines[i+k] != newLines[bestJ+k] {
				exact = false
			}
		}
		blocks = append(blocks, MovedBlock{
			Old:        LineRange{Start: i, End: i + bestLen},
			New:        LineRange{Start: bestJ, End: bestJ + bestLen},
			Renamed:    !exact,
			Similarity: bestSim,
		})
	}
	return blocks
}

func lineShape(toks []lexicalToken) string {
	b := make([]byte, 0, len(toks)*3)
	for _, t := range toks {
		if t.space {
			continue
		}
		b = append(b, byte(t.class))
		if t.word {
			b = append(b, 'w')
		} else {
			b = append(b, 'p')
		}
		b = append(b, ',')
	}
	return string(b)
}

func moveCandidates(i int, oldLines []string, oldTok [][]lexicalToken, exactNew, shapeNew map[string][]int) []int {
	seen := make(map[int]struct{}, 16)
	var out []int
	add := func(list []int) {
		for _, j := range list {
			if _, ok := seen[j]; ok {
				continue
			}
			seen[j] = struct{}{}
			out = append(out, j)
			if len(out) >= maxMoveCandidates {
				return
			}
		}
	}
	add(exactNew[oldLines[i]])
	if len(out) < maxMoveCandidates {
		add(shapeNew[lineShape(oldTok[i])])
	}
	// Lists are already sorted and disjoint by construction in practice; sort
	// anyway so tie-breaking is independent of map/bucket order.
	for a := 1; a < len(out); a++ {
		for b := a; b > 0 && out[b] < out[b-1]; b-- {
			out[b], out[b-1] = out[b-1], out[b]
		}
	}
	return out
}

func moveLineMatch(oldLines, newLines []string, oldTok, newTok [][]lexicalToken, i, j int) bool {
	if oldLines[i] == newLines[j] {
		return true
	}
	return lineSimilarity(oldTok[i], newTok[j]) >= moveLineThreshold
}

func blankLinesOnly(lines []string, start, end int) bool {
	for i := start; i < end; i++ {
		for _, r := range lines[i] {
			if r != ' ' && r != '\t' && r != '\r' && r != '\n' {
				return false
			}
		}
	}
	return true
}
