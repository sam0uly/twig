// Package output renders a diff as text for the command line.
package output

import (
	"fmt"
	"strings"

	"samouly.fun/twig/crayon"
	crayondiff "samouly.fun/twig/crayon/diff"
	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/ui/styles"
)

const (
	ansiReset = "\x1b[0m"
	ansiDim   = "\x1b[2m"
	ansiGreen = "\x1b[32m"
	ansiRed   = "\x1b[31m"
	ansiCyan  = "\x1b[36m"
)

// CharmTone foreground SGR sequences for CLI --color patch syntax highlighting,
// derived from styles.SyntaxPalette so TUI and CLI colours never drift.
var syntaxANSI = buildSyntaxANSI()

func buildSyntaxANSI() [crayon.ClassCount]string {
	var out [crayon.ClassCount]string
	palette := styles.SyntaxPalette()
	for i, fg := range palette {
		if crayon.Class(i) == crayon.Plain || fg == nil {
			continue
		}
		r, g, b, _ := fg.RGBA()
		out[i] = fmt.Sprintf("\x1b[38;2;%d;%d;%dm", r>>8, g>>8, b>>8)
	}
	return out
}

const (
	nullPath     = "/dev/null"
	patchMaxLine = 2048
	patchMaxGap  = 4096
)

// PatchOptions configures how Patch renders diffs for CLI and pager output.
type PatchOptions struct {
	Color  bool
	Syntax bool
}

// Patch renders files as a unified patch. When color is true, ANSI colours
// and syntax highlighting are enabled.
func Patch(files []*diff.File, color bool) string {
	return PatchWithOptions(files, PatchOptions{Color: color, Syntax: color})
}

// PatchWithOptions renders files as a unified patch with explicit colour and
// syntax highlighting controls.
func PatchWithOptions(files []*diff.File, opts PatchOptions) string {
	var b strings.Builder
	for _, f := range files {
		if f == nil {
			continue
		}
		if !opts.Color {
			b.WriteString(filePatch(f))
			continue
		}
		if !opts.Syntax || f.Kind == diff.Unmerged {
			if raw := filePatch(f); raw != "" {
				b.WriteString(paint(raw))
			}
			continue
		}
		b.WriteString(paintFileDiff(f))
	}
	return b.String()
}

func filePatch(f *diff.File) string {
	if f.Kind == diff.Unmerged {
		// One column per parent has no plain patch form; print the rows anyway.
		var b strings.Builder
		b.WriteString("diff --cc ")
		b.WriteString(f.Path())
		b.WriteString("\n")
		for _, line := range f.Lines {
			b.WriteString(line.Text)
			b.WriteString("\n")
		}
		return b.String()
	}

	// Both sides are named even when one is missing; only --- and +++ say so.
	oldPath, newPath := f.Path(), f.Path()
	if f.OldPath != "" && f.OldPath != nullPath {
		oldPath = f.OldPath
	}
	if f.NewPath != "" && f.NewPath != nullPath {
		newPath = f.NewPath
	}
	from, to := "a/"+oldPath, "b/"+newPath
	oldSide, newSide := from, to
	switch f.Kind {
	case diff.Added:
		oldSide = nullPath
	case diff.Deleted:
		newSide = nullPath
	}

	var b strings.Builder
	b.WriteString("diff --git ")
	b.WriteString(from)
	b.WriteString(" ")
	b.WriteString(to)
	b.WriteString("\n")
	if f.Binary {
		b.WriteString("Binary files ")
		b.WriteString(oldSide)
		b.WriteString(" and ")
		b.WriteString(newSide)
		b.WriteString(" differ\n")
		return b.String()
	}

	modeChanged := f.OldMode != "" && f.NewMode != "" && f.OldMode != f.NewMode
	renamed := f.Kind == diff.Renamed && f.OldPath != "" && f.NewPath != f.OldPath
	if len(f.Hunks) == 0 && !modeChanged && !renamed {
		return ""
	}
	switch {
	case f.Kind == diff.Added && f.NewMode != "":
		b.WriteString("new file mode ")
		b.WriteString(f.NewMode)
		b.WriteString("\n")
	case f.Kind == diff.Deleted && f.OldMode != "":
		b.WriteString("deleted file mode ")
		b.WriteString(f.OldMode)
		b.WriteString("\n")
	case modeChanged:
		b.WriteString("old mode ")
		b.WriteString(f.OldMode)
		b.WriteString("\nnew mode ")
		b.WriteString(f.NewMode)
		b.WriteString("\n")
	}
	if renamed {
		b.WriteString("rename from ")
		b.WriteString(f.OldPath)
		b.WriteString("\nrename to ")
		b.WriteString(f.NewPath)
		b.WriteString("\n")
	}
	if len(f.Hunks) == 0 {
		return b.String()
	}
	b.WriteString("--- ")
	b.WriteString(oldSide)
	b.WriteString("\n+++ ")
	b.WriteString(newSide)
	b.WriteString("\n")
	for i := range f.Hunks {
		b.WriteString(f.HunkPatch(i))
	}
	return b.String()
}

// StripANSI removes ANSI CSI (ECMA-48 final bytes 0x40..0x7E) and OSC
// (BEL- or ST-terminated) escape sequences an upstream program added.
func StripANSI(src string) string {
	if strings.IndexByte(src, '\x1b') < 0 {
		return src
	}
	var b strings.Builder
	b.Grow(len(src))
	for i := 0; i < len(src); i++ {
		if src[i] != '\x1b' || i+1 >= len(src) {
			b.WriteByte(src[i])
			continue
		}
		switch src[i+1] {
		case '[':
			// ECMA-48 CSI ends at the first final byte in 0x40..0x7E.
			j := i + 2
			for j < len(src) && (src[j] < 0x40 || src[j] > 0x7e) {
				j++
			}
			i = j
		case ']':
			// OSC ends at BEL (\x07) or ST (\x1b\\).
			j := i + 2
			for j < len(src) {
				if src[j] == '\x07' {
					break
				}
				if src[j] == '\x1b' && j+1 < len(src) && src[j+1] == '\\' {
					j++
					break
				}
				j++
			}
			i = j
		default:
			b.WriteByte(src[i])
		}
	}
	return b.String()
}

// parseHunkRange extracts the old and new start lines and line counts from a
// unified diff hunk header ("@@ -a,b +c,d @@"). An omitted count defaults to 1.
func parseHunkRange(line string) (oldStart, oldCount, newStart, newCount int, ok bool) {
	if !strings.HasPrefix(line, "@@ ") {
		return 0, 0, 0, 0, false
	}
	end := strings.Index(line[3:], " @@")
	if end < 0 {
		return 0, 0, 0, 0, false
	}
	hdr := line[3 : 3+end]
	haveOld, haveNew := false, false
	for field := range strings.FieldsSeq(hdr) {
		if len(field) < 2 {
			continue
		}
		sign := field[0]
		if sign != '-' && sign != '+' {
			continue
		}
		rest := field[1:]
		start, count := 0, 1
		if before, after, ok := strings.Cut(rest, ","); ok {
			s, ok1 := parseUint(before)
			c, ok2 := parseUint(after)
			if !ok1 || !ok2 {
				continue
			}
			start, count = s, c
		} else {
			s, ok1 := parseUint(rest)
			if !ok1 {
				continue
			}
			start = s
		}
		if sign == '-' && !haveOld {
			oldStart, oldCount, haveOld = start, count, true
		} else if sign == '+' && !haveNew {
			newStart, newCount, haveNew = start, count, true
		}
	}
	if !haveOld || !haveNew {
		return 0, 0, 0, 0, false
	}
	return oldStart, oldCount, newStart, newCount, true
}

func parseUint(s string) (int, bool) {
	if len(s) == 0 {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// parseHunkCounts extracts the old and new line counts from a unified diff
// hunk header ("@@ -a,b +c,d @@"). An omitted count defaults to 1.
func parseHunkCounts(line string) (oldCount, newCount int, ok bool) {
	_, oldCount, _, newCount, ok = parseHunkRange(line)
	return oldCount, newCount, ok
}

// fileFirstLines returns source line 1 (without diff sign or line terminator)
// for the old and new sides of f when available from stored metadata, paged
// source, or hunk 1.
func fileFirstLines(f *diff.File) (oldFirst, newFirst string) {
	if f == nil {
		return "", ""
	}
	oldFirst, newFirst = f.OldFirstLine, f.NewFirstLine
	if f.Paged() {
		if newFirst == "" {
			if line, ok := f.SourceLine(false, 1); ok {
				newFirst = line
			}
		}
		if oldFirst == "" {
			if line, ok := f.SourceLine(true, 1); ok {
				oldFirst = line
			}
		}
		return oldFirst, newFirst
	}

	hasOld := oldFirst != ""
	hasNew := newFirst != ""
	if (hasOld && hasNew) || len(f.Hunks) == 0 {
		return oldFirst, newFirst
	}
	h, ok := f.HunkAt(0)
	if !ok {
		return oldFirst, newFirst
	}
	oldStart, _, newStart, _, hdrOK := parseHunkRange(h.Header)
	curOld, curNew := oldStart, newStart
	for _, l := range h.Lines {
		if (hasOld || (hdrOK && oldStart != 1)) && (hasNew || (hdrOK && newStart != 1)) {
			break
		}
		if len(l.Text) < 1 {
			continue
		}
		switch l.Kind {
		case diff.Context:
			o, n := l.Old, l.New
			if o == 0 && hdrOK {
				o = curOld
			}
			if n == 0 && hdrOK {
				n = curNew
			}
			if o == 1 && !hasOld {
				oldFirst = l.Text[1:]
				hasOld = true
			}
			if n == 1 && !hasNew {
				newFirst = l.Text[1:]
				hasNew = true
			}
			curOld++
			curNew++
		case diff.Deletion:
			o := l.Old
			if o == 0 && hdrOK {
				o = curOld
			}
			if o == 1 && !hasOld {
				oldFirst = l.Text[1:]
				hasOld = true
			}
			curOld++
		case diff.Addition:
			n := l.New
			if n == 0 && hdrOK {
				n = curNew
			}
			if n == 1 && !hasNew {
				newFirst = l.Text[1:]
				hasNew = true
			}
			curNew++
		}
	}
	return oldFirst, newFirst
}

// fileFirstLine returns source line 1 of f for language detection, preferring
// the new side over a deleted old line 1 so newly added shebangs detect cleanly.
func fileFirstLine(f *diff.File) string {
	oldFirst, newFirst := fileFirstLines(f)
	if newFirst != "" {
		return newFirst
	}
	return oldFirst
}

// paintFileDiff renders one file's unified patch directly from its parsed
// structure with ANSI diff colours and syntax highlighting, avoiding a
// serialize-split-reparse round-trip.
func paintFileDiff(f *diff.File) string {
	if f == nil {
		return ""
	}
	if f.Kind == diff.Unmerged {
		raw := filePatch(f)
		if raw == "" {
			return ""
		}
		return paint(raw)
	}

	// Both sides are named even when one is missing; only --- and +++ say so.
	oldPath, newPath := f.Path(), f.Path()
	if f.OldPath != "" && f.OldPath != nullPath {
		oldPath = f.OldPath
	}
	if f.NewPath != "" && f.NewPath != nullPath {
		newPath = f.NewPath
	}
	from, to := "a/"+oldPath, "b/"+newPath
	oldSide, newSide := from, to
	switch f.Kind {
	case diff.Added:
		oldSide = nullPath
	case diff.Deleted:
		newSide = nullPath
	}

	modeChanged := f.OldMode != "" && f.NewMode != "" && f.OldMode != f.NewMode
	renamed := f.Kind == diff.Renamed && f.OldPath != "" && f.NewPath != f.OldPath
	if !f.Binary && len(f.Hunks) == 0 && !modeChanged && !renamed {
		return ""
	}

	var b strings.Builder
	writeDim := func(line string) {
		b.WriteString(ansiDim)
		b.WriteString(line)
		b.WriteString(ansiReset)
		b.WriteByte('\n')
	}

	writeDim("diff --git " + from + " " + to)
	if f.Binary {
		b.WriteString("Binary files ")
		b.WriteString(oldSide)
		b.WriteString(" and ")
		b.WriteString(newSide)
		b.WriteString(" differ\n")
		return b.String()
	}

	switch {
	case f.Kind == diff.Added && f.NewMode != "":
		writeDim("new file mode " + f.NewMode)
	case f.Kind == diff.Deleted && f.OldMode != "":
		writeDim("deleted file mode " + f.OldMode)
	case modeChanged:
		writeDim("old mode " + f.OldMode)
		writeDim("new mode " + f.NewMode)
	}
	if renamed {
		writeDim("rename from " + f.OldPath)
		writeDim("rename to " + f.NewPath)
	}
	if len(f.Hunks) == 0 {
		return b.String()
	}
	writeDim("--- " + oldSide)
	writeDim("+++ " + newSide)

	lang := crayon.Detect(f.Path(), fileFirstLine(f))
	if lang == nil {
		for i := range f.Hunks {
			h, ok := f.HunkAt(i)
			if !ok {
				continue
			}
			b.WriteString(ansiCyan)
			b.WriteString(h.Header)
			b.WriteString(ansiReset)
			b.WriteByte('\n')
			for _, l := range h.Lines {
				switch l.Kind {
				case diff.Addition:
					b.WriteString(ansiGreen)
					b.WriteString(l.Text)
					b.WriteString(ansiReset)
				case diff.Deletion:
					b.WriteString(ansiRed)
					b.WriteString(l.Text)
					b.WriteString(ansiReset)
				default:
					b.WriteString(l.Text)
				}
				b.WriteByte('\n')
			}
		}
		return b.String()
	}

	hunks := make([]diff.Hunk, len(f.Hunks))
	totalLines := 0
	for i := range f.Hunks {
		if h, ok := f.HunkAt(i); ok {
			hunks[i] = h
			totalLines += len(h.Lines)
		}
	}

	var (
		seedLoaded         bool
		oldFirst, newFirst string
	)
	seedLines := func() (string, string) {
		if !seedLoaded {
			oldFirst, newFirst = fileFirstLines(f)
			seedLoaded = true
		}
		return oldFirst, newFirst
	}

	bld := crayondiff.NewBuilderCap(lang, totalLines)
	bld.SetMaxLineBytes(patchMaxLine)
	paged := f.Paged()
	lastOld, lastNew := 0, 0
	for _, h := range hunks {
		if h.Header == "" && len(h.Lines) == 0 {
			continue
		}
		hOldStart, _, hNewStart, _, hdrOK := parseHunkRange(h.Header)
		curOld, curNew := hOldStart, hNewStart
		if !hdrOK {
			curOld, curNew = lastOld+1, lastNew+1
		}
		for _, l := range h.Lines {
			if len(l.Text) < 1 {
				continue
			}
			switch l.Kind {
			case diff.Addition:
				newN := l.New
				if newN <= 0 {
					newN = curNew
				}
				curNew = newN + 1
				if newGap := newN - lastNew - 1; newGap > 0 {
					if paged && newGap <= patchMaxGap {
						for ln := lastNew + 1; ln < newN; ln++ {
							if line, ok := f.SourceLine(false, ln); ok {
								bld.SkipNew(line)
							}
						}
					} else {
						if lastNew > 0 {
							bld.ResetNew()
						}
						if newN > 1 {
							_, nf := seedLines()
							bld.SeedMidFile("", nf, 0, newN)
						}
					}
				}
				bld.New(l.Text[1:], newN)
				if newN > lastNew {
					lastNew = newN
				}
			case diff.Deletion:
				oldN := l.Old
				if oldN <= 0 {
					oldN = curOld
				}
				curOld = oldN + 1
				if oldGap := oldN - lastOld - 1; oldGap > 0 {
					if paged && oldGap <= patchMaxGap {
						for ln := lastOld + 1; ln < oldN; ln++ {
							if line, ok := f.SourceLine(true, ln); ok {
								bld.SkipOld(line)
							}
						}
					} else {
						if lastOld > 0 {
							bld.ResetOld()
						}
						if oldN > 1 {
							of, _ := seedLines()
							bld.SeedMidFile(of, "", oldN, 0)
						}
					}
				}
				bld.Old(l.Text[1:], oldN)
				if oldN > lastOld {
					lastOld = oldN
				}
			case diff.Context:
				oldN, newN := l.Old, l.New
				if oldN <= 0 {
					oldN = curOld
				}
				if newN <= 0 {
					newN = curNew
				}
				curOld = oldN + 1
				curNew = newN + 1
				oldGap := oldN - lastOld - 1
				newGap := newN - lastNew - 1
				if oldGap > 0 || newGap > 0 {
					if paged && oldGap == newGap && oldGap > 0 && oldGap <= patchMaxGap {
						for k := range oldGap {
							ol, hasOld := f.SourceLine(true, lastOld+1+k)
							nl, hasNew := f.SourceLine(false, lastNew+1+k)
							if hasOld && hasNew && ol == nl {
								bld.SkipContext(ol)
							} else {
								if hasOld {
									bld.SkipOld(ol)
								}
								if hasNew {
									bld.SkipNew(nl)
								}
							}
						}
					} else {
						canSkipOld := paged && oldGap <= patchMaxGap
						canSkipNew := paged && newGap <= patchMaxGap
						if oldGap > 0 && !canSkipOld && newGap > 0 && !canSkipNew && lastOld > 0 && lastNew > 0 {
							bld.Reset()
						} else {
							if oldGap > 0 && !canSkipOld && lastOld > 0 {
								bld.ResetOld()
							}
							if newGap > 0 && !canSkipNew && lastNew > 0 {
								bld.ResetNew()
							}
						}
						if oldGap > 0 && canSkipOld {
							for ln := lastOld + 1; ln < oldN; ln++ {
								if line, ok := f.SourceLine(true, ln); ok {
									bld.SkipOld(line)
								}
							}
						}
						if newGap > 0 && canSkipNew {
							for ln := lastNew + 1; ln < newN; ln++ {
								if line, ok := f.SourceLine(false, ln); ok {
									bld.SkipNew(line)
								}
							}
						}
						seedOld, seedNew := 0, 0
						if oldGap > 0 && !canSkipOld && oldN > 1 {
							seedOld = oldN
						}
						if newGap > 0 && !canSkipNew && newN > 1 {
							seedNew = newN
						}
						if seedOld > 1 || seedNew > 1 {
							of, nf := seedLines()
							bld.SeedMidFile(of, nf, seedOld, seedNew)
						}
					}
				}
				bld.Context(l.Text[1:], oldN, newN)
				if oldN > lastOld {
					lastOld = oldN
				}
				if newN > lastNew {
					lastNew = newN
				}
			}
		}
	}

	idx := bld.Build()
	lastOld, lastNew = 0, 0
	for _, h := range hunks {
		if h.Header == "" && len(h.Lines) == 0 {
			continue
		}
		b.WriteString(ansiCyan)
		b.WriteString(h.Header)
		b.WriteString(ansiReset)
		b.WriteByte('\n')
		hOldStart, _, hNewStart, _, hdrOK := parseHunkRange(h.Header)
		curOld, curNew := hOldStart, hNewStart
		if !hdrOK {
			curOld, curNew = lastOld+1, lastNew+1
		}
		for _, l := range h.Lines {
			switch l.Kind {
			case diff.Addition:
				newN := l.New
				if newN <= 0 {
					newN = curNew
				}
				curNew = newN + 1
				if newN > lastNew {
					lastNew = newN
				}
				b.WriteString(renderPatchLine(l.Text, ansiGreen, idx.New(newN)))
			case diff.Deletion:
				oldN := l.Old
				if oldN <= 0 {
					oldN = curOld
				}
				curOld = oldN + 1
				if oldN > lastOld {
					lastOld = oldN
				}
				b.WriteString(renderPatchLine(l.Text, ansiRed, idx.Old(oldN)))
			case diff.Context:
				oldN, newN := l.Old, l.New
				if oldN <= 0 {
					oldN = curOld
				}
				if newN <= 0 {
					newN = curNew
				}
				curOld = oldN + 1
				curNew = newN + 1
				if oldN > lastOld {
					lastOld = oldN
				}
				if newN > lastNew {
					lastNew = newN
				}
				var toks []crayon.Token
				if newN > 0 {
					toks = idx.New(newN)
				} else {
					toks = idx.Old(oldN)
				}
				b.WriteString(renderPatchLine(l.Text, "", toks))
			default:
				b.WriteString(l.Text)
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// isPatchHeader reports whether line is a git unified-diff metadata line.
func isPatchHeader(line string) bool {
	return strings.HasPrefix(line, "diff --git") ||
		strings.HasPrefix(line, "diff --cc ") ||
		strings.HasPrefix(line, "+++") ||
		strings.HasPrefix(line, "---") ||
		strings.HasPrefix(line, "index ") ||
		strings.HasPrefix(line, "new file mode") ||
		strings.HasPrefix(line, "deleted file mode") ||
		strings.HasPrefix(line, "old mode") ||
		strings.HasPrefix(line, "new mode") ||
		strings.HasPrefix(line, "rename from ") ||
		strings.HasPrefix(line, "rename to ")
}

// patchFirstLine returns the first source line (line 1) of a patch when a hunk
// begins at line 1, preferring the new side over a deleted old line 1 so
// newly added shebangs detect cleanly.
func patchFirstLine(lines []string) string {
	for i, line := range lines {
		oldStart, oldCount, newStart, newCount, ok := parseHunkRange(line)
		if !ok {
			continue
		}
		wantOld := oldStart == 1 && oldCount > 0
		wantNew := newStart == 1 && newCount > 0
		if !wantOld && !wantNew {
			continue
		}
		curOld, curNew := oldStart, newStart
		oldRem, newRem := oldCount, newCount
		oldFirst := ""
		sawOld := false
		for j := i + 1; j < len(lines); j++ {
			if oldRem <= 0 && newRem <= 0 {
				break
			}
			row := lines[j]
			if len(row) < 1 {
				break
			}
			switch row[0] {
			case ' ':
				if wantNew && curNew == 1 {
					return row[1:]
				}
				if wantOld && curOld == 1 && !sawOld {
					oldFirst = row[1:]
					sawOld = true
				}
				curOld++
				curNew++
				oldRem--
				newRem--
			case '+':
				if wantNew && curNew == 1 {
					return row[1:]
				}
				curNew++
				newRem--
			case '-':
				if wantOld && curOld == 1 && !sawOld {
					oldFirst = row[1:]
					sawOld = true
				}
				curOld++
				oldRem--
			case '\\':
				continue
			default:
				return oldFirst
			}
			if (!wantNew || curNew > 1) && (!wantOld || sawOld || curOld > 1) {
				break
			}
		}
		return oldFirst
	}
	return ""
}

// renderPatchLine renders one diff line with syntax foreground colours while
// preserving the diff sign and base colour on plain text, avoiding redundant
// SGR reset/re-apply transitions across adjacent spans and at line end.
func renderPatchLine(line, base string, toks []crayon.Token) string {
	if len(line) == 0 {
		return ""
	}
	if len(toks) == 0 {
		if base == "" {
			return line
		}
		return base + line + ansiReset
	}
	body := line[1:]
	var b strings.Builder
	b.Grow(len(line) * 2)

	cur := ""
	setSGR := func(want string) {
		if want == cur {
			return
		}
		if want == "" {
			b.WriteString(ansiReset)
			cur = ""
			return
		}
		b.WriteString(want)
		cur = want
	}

	setSGR(base)
	b.WriteByte(line[0])

	pos := 0
	for _, w := range toks {
		start, end, class := w.Unpack()
		s := max(pos, min(int(start), len(body)))
		e := min(int(end), len(body))
		if s > pos {
			setSGR(base)
			b.WriteString(body[pos:s])
			pos = s
		}
		if e > pos {
			if int(class) < len(syntaxANSI) && syntaxANSI[class] != "" {
				setSGR(syntaxANSI[class])
			} else {
				setSGR(base)
			}
			b.WriteString(body[pos:e])
			pos = e
		}
	}
	if pos < len(body) {
		setSGR(base)
		b.WriteString(body[pos:])
	}
	if cur != "" {
		b.WriteString(ansiReset)
	}
	return b.String()
}

// paint colours a patch line by line, tracking unified hunk boundaries so
// deleted "---" and added "+++" code lines stay red/green instead of dimming
// as headers.
func paint(src string) string {
	lines := strings.Split(src, "\n")
	oldRem, newRem := 0, 0
	inHunk := false
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "diff --git ") || strings.HasPrefix(line, "diff --cc "):
			inHunk = false
			oldRem, newRem = 0, 0
			lines[i] = ansiDim + line + ansiReset
		case strings.HasPrefix(line, "@@") && (!inHunk || (oldRem <= 0 && newRem <= 0)):
			oc, nc, ok := parseHunkCounts(line)
			if ok {
				oldRem, newRem = oc, nc
				inHunk = true
			} else {
				// Combined diff "@@@ ... @@@": stay outside unified counts.
				inHunk = false
				oldRem, newRem = 0, 0
			}
			lines[i] = ansiCyan + line + ansiReset
		case (!inHunk || (oldRem <= 0 && newRem <= 0)) && isPatchHeader(line):
			inHunk = false
			oldRem, newRem = 0, 0
			lines[i] = ansiDim + line + ansiReset
		case strings.HasPrefix(line, "+"):
			if inHunk && newRem > 0 {
				newRem--
			}
			lines[i] = ansiGreen + line + ansiReset
		case strings.HasPrefix(line, "-"):
			if inHunk && oldRem > 0 {
				oldRem--
			}
			lines[i] = ansiRed + line + ansiReset
		case inHunk && strings.HasPrefix(line, " "):
			if oldRem > 0 {
				oldRem--
			}
			if newRem > 0 {
				newRem--
			}
		}
	}
	return strings.Join(lines, "\n")
}
