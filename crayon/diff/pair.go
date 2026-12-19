package diff

import (
	"samouly.fun/twig/crayon"
)

// Pair aligns one old-side line with one new-side line. Old and New are
// 0-based line indices into the slices passed to [PairLines]; either is -1
// when the line was deleted (Old >= 0) or inserted (New >= 0).
type Pair struct {
	Old int
	New int
}

const (
	pairThreshold  = 0.5
	pairWindow     = 16
	maxPairCells   = 4096
	maxSimTokens   = 96
	maxSimCellSize = 4
)

// PairLines aligns oldLines and newLines using token kind and content
// similarity rather than exact text equality alone. Exact unique lines are
// used as patience anchors; differing gaps are aligned with a bounded
// maximum-similarity pass and a windowed greedy fallback for large gaps.
// The result is deterministic and accounts for every line on both sides.
func PairLines(lang *crayon.Language, oldLines, newLines []string) []Pair {
	pairs, _, _ := pairLinesTokens(lang, oldLines, newLines)
	return pairs
}

// semanticLines tokenizes a slice of lines with one sequential scanner so
// multi-line comments, strings, and embedded regions keep their state.
func semanticLines(lang *crayon.Language, lines []string) [][]lexicalToken {
	out := make([][]lexicalToken, len(lines))
	if lang == nil {
		for i, line := range lines {
			out[i] = tokenizeWords(line)
		}
		return out
	}
	sc := crayon.NewScanner(lang)
	var buf []crayon.Span
	for i, line := range lines {
		buf = sc.ScanLine(buf[:0], line)
		toks := tokenizeWords(line)
		assignClasses(toks, buf)
		out[i] = toks
	}
	return out
}

func pairLinesTokens(lang *crayon.Language, oldLines, newLines []string) ([]Pair, [][]lexicalToken, [][]lexicalToken) {
	oldTok := semanticLines(lang, oldLines)
	newTok := semanticLines(lang, newLines)
	var out []Pair
	pairRange(oldLines, newLines, oldTok, newTok, 0, len(oldLines), 0, len(newLines), &out)
	return out, oldTok, newTok
}

func pairRange(oldLines, newLines []string, oldTok, newTok [][]lexicalToken, olo, ohi, nlo, nhi int, out *[]Pair) {
	for olo < ohi && nlo < nhi && oldLines[olo] == newLines[nlo] {
		*out = append(*out, Pair{Old: olo, New: nlo})
		olo++
		nlo++
	}
	suffix := 0
	for olo < ohi && nlo < nhi && oldLines[ohi-1] == newLines[nhi-1] {
		ohi--
		nhi--
		suffix++
	}
	switch {
	case olo == ohi || nlo == nhi:
		for ; olo < ohi; olo++ {
			*out = append(*out, Pair{Old: olo, New: -1})
		}
		for ; nlo < nhi; nlo++ {
			*out = append(*out, Pair{Old: -1, New: nlo})
		}
	default:
		anchors := patienceAnchors(oldLines, newLines, olo, ohi, nlo, nhi)
		if len(anchors) == 0 {
			pairGap(oldTok, newTok, olo, ohi, nlo, nhi, out)
			break
		}
		po, pn := olo, nlo
		for _, a := range anchors {
			pairRange(oldLines, newLines, oldTok, newTok, po, a[0], pn, a[1], out)
			*out = append(*out, Pair{Old: a[0], New: a[1]})
			po, pn = a[0]+1, a[1]+1
		}
		pairRange(oldLines, newLines, oldTok, newTok, po, ohi, pn, nhi, out)
	}
	for i := 0; i < suffix; i++ {
		*out = append(*out, Pair{Old: ohi + i, New: nhi + i})
	}
}

// patienceAnchors returns the longest order-preserving set of lines that
// occur exactly once on both sides of the range.
func patienceAnchors(oldLines, newLines []string, olo, ohi, nlo, nhi int) [][2]int {
	countOld := make(map[string]int, ohi-olo)
	for i := olo; i < ohi; i++ {
		countOld[oldLines[i]]++
	}
	countNew := make(map[string]int, nhi-nlo)
	firstNew := make(map[string]int, nhi-nlo)
	for j := nlo; j < nhi; j++ {
		line := newLines[j]
		countNew[line]++
		if countNew[line] == 1 {
			firstNew[line] = j
		}
	}
	cand := make([][2]int, 0, min(ohi-olo, nhi-nlo))
	for i := olo; i < ohi; i++ {
		line := oldLines[i]
		if countOld[line] != 1 || countNew[line] != 1 {
			continue
		}
		if j, ok := firstNew[line]; ok {
			cand = append(cand, [2]int{i, j})
		}
	}
	return lisPairs(cand)
}

func lisPairs(cand [][2]int) [][2]int {
	if len(cand) <= 1 {
		return cand
	}
	tails := make([]int, 0, len(cand))
	prev := make([]int, len(cand))
	for i := range prev {
		prev[i] = -1
	}
	for i, p := range cand {
		lo, hi := 0, len(tails)
		for lo < hi {
			mid := (lo + hi) / 2
			if cand[tails[mid]][1] < p[1] {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		if lo > 0 {
			prev[i] = tails[lo-1]
		}
		if lo == len(tails) {
			tails = append(tails, i)
		} else {
			tails[lo] = i
		}
	}
	chain := make([]int, len(tails))
	cur := tails[len(tails)-1]
	for k := len(tails) - 1; k >= 0; k-- {
		chain[k] = cur
		if k > 0 {
			cur = prev[cur]
		}
	}
	out := make([][2]int, len(chain))
	for k, idx := range chain {
		out[k] = cand[idx]
	}
	return out
}

func tokenMatchWeight(a, b lexicalToken) uint16 {
	switch {
	case a.text == b.text && a.class == b.class:
		return 4
	case a.text == b.text:
		return 3
	case a.class == b.class:
		return 1
	default:
		return 0
	}
}

func nonSpaceTokens(toks []lexicalToken) []lexicalToken {
	out := make([]lexicalToken, 0, len(toks))
	for _, t := range toks {
		if !t.space {
			out = append(out, t)
		}
	}
	return out
}

func tokenBagSimilarity(a, b []lexicalToken) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1
	}
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	type key struct {
		class crayon.Class
		text  string
	}
	bagA := make(map[key]int, len(a))
	for _, t := range a {
		bagA[key{t.class, t.text}]++
	}
	bagB := make(map[key]int, len(b))
	for _, t := range b {
		bagB[key{t.class, t.text}]++
	}
	common := 0
	for k, n := range bagA {
		if m := bagB[k]; m > 0 {
			common += min(n, m)
		}
	}
	return 2 * float64(common) / float64(len(a)+len(b))
}

// lineSimilarity scores two tokenized lines from 0 (unrelated) to 1
// (identical), weighting exact tokens highest, same-text role changes next,
// and same-class replacements lowest.
func lineSimilarity(a, b []lexicalToken) float64 {
	fa := nonSpaceTokens(a)
	fb := nonSpaceTokens(b)
	if len(fa) == 0 && len(fb) == 0 {
		return 1
	}
	if len(fa) == 0 || len(fb) == 0 {
		return 0
	}
	if len(fa) > maxSimTokens || len(fb) > maxSimTokens {
		return tokenBagSimilarity(fa, fb)
	}
	n, m := len(fa), len(fb)
	w := m + 1
	dp := make([]uint16, (n+1)*w)
	for i := n - 1; i >= 0; i-- {
		row := i * w
		next := (i + 1) * w
		for j := m - 1; j >= 0; j-- {
			best := max(dp[next+j], dp[row+j+1])
			if wt := tokenMatchWeight(fa[i], fb[j]); wt > 0 {
				if v := dp[next+j+1] + wt; v > best {
					best = v
				}
			}
			dp[row+j] = best
		}
	}
	maxWeight := maxSimCellSize * max(n, m)
	return float64(dp[0]) / float64(maxWeight)
}

func pairGap(oldTok, newTok [][]lexicalToken, olo, ohi, nlo, nhi int, out *[]Pair) {
	n, m := ohi-olo, nhi-nlo
	if n == 0 || m == 0 {
		for ; olo < ohi; olo++ {
			*out = append(*out, Pair{Old: olo, New: -1})
		}
		for ; nlo < nhi; nlo++ {
			*out = append(*out, Pair{Old: -1, New: nlo})
		}
		return
	}
	if n*m <= maxPairCells {
		pairGapOptimal(oldTok, newTok, olo, ohi, nlo, nhi, out)
		return
	}
	pairGapGreedy(oldTok, newTok, olo, ohi, nlo, nhi, out)
}

func pairGapOptimal(oldTok, newTok [][]lexicalToken, olo, ohi, nlo, nhi int, out *[]Pair) {
	n, m := ohi-olo, nhi-nlo
	scores := make([]float64, n*m)
	for i := 0; i < n; i++ {
		for j := 0; j < m; j++ {
			if s := lineSimilarity(oldTok[olo+i], newTok[nlo+j]); s >= pairThreshold {
				scores[i*m+j] = s
			}
		}
	}
	w := m + 1
	dp := make([]float64, (n+1)*w)
	for i := 1; i <= n; i++ {
		for j := 1; j <= m; j++ {
			best := dp[(i-1)*w+j]
			if v := dp[i*w+j-1]; v > best {
				best = v
			}
			if s := scores[(i-1)*m+(j-1)]; s > 0 {
				if v := dp[(i-1)*w+j-1] + s; v > best {
					best = v
				}
			}
			dp[i*w+j] = best
		}
	}
	var rev [][2]int
	for i, j := n, m; i > 0 && j > 0; {
		if s := scores[(i-1)*m+(j-1)]; s > 0 && dp[(i-1)*w+j-1]+s == dp[i*w+j] {
			rev = append(rev, [2]int{olo + i - 1, nlo + j - 1})
			i--
			j--
			continue
		}
		if dp[(i-1)*w+j] == dp[i*w+j] {
			i--
			continue
		}
		j--
	}
	matches := make([][2]int, len(rev))
	for k := range rev {
		matches[k] = rev[len(rev)-1-k]
	}
	emitMatchedPairs(matches, olo, ohi, nlo, nhi, out)
}

func pairGapGreedy(oldTok, newTok [][]lexicalToken, olo, ohi, nlo, nhi int, out *[]Pair) {
	i, j := olo, nlo
	for i < ohi && j < nhi {
		bestA, bestB := -1, -1
		bestScore := 0.0
		limitA := min(ohi, i+pairWindow)
		limitB := min(nhi, j+pairWindow)
		for a := i; a < limitA; a++ {
			for b := j; b < limitB; b++ {
				s := lineSimilarity(oldTok[a], newTok[b])
				if s < pairThreshold {
					continue
				}
				if bestA < 0 || s > bestScore {
					bestA, bestB, bestScore = a, b, s
				}
			}
		}
		if bestA < 0 {
			*out = append(*out, Pair{Old: i, New: -1})
			i++
			continue
		}
		for k := i; k < bestA; k++ {
			*out = append(*out, Pair{Old: k, New: -1})
		}
		for k := j; k < bestB; k++ {
			*out = append(*out, Pair{Old: -1, New: k})
		}
		*out = append(*out, Pair{Old: bestA, New: bestB})
		i, j = bestA+1, bestB+1
	}
	for ; i < ohi; i++ {
		*out = append(*out, Pair{Old: i, New: -1})
	}
	for ; j < nhi; j++ {
		*out = append(*out, Pair{Old: -1, New: j})
	}
}

func emitMatchedPairs(matches [][2]int, olo, ohi, nlo, nhi int, out *[]Pair) {
	po, pn := olo, nlo
	for _, m := range matches {
		for po < m[0] {
			*out = append(*out, Pair{Old: po, New: -1})
			po++
		}
		for pn < m[1] {
			*out = append(*out, Pair{Old: -1, New: pn})
			pn++
		}
		*out = append(*out, Pair{Old: m[0], New: m[1]})
		po, pn = m[0]+1, m[1]+1
	}
	for ; po < ohi; po++ {
		*out = append(*out, Pair{Old: po, New: -1})
	}
	for ; pn < nhi; pn++ {
		*out = append(*out, Pair{Old: -1, New: pn})
	}
}
