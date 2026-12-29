package diffview

import (
	tea "charm.land/bubbletea/v2"

	crayondiff "samouly.fun/crayon/diff"
	"samouly.fun/twig/internal/diff"
)

// SyntaxReadyMsg delivers a background-built syntax index back to the model.
type SyntaxReadyMsg struct {
	key   rowSource
	index *crayondiff.Index
}

// PrefetchSyntaxCmd requests background indexing for a bounded window of the
// huge source under the viewport. Resident files stay on the eager first-paint
// path so they never flash from plain to colored after an async index lands.
// The command returns nil when there is nothing new to build or a build is
// already pending.
func (m Model) PrefetchSyntaxCmd() tea.Cmd {
	if !m.syntaxOn || m.synMeta == nil || (m.file == nil && m.doc == nil) {
		return nil
	}
	src, line := m.prefetchTarget()
	if src.file == nil {
		return nil
	}
	if src.to-src.from > hugeFileLines {
		return m.prefetchSyntaxSource(src, line)
	}
	return nil
}

func (m Model) prefetchTarget() (rowSource, diff.Line) {
	total := m.nrows()
	if total == 0 {
		return rowSource{}, diff.Line{}
	}
	top := min(max(0, m.topRow()), total-1)
	span := max(1, m.vpHeight())
	for row := top; row < total && row < top+span; row++ {
		r := m.rowAt(row)
		if r.pre {
			continue
		}
		l := r.line
		if !r.fullWidth {
			switch {
			case r.hasRight:
				l = r.right
			case r.hasLeft:
				l = r.left
			}
		}
		if l.Kind == diff.HunkHeader && l.New == 0 && l.Old == 0 {
			continue
		}
		return m.sourceAt(row), l
	}
	return m.sourceAt(top), diff.Line{}
}

func (m Model) prefetchSyntaxSource(src rowSource, l diff.Line) tea.Cmd {
	if m.synMeta == nil || src.to-src.from <= hugeFileLines {
		return nil
	}
	return m.prefetchWindowCmd(src, l, m.synMeta)
}

func (m Model) prefetchWindowCmd(src rowSource, l diff.Line, meta *synMeta) tea.Cmd {
	if !m.syntaxOn || src.file == nil || (l.New == 0 && l.Old == 0) {
		return nil
	}
	wantOld := l.Kind == diff.Deletion || l.New <= 0
	if src.combined() {
		wantOld = false
	}
	ln := l.New
	if wantOld {
		ln = l.Old
	}
	if ln <= 0 {
		return nil
	}
	// Prefetch the window after the one containing the current line.
	chunkStart := ((ln-1)/syntaxWindowLines+1)*syntaxWindowLines + 1
	chunkEnd := chunkStart + syntaxWindowLines
	var keySide int8
	if wantOld && !src.file.Paged() {
		keySide = 1
	}
	key := rowSource{
		file:     src.file,
		path:     src.path,
		from:     -chunkStart,
		to:       -chunkEnd,
		signCols: src.signColumns(),
		side:     keySide,
	}
	meta.mu.Lock()
	if meta.pending == nil {
		meta.pending = make(map[rowSource]bool)
	}
	if meta.pending[key] {
		meta.mu.Unlock()
		return nil
	}
	if _, ok := m.syn[key]; ok {
		meta.mu.Unlock()
		return nil
	}
	meta.pending[key] = true
	meta.mu.Unlock()
	return func() tea.Msg {
		idx := buildWindowIndex(src, chunkStart, chunkEnd, wantOld, meta)
		return SyntaxReadyMsg{key: key, index: idx}
	}
}

// applySyntaxReady stores a background-built index if it still belongs to the
// document on screen, clears its pending marker, and drops styled row caches so
// the next paint uses it.
func (m *Model) applySyntaxReady(msg SyntaxReadyMsg) {
	if m.synMeta != nil {
		m.synMeta.mu.Lock()
		delete(m.synMeta.pending, msg.key)
		m.synMeta.mu.Unlock()
	}
	if !m.syntaxOn || msg.key.file == nil {
		return
	}
	if m.file == nil || m.file != msg.key.file {
		// Multi-file documents keep their source indexes keyed by file too;
		// index maps are shared across blocks, so only reject a different
		// single-file document.
		if m.doc == nil {
			return
		}
	}
	m.ensureSyntaxState()
	m.synPut(msg.key, msg.index)
	m.cache.reset()
}
