package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/ultraviolet/layout"
	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/config"
	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/git"
	"samouly.fun/twig/internal/notes"
	"samouly.fun/twig/internal/ui/components/composer"
	"samouly.fun/twig/internal/ui/components/diffview"
	"samouly.fun/twig/internal/ui/components/filelist"
	"samouly.fun/twig/internal/ui/components/searchbar"
	"samouly.fun/twig/internal/ui/components/statusbar"
	"samouly.fun/twig/internal/ui/styles"
	"samouly.fun/twig/internal/watch"
)

const (
	// statusMessageTimeout is how long a notice lives in total: the text rests
	// for messageHold, then scrambles out for the notice duration.
	statusMessageTimeout = time.Second * 3
	// messageHold is the rest before the exit scramble starts, so the whole
	// notice, exit included, still costs statusMessageTimeout.
	messageHold = statusMessageTimeout - statusbar.NoticeDuration
	// prefetchRadius is how many neighbouring files are queued ahead of the cursor.
	prefetchRadius = 2
	// readOnlyNotice is what a write key says over a commit or a range: there
	// is no index behind that diff to write to.
	readOnlyNotice = "this diff is read only"
)

// Options configures the TUI.
type Options struct {
	// Document is a diff read from outside the repository, which is what the
	// pager hands over: there is no worktree behind it, so nothing refreshes,
	// nothing is staged, and no ref can be reloaded.
	Document *diff.Diff
	Config   config.Config
	// ConfigPath is the config file twig read and writes toggles back to.
	ConfigPath string
	Source     git.Source
	// ShowAllChanges opens a live worktree or index in the all-changes document.
	// Commit, range, and standard-input diffs already open as one document.
	ShowAllChanges bool
	ShowLogPicker  bool
}

type state int

const (
	stateShowList state = iota
	stateCompose
	// stateConfirm is the discard dialog, the only modal guarding an irreversible
	// action.
	stateConfirm
	stateFatal
)

type focus int

const (
	focusSidebar focus = iota
	focusMain
	focusCommitFiles
)

var contextCycle = []int{0, 1, 3, 5, 8}

// Run starts the twig TUI.
func Run(ctx context.Context, opts Options) error {
	// Opening the repository and resolving HEAD happens in a command: the first frame
	// must never wait for git.
	m := newModel(opts, "", "")
	m.readOwner = newReadOwnership(ctx)
	if !m.pinned {
		m.statusPending = true
		m.statusSeq++
	}

	p := tea.NewProgram(m, tea.WithContext(ctx))
	final, err := p.Run()
	shutdownModel(final, m)
	return err
}

type readStream uint8

const (
	fileRead readStream = iota
	commitRead
	allRead
	blockRead
	prefetchRead
	statusRead
)

type readCall struct {
	ctx    context.Context
	cancel context.CancelFunc
}

type readOwnership struct {
	mu     sync.Mutex
	root   context.Context
	cancel context.CancelFunc
	active map[readStream]readCall
	closed bool
}

func newReadOwnership(parent context.Context) *readOwnership {
	if parent == nil {
		parent = context.Background()
	}
	root, cancel := context.WithCancel(parent)
	return &readOwnership{root: root, cancel: cancel, active: make(map[readStream]readCall)}
}

func (o *readOwnership) base() context.Context {
	if o == nil {
		return context.Background()
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.root
}

func (o *readOwnership) begin(stream readStream) context.Context {
	if o == nil {
		return context.Background()
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if previous, ok := o.active[stream]; ok {
		previous.cancel()
	}
	ctx, cancel := context.WithCancel(o.root)
	if o.closed {
		cancel()
	} else {
		o.active[stream] = readCall{ctx: ctx, cancel: cancel}
	}
	return ctx
}

func (o *readOwnership) current(stream readStream) context.Context {
	if o == nil {
		return context.Background()
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if call, ok := o.active[stream]; ok {
		return call.ctx
	}
	return o.root
}

func (o *readOwnership) stop(stream readStream) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if call, ok := o.active[stream]; ok {
		call.cancel()
		delete(o.active, stream)
	}
}

func (o *readOwnership) shutdown() {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.closed = true
	o.cancel()
	for stream, call := range o.active {
		call.cancel()
		delete(o.active, stream)
	}
}

func shutdownModel(final tea.Model, initial model) {
	initial.readOwner.shutdown()
	if finalModel, ok := final.(model); ok {
		finalModel.readOwner.shutdown()
		// Release the inotify descriptor and the goroutines parked on it.
		finalModel.shutdownWatch()
		return
	}
	m := initial
	m.shutdownWatch()
}

func (m model) readContext() context.Context {
	return m.readOwner.base()
}

func (m model) beginRead(stream readStream) context.Context {
	return m.readOwner.begin(stream)
}

func (m model) currentRead(stream readStream) context.Context {
	return m.readOwner.current(stream)
}

func (m model) cancelRead(stream readStream) {
	m.readOwner.stop(stream)
}

func (m *model) invalidateFileRead() {
	m.seq++
	m.cancelRead(fileRead)
}

func (m *model) invalidateCommitRead() {
	m.commitSeq++
	m.cancelRead(commitRead)
}

func (m *model) invalidateBlockReads() {
	m.blockSeq++
	m.blockBusy = false
	m.blockWork = nil
	m.cancelRead(blockRead)
}

func (m *model) invalidateAllRead() {
	m.allGen++
	m.cancelRead(allRead)
	m.invalidateBlockReads()
}

func (m *model) leaveContentTab(tab int) {
	if tab == filelist.TabCommits {
		m.invalidateCommitRead()
		return
	}
	m.invalidateFileRead()
	m.invalidateAllRead()
}

func (m model) fileContentActive() bool {
	return !m.pinned && m.files.Tab() == filelist.TabFiles && !m.allChanges
}

func (m model) commitContentActive() bool {
	return !m.pinned && m.files.Tab() == filelist.TabCommits
}

func (m model) allContentActive() bool {
	return !m.pinned && m.files.Tab() == filelist.TabFiles && m.allChanges
}

// model is the root tea.Model.
type model struct {
	cfg     config.Config
	cfgPath string
	// cfgStamp fingerprints the config file, so an outside edit is picked up.
	cfgStamp      string
	configTicking bool
	notesStamp    string
	// noteWrapWidth is what the notes on screen were wrapped to.
	noteWrapWidth int
	src           git.Source
	// pinned is true when the viewer was opened on a commit or a range: there is
	// no live worktree behind that diff, so it is read only and never refreshes.
	pinned bool
	// fromStdin marks a document read on standard input: no repository to poll,
	// watch or read a log from, and no ref to reload.
	fromStdin bool
	// pendingDoc is a document waiting for the first window size, which is the
	// only width its notes can be wrapped at.
	pendingDoc *diff.Diff
	branch     string
	project    string

	width, height int
	styles        styles.Styles
	keys          KeyMap

	// undo is the bounded stack of operations that can be reversed exactly.
	undo []git.Undo
	// stageAnchor is where the cursor was when an operation started, so the reload
	// puts the reader back instead of at the top.
	stageAnchor *diffview.CursorAnchor
	// anchorWait holds the restore back until the document it named has been replaced,
	// or the two scrolls fight.
	anchorWait bool
	// liveNews is what each path looked like when the viewer last saw it.
	liveNews  map[livePath]*liveFile
	liveOrder []livePath
	liveBytes int
	// allFollow is the file a rebuilt all-changes document opens on, until spent.
	allFollow       string
	allFollowStaged bool
	allFollowLine   diff.Line
	allFollowOK     bool
	// allEntries is the listing the all-changes document was built from, which tells a
	// changed file from a changed set of files.
	allEntries []filelist.Entry
	allSides   []diffview.BlockSide
	// followBack is the file the reader was on, so a false alarm can be undone.
	followBack sideRef
	// advanceList marks a whole-file operation: the reader is moved on to the
	// next file once the list has been rebuilt.
	advanceList bool
	// confirm is the pending discard, empty unless state is stateConfirm.
	confirm *confirmState

	// d is the diff being browsed.
	d *diff.Diff
	// loaded marks the first status load.
	loaded bool
	// logLoaded keeps an empty commit list distinct from one still loading.
	logLoaded bool
	// lastLoaded tracks which file diff the main pane shows.
	lastLoaded struct {
		path   string
		staged bool
	}
	// reloadPending marks a refresh that must re-read the file on screen.
	reloadPending bool
	message       string
	// noticeKind, noticeSince and noticeTicking drive the footer notice: the
	// colour family, when it arrived, and whether its scramble is still running.
	noticeKind    styles.NoticeKind
	noticeSince   time.Time
	noticeLeft    time.Time
	noticeTicking bool
	// searchApplied keeps the query on screen, muted, after the input closes.
	searchApplied bool
	err           error
	state         state
	help          bool
	focus         focus

	// showLeft and showRight control the sidebar panes.
	showLeft  bool
	showRight bool

	// allChanges shows every change in one virtual document.
	allChanges bool
	allLoading bool
	// allGen numbers the running all-changes load, so stale chunks are dropped.
	allGen    int
	blockSeq  int
	blockBusy bool
	blockWork map[livePath]*diff.File
	// allPendingJump defers the jump to a file until its band arrives.
	allPendingJump bool
	// allAdds and allDels total the document's stats, which the header shows.
	allAdds, allDels int
	// allAnchor is where the reader was when a refresh replaced the document, and
	// allRestore carries it to the end of the rebuild; -1 when there is nothing.
	allAnchor, allRestore int

	// playground is a disposable bonsai tended while there is nothing to browse.
	playground pixelPlayground
	// welcomeFrame counts visible spring ticks for lifecycle tests and diagnostics.
	welcomeFrame int
	// welcomeTicking keeps one playground tick chain alive at most.
	welcomeTicking bool
	// spinnerTicking keeps the spinner chain to one per load.
	spinnerTicking bool
	// pushing marks a push in flight, which the footer shows while it lasts.
	pushing bool

	// watcher reports filesystem activity. watchOff records that there is no watcher
	// to have, watchStarting covers one still being created.
	watcher       *watch.Watcher
	watchOwner    *watchOwnership
	watchOff      bool
	watchStarting bool
	// watchPaths are the changed paths the current watch set was built from.
	watchPaths []string
	// watchHealth is what the watcher is actually doing, which the footer shows.
	watchHealth watch.Health
	// watchSuspect marks a watcher that keeps missing changes the poll finds.
	watchSuspect bool
	// watchLastEvent is when the watcher last reported activity.
	watchLastEvent time.Time
	// statusPending marks a status run in flight, so nothing stacks a second one.
	statusPending bool
	statusSeq     int
	pollGen       int
	// repoFingerprint is the tree state last painted; a refresh with the same one is
	// dropped without touching the view.
	repoFingerprint string
	// statusCost is how long the last status run took, which sets the poll interval.
	statusCost time.Duration

	// commit is the commit inspected on the commits tab.
	commit git.Commit
	// amend makes the next commit replace HEAD instead of adding to it.
	amend bool
	// commitFileList holds the files of that commit for the right sidebar.
	commitFileList []*diff.File

	readOwner *readOwnership
	// cache holds recently generated diffs so navigating back is instant.
	cache *diffCache
	// prefetchAt is the file index whose neighbours are already queued.
	prefetchAt int
	// seq numbers the latest file selection, so stale loads are dropped.
	seq int
	// commitSeq numbers the latest commit selection, kept apart from seq so neither
	// discards the other.
	commitSeq int

	// The panes are held behind pointers: Bubble Tea copies the model by value on every
	// message, and a fresh copy of five component models is hundreds of kilobytes.
	files   *filelist.Model
	view    *diffview.Model
	status  *statusbar.Model
	search  *searchbar.Model
	compose *composer.Model

	// The note store, and the input row while a note is being typed.
	noteStore     notes.Store
	notesPath     string
	notesRoot     string
	noteMode      bool
	notePath      string
	noteLine      int
	noteRow       int
	noteInput     textarea.Model
	noteDraftRows int
	noteTag       notes.Tag
	spinner       spinner.Model

	// pane rects, computed by setSize.
	sideRect       uv.Rectangle
	mainRect       uv.Rectangle
	commitFilesRct uv.Rectangle
}

func newModel(opts Options, branch, project string) model {
	st := styles.New()
	startAll := opts.ShowAllChanges && !opts.Source.Pinned() && opts.Document == nil

	m := model{
		cache:      newDiffCache(cacheBytes),
		prefetchAt: -1,
		allAnchor:  -1,
		allRestore: -1,
		// The sidebars follow the config, and H/L flip them from there: the
		// diff gets the whole window unless one was asked for.
		showLeft:   opts.Config.ShowLeftSidebar,
		showRight:  opts.Config.ShowRightSidebar,
		cfg:        opts.Config,
		cfgPath:    opts.ConfigPath,
		cfgStamp:   fileStamp(opts.ConfigPath),
		src:        opts.Source,
		pinned:     opts.Source.Pinned() || opts.Document != nil,
		allChanges: startAll,
		branch:     branch,
		project:    project,
		styles:     st,
		keys:       DefaultKeyMap(),
		playground: newPixelPlayground(),
		state:      stateShowList,
		focus:      focusMain,
		files:      newFilelist(st),
		view:       newDiffview(opts.Config.SmoothScroll, st),
		status:     newStatusbar(st),
		search:     newSearchbar(st),
		noteInput:  newNoteInput(),
		compose:    newComposer(st),
		spinner:    spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(st.SpinnerStyle())),
		watchOwner: &watchOwnership{},
		readOwner:  newReadOwnership(context.Background()),
	}
	m.view.SetWrap(opts.Config.Wrap)
	m.view.SetLineNumbers(opts.Config.LineNumbers)
	m.view.SetSplit(opts.Config.SplitView)
	m.view.SetSyntax(opts.Config.Syntax)
	m.view.SetBorderless(opts.Config.Borderless)
	// A document from standard input is applied once the window size is known:
	// laying it out at a width twig has not been told yet wraps every note into
	// one character per row.
	m.pendingDoc = opts.Document
	if opts.ShowLogPicker {
		m.files.SetTab(filelist.TabCommits)
	}
	return m
}

func (m model) Init() tea.Cmd {
	if m.fromStdin {
		// Nothing on standard input can be reloaded, watched or staged.
		return tea.Batch(tea.RequestBackgroundColor, configTick())
	}
	if m.pinned {
		// A commit or a range is a fixed diff: no status poll, no watcher, no log.
		return tea.Batch(
			tea.RequestBackgroundColor,
			loadRepoInfoCmd(m.readContext()),
			loadPinnedCmd(m.readContext(), m.src, m.diffOptions()),
			configTick(),
		)
	}
	return tea.Batch(
		tea.RequestBackgroundColor,
		loadRepoInfoCmd(m.readContext()),
		loadStatusCmd(m.beginRead(statusRead), m.statusSeq, false),
		loadNotesCmd(),
		loadLogCmd(m.readContext(), m.cfg.LogLimit),
		configTick(),
		notesTick(),
		m.statusTick(),
	)
}

func (m model) diffOptions() git.Options {
	return git.Options{Context: m.cfg.Context, IgnoreWhitespace: m.cfg.IgnoreWhitespace}
}

// Update implements tea.Model, and keeps the welcome animation and the spinner
// alive: a message on an already visible splash is left alone.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	wasWelcome := m.showWelcome()
	next, cmd := m.update(msg)
	nm, ok := next.(model)
	if !ok {
		return next, cmd
	}
	isWelcome := nm.showWelcome()
	if wasWelcome != isWelcome {
		// Status and log loads can arrive in either order at startup. Recompute
		// the panes on either transition so empty commits never leave stale
		// sidebar widths behind, and arriving commits always restore them.
		nm.setSize()
	}
	if !wasWelcome && isWelcome && !nm.welcomeTicking {
		nm.welcomeTicking = true
		cmd = tea.Batch(cmd, welcomeTick())
	}
	// The spinner runs only while there is work in front of the user.
	if (nm.loading() || nm.pushing) && !nm.spinnerTicking {
		nm.spinnerTicking = true
		cmd = tea.Batch(cmd, nm.spinner.Tick)
	}
	// A fresh message gets its notice colour and a scramble, which the ticks
	// below animate until the text settles.
	if nm.message != m.message {
		nm.noticeKind = noticeKindOf(nm.message)
		nm.noticeSince = time.Now()
		nm.noticeLeft = time.Time{}
		nm.noticeTicking = nm.message != ""
		if nm.noticeTicking {
			cmd = tea.Batch(cmd, noticeTick())
		}
	}
	// The staging cursor is an affordance, not a mode: offered where staging is
	// possible, and kept across the reload an operation triggers.
	nm.syncStaging()
	// A key that moved the cursor also moved the window, and that move glides: the
	// frame command has to go out with this update or the animation never runs.
	if glide := nm.view.TakeScrollCmd(); glide != nil {
		cmd = tea.Batch(cmd, glide)
	}
	// Large diffs index their tokens off the UI goroutine; ask for the next
	// piece whenever one is not already cached or in flight.
	if prefetch := nm.view.PrefetchSyntaxCmd(); prefetch != nil {
		cmd = tea.Batch(cmd, prefetch)
	}
	return nm, cmd
}

// isSpinnerTick reports whether msg is a spinner frame.
func isSpinnerTick(msg tea.Msg) bool {
	_, ok := msg.(spinner.TickMsg)
	return ok
}

func readCanceled(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func readResultError(ctx context.Context, err error) error {
	if ctx != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
	}
	return err
}

func (m model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.KeyPressMsg); ok {
		// A key means the reader is driving: the courtesy of putting them back
		// on the file a follow took them from no longer applies.
		m.followBack = sideRef{}
	}
	if m.err != nil && m.state == stateFatal {
		if _, ok := msg.(tea.KeyPressMsg); ok {
			return m, tea.Quit
		}
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.applyStyles(styles.New())
		return m, nil

	case notesLoadedMsg:
		if msg.err == nil {
			m.noteStore, m.notesPath, m.notesRoot = msg.store, msg.path, msg.root
			m.notesStamp = fileStamp(msg.path)
			m.view.SetNoteDrift(m.noteDrifted)
			m.reannotate()
		}
		return m, nil

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.setSize()
		if m.pendingDoc != nil {
			// The width is known now, so the notes wrap into the rows they
			// belong in and the document can be laid out for good.
			doc := m.pendingDoc
			m.pendingDoc = nil
			m.applyDocument(doc)
		}
		return m, nil

	case statusLoadedMsg:
		if msg.seq != m.statusSeq {
			return m, nil
		}
		m.statusPending = false
		if readCanceled(msg.err) {
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
			m.state = stateFatal
			return m, nil
		}
		m.statusCost = msg.cost
		watchCmd := m.watchCommands(msg.staged, msg.unstaged)

		unchanged := m.loaded && msg.fingerprint != "" && msg.fingerprint == m.repoFingerprint
		if m.checkWatchTrust(msg.polled, !unchanged) {
			// The poll keeps finding changes the watcher never reported, so it
			// is installed but not delivering: say so once and let the faster
			// poll take over.
			m.message = "live refresh unavailable, polling"
			watchCmd = tea.Batch(watchCmd, setMessageCmd(m.message))
		}
		if unchanged {
			// Nothing about the working tree changed, so there is nothing to
			// rebuild: the selection and scroll position survive a refresh
			// that found the same state.
			if m.allContentActive() && !m.blockBusy && len(m.blockWork) > 0 {
				reload := m.reloadBlocksCmd(nil, filelist.Entry{})
				return m, tea.Batch(watchCmd, reload)
			}
			return m, watchCmd
		}
		m.repoFingerprint = msg.fingerprint
		// The working tree changed: previously generated file diffs are stale.
		m.cache.Clear()
		m.loaded = true
		staged, unstaged := msg.staged, msg.unstaged
		if m.src.StagedOnly() {
			// --staged means the index, so the rows that describe work left in
			// the working tree have no business in the listing.
			unstaged = nil
		}
		m.files.SetFiles(m.withinPaths(staged), m.withinPaths(unstaged))
		if m.noteMode {
			// A note is being typed: keep the listing fresh, but leave the pane
			// and its cursor alone or the input row would disappear mid-word.
			return m, watchCmd
		}
		if m.advanceList {
			// A whole file was dealt with: move on to the next one, so the next
			// keystroke lands on the next piece of work instead of on a file
			// that is already done. If the file left the listing the cursor has
			// already moved to a neighbour, and advancing again would skip it.
			m.advanceList = false
			dealt := m.lastLoaded.path
			if path, _ := m.files.SelectedFile(); path.Path == dealt {
				m.files.MoveSelectable(1)
			}
		}
		if m.files.Tab() == filelist.TabFiles && m.files.Total() == 0 {
			// Everything was staged or reverted: drop the stale diff so the
			// welcome screen can take over. Invalidate a load that is still in
			// flight too, or it could put a diff back behind the playground.
			m.invalidateFileRead()
			m.invalidateAllRead()
			m.allChanges = false
			m.allLoading = false
			m.allPendingJump = false
			m.allAdds, m.allDels = 0, 0
			m.preparePlaygroundInput()
			m.view.SetNotes(nil)
			m.view.SetFile(nil)
			m.d = nil
			m.lastLoaded.path, m.lastLoaded.staged = "", false
			m.stageAnchor = nil
			m.anchorWait = false
			m.reloadPending = false
			m.clearAllFollow()
			m.setSize()
		}
		// The file on screen can leave the listing entirely, which happens when
		// an editor reverts it. The pane must let go of it, or pressing space
		// stages into a file that no longer has a change.
		if m.files.Tab() == filelist.TabFiles && m.lastLoaded.path != "" {
			if !m.stillChanged(m.lastLoaded.path, m.lastLoaded.staged) {
				m.view.SetFile(nil)
				m.d = nil
				m.lastLoaded.path, m.lastLoaded.staged = "", false
				m.stageAnchor = nil
				m.anchorWait = false
			}
		}
		// The file on screen may be exactly the one that changed, and its
		// path did not move: reload it instead of trusting the cursor.
		if m.lastLoaded.path != "" && m.files.Tab() == filelist.TabFiles {
			m.reloadPending = true
		}
		// A live change anywhere in the listing is worth going to, whichever
		// file the reader happens to be on. Detection and the "is it still
		// changed" test work on every changed file, whatever the sidebar is
		// filtered or folded to.
		all := m.files.AllEntries()
		changed := m.changedFiles(all)
		follow, chase := m.liveFollow(changed)
		if chase {
			if m.allChanges && m.files.Tab() == filelist.TabFiles {
				rows := m.files.OrderedEntries()
				if sameRows(m.allEntries, rows) {
					// Every row the listing shows already has a block: patch
					// the files that changed instead of throwing the whole
					// document away and streaming it back in.
					m.files.SelectSide(follow.Status.Path, follow.Staged)
					m.clearAllFollow()
					reload := m.reloadBlocksCmd(changed, follow)
					return m, tea.Batch(watchCmd, reload)
				}
				// The set of rows changed, so the document has to be rebuilt.
				// It opens on the file that changed, and the sidebar has to say
				// the same thing: panes that disagree read as "it did not work".
				m.files.SelectSide(follow.Status.Path, follow.Staged)
				m.allFollow = follow.Status.Path
				m.allFollowStaged = follow.Staged
			} else if m.files.Tab() == filelist.TabFiles {
				// Single file view: select it in the listing so the sidebar says
				// what the pane is showing, then show it.
				path, staged := follow.Status.Path, follow.Staged
				if m.lastLoaded.path != "" && m.lastLoaded.path != path {
					m.followBack = sideRef{path: m.lastLoaded.path, staged: m.lastLoaded.staged, ok: true}
				} else {
					m.followBack = sideRef{}
				}
				m.files.SelectSide(path, staged)
				next, load := m.showFile(path, staged)
				return next, tea.Batch(load, watchCmd)
			}
		}
		if m.allChanges && m.files.Tab() == filelist.TabFiles {
			// The rebuild replaces the whole document, so remember the line
			// the reader was on and open the new one there.
			m.allAnchor = m.view.Anchor()
			next, cmd := m.startAllChanges()
			return next, tea.Batch(cmd, watchCmd)
		}
		next, cmd := m.autoLoadFile()
		return next, tea.Batch(cmd, watchCmd)

	case repoInfoMsg:
		if readCanceled(msg.err) {
			return m, nil
		}
		m.branch, m.project = msg.branch, msg.project
		return m, nil

	case logLoadedMsg:
		if readCanceled(msg.err) {
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
			m.state = stateFatal
			return m, nil
		}
		m.logLoaded = true
		m.files.SetCommits(msg.commits)
		if m.files.Tab() != filelist.TabCommits {
			// The files tab owns the pane. Opening a commit here would race the
			// file diff the reader is waiting for, and would bump the sequence
			// that decides whether that diff is still wanted.
			return m, nil
		}
		if c, ok := m.files.SelectedCommit(); ok {
			// An empty log may have stretched the main pane over both sidebars.
			// Restore their configured widths as soon as there is a commit.
			m.setSize()
			return m.showCommit(c)
		}
		m.clearEmptyCommitPane()
		m.setSize()
		return m, nil

	case configTickMsg:
		return m.watchConfig()

	case notesTickMsg:
		return m.watchNotes()

	case watchStartedMsg:
		m.watchStarting = false
		if msg.closed {
			return m, nil
		}
		if msg.err != nil || msg.w == nil || !m.cfg.Watch {
			// No watcher is not a failure: the poll backstop covers the
			// repository without one, so it is only worth remembering; a watcher that arrived
			// after watching was turned off is closed rather than parked on.
			if msg.w != nil {
				m.ownership().close(msg.w)
			}
			m.watchOff = msg.err != nil
			return m, nil
		}
		m.watcher = msg.w
		// The set was captured before the watcher existed: sync before waiting.
		dirs, files := m.watchTargets()
		m.watcher.Sync(dirs, files)
		m.watchHealth = m.watcher.Health()
		return m, waitForChange(m.watcher)

	case watchChangedMsg:
		if m.watcher == nil {
			return m, nil
		}
		m.watchLastEvent = time.Now()
		status := m.requestStatus(false)
		return m, tea.Batch(waitForChange(m.watcher), status)

	case statusPollMsg:
		if !m.cfg.Watch || msg.gen != m.pollGen {
			return m, nil
		}
		// The poll chain re-arms here and only here.
		cmds := []tea.Cmd{m.statusTick()}
		if m.loaded {
			cmds = append(cmds, m.requestStatus(true))
		}
		return m, tea.Batch(cmds...)

	case tea.FocusMsg:
		// Back from another window: catch up, once.
		if !m.loaded || !m.cfg.Watch {
			return m, nil
		}
		status := m.requestStatus(false)
		return m, status

	case welcomeTickMsg:
		if !m.showWelcome() {
			m.welcomeTicking = false
			return m, nil
		}
		// Spring integration belongs to the Elm update path, never View. The bonsai
		// contains only values and fixed arrays, so the copied Tea model is private.
		m.playground.Tick()
		m.welcomeFrame++
		return m, welcomeTick()

	case allLoadedMsg:
		if !m.allContentActive() {
			return m, nil
		}
		m.allLoading = false
		m.anchorWait = false
		if readCanceled(msg.err) {
			return m, nil
		}
		if msg.err != nil {
			m.message = msg.err.Error()
			return m, setMessageCmd(m.message)
		}
		if !m.allChanges || msg.file == nil {
			return m, nil
		}
		m.d = &diff.Diff{Additions: msg.file.Additions, Deletions: msg.file.Deletions}
		m.view.SetNotes(nil)
		m.view.SetFile(msg.file)
		idx := m.files.SelectedOrdinal() - 1
		m.view.JumpToBandNow(idx)
		m.view.CursorToBand(idx)
		return m, nil

	case blockUpdateMsg:
		if !m.allContentActive() || msg.gen != m.allGen || msg.seq != m.blockSeq {
			return m, nil
		}
		m.blockBusy = false
		if m.noteMode || readCanceled(msg.err) {
			return m, nil
		}
		// A block index is the listing's row, and the listing can change while the
		// diffs load: an answer that names a different file than the row it wants to
		// patch belongs to a document this one replaced.
		if !m.blocksStillMatch(msg.updates) {
			return m, nil
		}
		// Patching reflows the blocks below the one that changed, so put the reader back
		// on their line before the follow gets its say.
		path, _ := m.view.CursorFile()
		anchor := m.view.AnchorCursor(path)
		if !m.view.ReplaceBlocks(msg.updates) {
			return m, nil
		}
		for _, s := range msg.remembers {
			m.rememberDiff(s.path, s.file, s.staged)
			delete(m.blockWork, livePath{path: s.path, staged: s.staged})
		}
		if len(m.blockWork) == 0 {
			m.blockWork = nil
		}
		m.allAdds, m.allDels = m.view.DocCounts()
		m.d = &diff.Diff{Additions: m.allAdds, Deletions: m.allDels}
		m.view.ClearCursor()
		m.view.RestoreCursor(anchor)
		if msg.ok {
			m.followBlock(msg.path, msg.staged, msg.follow)
		}
		return m, nil

	case allChunkMsg:
		if !m.allContentActive() || msg.gen != m.allGen || m.noteMode {
			return m, nil
		}
		if readCanceled(msg.err) {
			m.allLoading = false
			return m, nil
		}
		if msg.err != nil {
			m.allLoading = false
			m.view.SyncContent()
			m.message = msg.err.Error()
			// A failed stream is terminal, and a stuck anchor disables every later follow.
			m.dropAnchor()
			m.allRestore = -1
			m.clearAllFollow()
			return m, setMessageCmd(m.message)
		}
		if !m.allChanges || m.files.Tab() != filelist.TabFiles {
			m.allLoading = false
			m.dropAnchor()
			m.allRestore = -1
			m.clearAllFollow()
			return m, nil
		}

		first := msg.from == 0
		sides := msg.sides
		if sides == nil && msg.from >= 0 && msg.from+len(msg.files) <= len(m.allSides) {
			sides = m.allSides[msg.from : msg.from+len(msg.files)]
		}
		if sides == nil {
			sides = blockSides(m.cfg, msg.entries, msg.from, len(msg.files))
		}
		m.view.AppendBlocksSided(m.annotateFiles(msg.files), sides)
		for i, f := range msg.files {
			m.allAdds += f.Additions
			m.allDels += f.Deletions
			// The block's side comes from the row it was built for: a path can be in the
			// document twice, once per diff.
			staged := msg.from+i < len(msg.entries) && msg.entries[msg.from+i].Staged
			// A live change picked this file: name the line while the old diff is still here
			// to compare against, then remember the new one. The side must match too.
			if m.allFollow == f.Path() && m.allFollowStaged == staged && !m.allFollowOK {
				if line, ok := m.followLine(f.Path(), staged, f); ok {
					m.allFollowLine, m.allFollowOK = line, true
				}
			}
			m.rememberDiff(f.Path(), f, staged)
		}
		m.d = &diff.Diff{Additions: m.allAdds, Deletions: m.allDels}

		// The selected file may sit beyond the blocks received: keep the jump pending.
		if first || m.allPendingJump {
			idx := m.files.SelectedOrdinal() - 1
			if m.view.HasBand(idx) {
				m.view.JumpToBandNow(idx)
				m.allPendingJump = false
				// The band is the file the reader is looking at: the cursor follows the scroll.
				if m.stageAnchor == nil {
					m.view.CursorToBand(idx)
				}
			} else {
				m.allPendingJump = true
			}
		}

		if !msg.done {
			m.allLoading = true
			ctx := msg.ctx
			if ctx == nil {
				ctx = m.currentRead(allRead)
			}
			return m, loadAllChunkCmd(ctx, msg.entries, m.allSides, msg.from+len(msg.files), msg.gen, m.diffOptions())
		}
		m.allLoading = false
		m.view.SyncContent()
		// The rebuilt document is complete: the operation's anchor can be replayed.
		m.anchorWait = false
		if m.allRestore >= 0 {
			// A refresh replaced the document: put the reader back on their line.
			m.view.JumpToLine(m.allRestore)
			m.allRestore = -1
		}
		if m.allFollowOK {
			// A live change chose this file, so the document opens on it: that is following.
			m.followBlock(m.allFollow, m.allFollowStaged, m.allFollowLine)
		}
		m.clearAllFollow()
		return m, nil

	case prefetchedMsg:
		if msg.err == nil && msg.file != nil && msg.fingerprint == m.repoFingerprint {
			m.cache.Put(msg.key, cacheEntry{file: msg.file})
		}
		return m, nil

	case diffview.SearchResultsMsg:
		if !m.view.ApplySearchResults(msg) {
			// A newer search replaced this one, or the search was cleared.
			return m, nil
		}
		if len(msg.Matches) == 0 {
			m.message = "no matches"
		} else {
			m.message = ""
		}
		return m, setMessageCmd(m.message)

	case fileLoadedMsg:
		if !m.fileContentActive() {
			return m, nil
		}
		if readCanceled(msg.err) {
			return m, nil
		}
		if msg.err != nil {
			if errors.Is(msg.err, git.ErrNoChange) {
				// The last change on this side is gone, which is what staging leaves behind.
				m.message = nothingLeft(msg.path, msg.staged)
				if msg.seq == m.seq {
					m.view.SetNotes(nil)
					m.view.SetFile(nil)
					m.d = nil
					m.lastLoaded.path, m.lastLoaded.staged = "", false
				}
				m.anchorWait = false
				return m, setMessageCmd(m.message)
			}
			m.message = msg.err.Error()
			if msg.seq == m.seq {
				// The pane must not keep a diff the reader has moved past.
				m.view.SetNotes(nil)
				m.view.SetFile(diff.Unavailable(msg.path, msg.err.Error()))
				m.d = nil
				m.lastLoaded.path, m.lastLoaded.staged = "", false
			}
			// A failed reload never brings the document the anchor named, so stop waiting.
			m.anchorWait = false
			return m, setMessageCmd(m.message)
		}
		m.cache.Put(fileCacheKey(msg.path, msg.staged, m.cfg), cacheEntry{file: msg.file})
		if msg.seq != m.seq && msg.seq != 0 {
			// The user moved on; the diff is cached for when they come back.
			return m, nil
		}
		if m.stageAnchor != nil && m.stageAnchor.Path == msg.path {
			// The operation's own reload landed: the anchor can be replayed.
			m.anchorWait = false
		}
		if m.lastLoaded.path == msg.path && m.lastLoaded.staged == msg.staged {
			// A refresh reloaded the file on screen. The content-addressed cache hands back
			// the same object when nothing changed; when it did change, the diff is redrawn
			// where they were reading.
			if m.view.File() == msg.file {
				m.rememberDiff(msg.path, msg.file, msg.staged)
				return m, nil
			}
			m.view.SetFileAt(withNotes(msg.file, m.noteStore.For(msg.path), m.noteWidth()), m.view.Anchor())
			m.d = &diff.Diff{Additions: msg.file.Additions, Deletions: msg.file.Deletions}
			m.followShown(msg.path, msg.staged, msg.file)
			m.rememberDiff(msg.path, msg.file, msg.staged)
			return m, nil
		}
		m.view.SetNotes(nil)
		m.view.SetFile(withNotes(msg.file, m.noteStore.For(msg.path), m.noteWidth()))
		m.d = &diff.Diff{Additions: msg.file.Additions, Deletions: msg.file.Deletions}
		m.lastLoaded.path, m.lastLoaded.staged = msg.path, msg.staged
		// The pane moved to another file because a live change picked it, or the reader
		// asked: either way this is what following means.
		if !m.followShown(msg.path, msg.staged, msg.file) && m.followBack.ok && m.followBack.path != msg.path {
			// A stat moved, not an edit: put the reader back on their file.
			back := m.followBack
			m.followBack = sideRef{}
			m.lastLoaded.path, m.lastLoaded.staged = "", false
			next, load := m.showFile(back.path, back.staged)
			return next, load
		}
		m.followBack = sideRef{}
		m.rememberDiff(msg.path, msg.file, msg.staged)
		return m, nil

	case commitListMsg:
		if !m.commitContentActive() || msg.seq != m.commitSeq || msg.seq == 0 {
			return m, nil
		}
		if readCanceled(msg.err) {
			return m, nil
		}
		if msg.err != nil {
			m.message = msg.err.Error()
			if msg.seq == m.commitSeq {
				m.view.SetNotes(nil)
				m.view.SetFile(diff.Unavailable(msg.commit.Short, msg.err.Error()))
				m.d = nil
			}
			return m, setMessageCmd(m.message)
		}
		if len(msg.changes) == 0 {
			m.message = "no changes"
			return m, setMessageCmd(m.message)
		}
		ctx := msg.ctx
		if ctx == nil {
			ctx = m.currentRead(commitRead)
		}
		if len(msg.changes) > commitEagerFiles {
			m.applyCommitLazy(msg.commit, msg.changes)
			return m, loadCommitChunkCmd(ctx, msg.commit, msg.changes, 0, msg.seq, m.diffOptions())
		}
		return m, loadCommitDiffCmd(ctx, msg.commit, m.diffOptions(), msg.seq)

	case commitChunkMsg:
		if !m.commitContentActive() || msg.seq != m.commitSeq || msg.seq == 0 || readCanceled(msg.err) {
			return m, nil
		}
		if msg.err != nil {
			m.message = msg.err.Error()
			return m, setMessageCmd(m.message)
		}
		m.view.AppendBlocks(m.annotateFiles(msg.files))
		for i, f := range msg.files {
			if j := msg.from + i; j < len(m.commitFileList) && m.commitFileList[j] != nil {
				m.commitFileList[j].Additions, m.commitFileList[j].Deletions = f.Additions, f.Deletions
			}
			if m.d != nil {
				m.d.Additions += f.Additions
				m.d.Deletions += f.Deletions
			}
		}
		if next := msg.from + len(msg.files); next < len(msg.changes) {
			ctx := msg.ctx
			if ctx == nil {
				ctx = m.currentRead(commitRead)
			}
			return m, loadCommitChunkCmd(ctx, msg.commit, msg.changes, next, msg.seq, m.diffOptions())
		}
		return m, nil

	case commitLoadedMsg:
		if !m.commitContentActive() || msg.seq != m.commitSeq {
			return m, nil
		}
		if readCanceled(msg.err) {
			return m, nil
		}
		if msg.err != nil {
			m.message = msg.err.Error()
			if msg.seq == m.commitSeq {
				// The pane must not keep whatever came before: this commit could not be built.
				m.view.SetNotes(nil)
				m.view.SetFile(diff.Unavailable(msg.commit.Short, msg.err.Error()))
				m.d = nil
			}
			return m, setMessageCmd(m.message)
		}
		// Cache the commit without its per-file payload: the sidebar needs paths and
		// counts, and the document already holds the rows.
		m.cache.Put(commitCacheKey(msg.commit.Hash, m.cfg), cacheEntry{file: msg.file, files: slimFiles(msg.files)})
		if msg.seq != m.commitSeq && msg.seq != 0 {
			return m, nil
		}
		m.applyCommit(msg.commit, msg.file, msg.files)
		if c, ok := m.files.SelectedCommit(); ok && c.Hash != msg.commit.Hash {
			// A newer selection arrived while we were loading; follow it.
			return m.showCommit(c)
		}
		return m, nil

	case pinnedLoadedMsg:
		if readCanceled(msg.err) {
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
			m.state = stateFatal
			return m, nil
		}
		m.applyPinned(msg.src, msg.file, msg.files)
		return m, nil

	case stageDoneMsg:
		return m.applyStageDone(msg)

	case undoDoneMsg:
		if msg.err != nil {
			return m.notify(msg.err.Error())
		}
		label := msg.label
		if label == "" {
			label = "change"
		}
		m.message = "undid " + label
		status := m.reloadStatus(false)
		return m, tea.Batch(status, setMessageCmd(m.message))

	case committedMsg:
		if msg.err != nil {
			m.message = msg.err.Error()
			return m, setMessageCmd(m.message)
		}
		m.state = stateShowList
		m.message = "committed " + msg.hash
		status := m.reloadStatus(false)
		return m, tea.Batch(status, loadLogCmd(m.readContext(), m.cfg.LogLimit), setMessageCmd(m.message))

	case pushedMsg:
		m.pushing = false
		if msg.err != nil {
			m.message = msg.err.Error()
		} else {
			m.message = "pushed!"
		}
		return m, setMessageCmd(m.message)

	case tea.ClipboardMsg:
		m.message = "copied to clipboard!"
		return m, setMessageCmd(m.message)

	case clearMsgMsg:
		if m.message == "" {
			return m, nil
		}
		// A notice scrambles out before it goes: the message stays on screen
		// while the body dissolves, then the footer takes its segment back.
		m.noticeLeft = time.Now()
		if !m.noticeTicking {
			m.noticeTicking = true
			return m, noticeTick()
		}
		return m, nil

	case noticeTickMsg:
		if !m.noticeLeft.IsZero() {
			if time.Since(m.noticeLeft) >= statusbar.NoticeDuration {
				m.message = ""
				m.noticeLeft = time.Time{}
				m.noticeTicking = false
				return m, nil
			}
			return m, noticeTick()
		}
		if time.Since(m.noticeSince) >= statusbar.NoticeDuration {
			m.noticeTicking = false
			return m, nil
		}
		return m, noticeTick()

	case tea.MouseWheelMsg:
		return m.updateWheel(msg)

	case tea.MouseClickMsg:
		return m.updateClick(msg)

	case tea.MouseMotionMsg:
		return m.updateMotion(msg)

	case tea.MouseReleaseMsg:
		return m.updateRelease(msg)

	case tea.KeyPressMsg:
		return m.updateKey(msg)

	case list.FilterMatchesMsg:
		// The matches belong to the list that asked for them, or they land in the wrong
		// sidebar.
		if m.files.CommitFilesFiltering() {
			return m, m.updateCommitFiles(msg)
		}
		return m, m.updateFiles(msg)
	}

	return m.updateChildren(msg)
}

// newFilelist builds the listing behind a pointer, since the model is copied by
// value on every message and the listing alone is over a hundred kilobytes.
func newFilelist(st styles.Styles) *filelist.Model {
	m := filelist.New(0, 0, st)
	return &m
}

// updateFiles applies a list update in place, writing the value back rather than
// allocating again.
func (m *model) updateFiles(msg tea.Msg) tea.Cmd {
	updated, cmd := m.files.Update(msg)
	*m.files = updated
	return cmd
}

// updateCommitFiles is updateFiles for the commit files pane.
func (m *model) updateCommitFiles(msg tea.Msg) tea.Cmd {
	updated, cmd := m.files.UpdateCommitFiles(msg)
	*m.files = updated
	return cmd
}

// newStatusbar, newSearchbar and newComposer build the other panes behind pointers
// for the same reason: a smaller model means smaller stack frames.
func newStatusbar(st styles.Styles) *statusbar.Model {
	m := statusbar.New(st)
	return &m
}

func newSearchbar(st styles.Styles) *searchbar.Model {
	m := searchbar.New(st)
	return &m
}

func newComposer(st styles.Styles) *composer.Model {
	m := composer.New(st)
	return &m
}

// applySearch and applyCompose write an update back into the pane they own.
func (m *model) applySearch(msg tea.Msg) tea.Cmd {
	updated, cmd := m.search.Update(msg)
	*m.search = updated
	return cmd
}

func (m *model) applyCompose(msg tea.Msg) tea.Cmd {
	updated, cmd := m.compose.Update(msg)
	*m.compose = updated
	return cmd
}

// newDiffview builds the pager behind a pointer, for the same reason.
func newDiffview(smooth bool, st styles.Styles) *diffview.Model {
	m := diffview.New(smooth, st)
	return &m
}

func (m *model) applyView(msg tea.Msg) tea.Cmd {
	updated, cmd := m.view.Update(msg)
	*m.view = updated
	return cmd
}

// autoLoadFile loads the selected file's diff so the pane never goes stale.
func (m model) autoLoadFile() (tea.Model, tea.Cmd) {
	if m.files.Tab() != filelist.TabFiles || m.allChanges || m.pinned || m.noteMode {
		return m, nil
	}
	fs, _ := m.files.SelectedFile()
	if fs.Path == "" {
		return m, nil
	}
	path, staged := m.selectedSide()
	// A refresh re-reads the file on screen: its path did not move, its content may.
	if !m.reloadPending && path == m.lastLoaded.path && staged == m.lastLoaded.staged && m.lastLoaded.path != "" {
		return m, nil
	}
	m.reloadPending = false
	return m.showFile(path, staged)
}

// showFile displays a file diff, from the cache when it is there.
func (m model) showFile(path string, staged bool) (tea.Model, tea.Cmd) {
	// The file on screen is about to be edited: its directory joins the watch set.
	m.syncWatch()
	m.seq++
	ctx := m.beginRead(fileRead)
	if e, ok := m.cache.Get(fileCacheKey(path, staged, m.cfg)); ok {
		m.cancelRead(fileRead)
		m.view.SetNotes(nil)
		m.view.SetFile(withNotes(e.file, m.noteStore.For(path), m.noteWidth()))
		m.d = &diff.Diff{Additions: e.file.Additions, Deletions: e.file.Deletions}
		m.lastLoaded.path, m.lastLoaded.staged = path, staged
		return m, nil
	}
	// File diffs are cheap: load now, so holding an arrow key keeps up.
	return m, loadFileDiffCmd(ctx, path, staged, m.diffOptions(), m.seq)
}

// showCommit displays a commit diff, from the cache when it is there.
func (m model) showCommit(c git.Commit) (tea.Model, tea.Cmd) {
	m.commitSeq++
	ctx := m.beginRead(commitRead)
	if e, ok := m.cache.Get(commitCacheKey(c.Hash, m.cfg)); ok {
		m.cancelRead(commitRead)
		m.applyCommit(c, e.file, e.files)
		return m, nil
	}
	// Listing a commit is tree data only, so it is cheap; how much to load follows.
	return m, loadCommitListCmd(ctx, c, m.commitSeq)
}

// prefetchNeighbors warms the cache for the files above and below the cursor.
func (m model) prefetchNeighbors() (model, tea.Cmd) {
	if m.files.Tab() != filelist.TabFiles {
		return m, nil
	}
	idx := m.files.SelectedIndex()
	if idx == m.prefetchAt {
		return m, nil
	}
	m.prefetchAt = idx
	ctx := m.beginRead(prefetchRead)

	opts := m.diffOptions()
	var cmds []tea.Cmd
	for _, e := range m.files.NeighborEntries(prefetchRadius) {
		key := fileCacheKey(e.Status.Path, e.Staged, m.cfg)
		if _, ok := m.cache.Get(key); ok {
			continue
		}
		path, staged := e.Status.Path, e.Staged
		// Stamp the prefetch with the state it was taken from: landing after the tree
		// moved would put a stale diff into a cache that was just cleared.
		fingerprint := m.repoFingerprint
		cmds = append(cmds, func() tea.Msg {
			f, err := git.FileDiffContext(ctx, path, staged, opts)
			return prefetchedMsg{key: key, file: f, err: readResultError(ctx, err), fingerprint: fingerprint}
		})
	}
	return m, tea.Batch(cmds...)
}

// applyCommit shows a loaded commit diff and its file list.
func (m *model) applyCommit(c git.Commit, f *diff.File, files []*diff.File) {
	m.commit = c
	m.commitFileList = files
	m.d = &diff.Diff{Additions: f.Additions, Deletions: f.Deletions}
	m.files.SetCommitFiles(files)
	m.view.SetNotes(commitNotes(m.styles, c, files))
	m.view.SetFile(f)
}

// withinPaths drops the rows outside the pathspec the command line named, so a
// directory argument narrows the listing the same way it narrows a document.
func (m model) withinPaths(rows []git.FileStatus) []git.FileStatus {
	if len(m.src.Paths) == 0 {
		return rows
	}
	kept := rows[:0]
	for _, row := range rows {
		if m.src.Matches(row.Path) {
			kept = append(kept, row)
		}
	}
	return kept
}

// applyPinned shows a commit or a range as one read-only document: the listing
// is the source's own file list, and the pane already holds every file's diff,
// the way the all-changes view does.
func (m *model) applyPinned(src git.Source, f *diff.File, files []*diff.File) {
	m.src = src
	m.applyDiff(src.Describe(), f, files, nil)
}

// applyDocument shows a diff that came from standard input.
func (m *model) applyDocument(d *diff.Diff) {
	m.fromStdin = true
	m.applyDiff("stdin", diff.Aggregate(d.Files), d.Files, d.Preamble)
}

// applyDiff shows a finished document: the listing is its file list, and the
// pane already holds every file's rows.
func (m *model) applyDiff(label string, f *diff.File, files []*diff.File, preamble []string) {
	m.pinned = true
	m.loaded = true
	m.files.SetFiles(nil, statusRows(files))
	m.d = &diff.Diff{Additions: f.Additions, Deletions: f.Deletions}
	m.view.SetNotes(documentNotes(m.styles, label, files, preamble))
	m.view.SetFile(f)
	m.setSize()
}

// statusRows is the sidebar listing for a diff that did not come from the
// worktree: the path, where a rename came from, and the letter git uses.
func statusRows(files []*diff.File) []git.FileStatus {
	rows := make([]git.FileStatus, len(files))
	for i, file := range files {
		rows[i] = git.FileStatus{Path: file.Path(), OldPath: file.OldPath, Letter: string(file.Kind)}
	}
	return rows
}

// applyCommitLazy shows a large commit as a virtual document: each file is
// generated when it comes into view, and the sidebar fills in counts as they arrive.
func (m *model) applyCommitLazy(c git.Commit, changes []git.CommitChange) {
	skeleta := commitSkeleta(changes)
	m.commit = c
	m.commitFileList = skeleta
	m.d = &diff.Diff{}
	m.files.SetCommitFiles(skeleta)
	m.view.SetNotes(commitNotes(m.styles, c, skeleta))
	m.view.SetDocument(commitBlockLoader(m.currentRead(commitRead), c.Hash, changes, m.diffOptions()))
}

// commitSkeleta is the sidebar payload for a lazy commit: paths and kinds.
func commitSkeleta(changes []git.CommitChange) []*diff.File {
	out := make([]*diff.File, len(changes))
	for i, c := range changes {
		out[i] = &diff.File{
			OldPath:   c.OldPath,
			NewPath:   c.Path,
			Kind:      c.Kind,
			Additions: -1,
			Deletions: -1,
		}
	}
	return out
}

// commitBlockLoader re-diffs one file of a lazy commit when it is needed again.
func commitBlockLoader(ctx context.Context, hash string, changes []git.CommitChange, opts git.Options) func(int) *diff.File {
	return func(i int) *diff.File {
		if i < 0 || i >= len(changes) {
			return nil
		}
		ctx = nonNilContext(ctx)
		f, err := git.FileAtCommitContext(ctx, hash, changes[i], opts)
		if err = readResultError(ctx, err); readCanceled(err) {
			return nil
		}
		if err != nil {
			return diff.Unavailable(changes[i].Path, err.Error())
		}
		return f
	}
}

// slimFiles strips a commit's per-file diffs: the sidebar needs paths and counts.
func slimFiles(files []*diff.File) []*diff.File {
	out := make([]*diff.File, len(files))
	for i, f := range files {
		out[i] = f.Slim()
	}
	return out
}

func (m model) updateChildren(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	var cmd tea.Cmd

	// The spinner runs only while the first diff is on its way.
	if m.loading() || m.pushing || !isSpinnerTick(msg) {
		m.spinner, cmd = m.spinner.Update(msg)
		cmds = append(cmds, cmd)
	} else {
		m.spinnerTicking = false
	}

	switch m.state {
	case stateCompose:
		cmd = m.applyCompose(msg)
		cmds = append(cmds, cmd)
	case stateConfirm:
		// A dialog swallows mouse and idle traffic.
	default:
		cmd = m.applyView(msg)
		cmds = append(cmds, cmd)
		cmd = m.updateFiles(msg)
		cmds = append(cmds, cmd)
	}

	cmd = m.applySearch(msg)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

func (m model) updateWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	if m.state != stateShowList || m.playgroundInput() {
		return m, nil
	}
	switch {
	case m.showLeft && m.inPane(msg.X, msg.Y, m.sideRect):
		var cmd tea.Cmd
		cmd = m.updateFiles(msg)
		// The wheel moves the list cursor too; keep the diff in step.
		return m.followSelection(cmd)
	case m.showRight && m.files.Tab() == filelist.TabCommits && m.inPane(msg.X, msg.Y, m.commitFilesRct):
		return m, m.updateCommitFiles(msg)
	default:
		var cmd tea.Cmd
		cmd = m.applyView(msg)
		return m, cmd
	}
}

// updateClick handles clicks: tabs, help pill, pane focus and row selection.
func (m model) updateClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if m.state != stateShowList {
		return m, nil
	}

	// Header: the numbered tab segments switch tabs.
	if msg.Y == 0 {
		filesX, filesW, commitsX, commitsW := m.tabHitRanges()
		switch {
		case msg.X >= filesX && msg.X < filesX+filesW:
			return m.switchTab(filelist.TabFiles)
		case msg.X >= commitsX && msg.X < commitsX+commitsW:
			return m.switchTab(filelist.TabCommits)
		}
		return m, nil
	}

	// Footer: the help pill toggles the help panel.
	if msg.Y == m.height-1 {
		if msg.X >= m.width-lipgloss.Width(m.styles.FooterHelp().Render(" ? Help ")) {
			m.help = !m.help
			m.setSize()
			return m, nil
		}
		return m, nil
	}

	// The playground is keyboard-driven and never selects a diff hidden behind it.
	if m.playgroundInput() {
		m.view.ClearReadSelection()
		return m, nil
	}

	// Main pane: a click moves the staging cursor or starts a reading selection.
	if m.inPane(msg.X, msg.Y, m.mainRect) {
		m.focus = focusMain
		display := m.mainRow(msg.Y)
		if m.view.Selectable() {
			row, _ := m.view.DisplayRow(display)
			m.view.CursorTo(row)
		}
		m.view.StartReadSelectionDisplay(display, msg.X-m.mainRect.Min.X-m.paneInset())
		return m, nil
	}

	if m.showLeft && m.inPane(msg.X, msg.Y, m.sideRect) {
		row := msg.Y - m.sideRect.Min.Y - m.paneInset()
		// the commits tab lists commits where the files tab lists files, and
		// clicking either one follows the selection into the main pane
		if m.files.Tab() == filelist.TabCommits {
			idx, ok := m.files.CommitAtRow(row)
			if !ok {
				return m, nil
			}
			m.files.SelectCommit(idx)
			m.focus = focusSidebar
			return m.followSelection(nil)
		}
		idx, ok := m.files.FileAtRow(row)
		if !ok {
			return m, nil
		}
		m.files.Select(idx)
		m.focus = focusSidebar
		if m.files.ToggleSelectedDir() {
			return m, nil
		}
		return m.followSelection(nil)
	}

	if m.showRight && m.files.Tab() == filelist.TabCommits && m.inPane(msg.X, msg.Y, m.commitFilesRct) {
		row := msg.Y - m.commitFilesRct.Min.Y - m.paneInset()
		idx, ok := m.files.CommitFileAt(row)
		if !ok {
			return m, nil
		}
		m.files.SelectCommitFile(idx)
		m.focus = focusCommitFiles
		m.view.JumpToBandNow(idx)
		return m, nil
	}

	if m.inPane(msg.X, msg.Y, m.mainRect) {
		m.focus = focusMain
		return m, nil
	}

	return m, nil
}

func (m model) mainRow(y int) int {
	return m.view.YOffset() + y - m.mainRect.Min.Y - m.paneInset()
}

func (m model) updateMotion(msg tea.MouseMotionMsg) (tea.Model, tea.Cmd) {
	if m.state != stateShowList || m.playgroundInput() || !m.view.ReadSelecting() || !m.inPane(msg.X, msg.Y, m.mainRect) {
		return m, nil
	}
	m.view.ExtendReadSelectionDisplay(m.mainRow(msg.Y), msg.X-m.mainRect.Min.X-m.paneInset())
	return m, nil
}

func (m model) updateRelease(msg tea.MouseReleaseMsg) (tea.Model, tea.Cmd) {
	if m.state != stateShowList || m.playgroundInput() || !m.view.ReadSelecting() {
		return m, nil
	}
	if m.inPane(msg.X, msg.Y, m.mainRect) {
		m.view.ExtendReadSelectionDisplay(m.mainRow(msg.Y), msg.X-m.mainRect.Min.X-m.paneInset())
	}
	text, ok := m.view.FinishReadSelection()
	if !ok || text == "" {
		return m, nil
	}
	m.message = "copied selection"
	return m, tea.Batch(tea.SetClipboard(text), setMessageCmd(m.message))
}

// tabHitRanges returns the cell ranges of the header tabs, read from the rendered
// header so they match what is on screen.
func (m model) tabHitRanges() (filesX, filesW, commitsX, commitsW int) {
	header := ansi.Strip(m.headerView())

	idx := strings.Index(header, "1 Files")
	if idx < 0 {
		return 0, 0, 0, 0
	}
	filesX, filesW = max(0, idx-1), len("1 Files")+2

	idx = strings.Index(header, "2 Commits")
	if idx < 0 {
		return filesX, filesW, 0, 0
	}
	commitsX, commitsW = max(0, idx-1), len("2 Commits")+2
	return filesX, filesW, commitsX, commitsW
}

func (m model) inPane(x, y int, r uv.Rectangle) bool {
	inset := m.paneInset()
	return x >= r.Min.X+inset && x < r.Max.X-inset &&
		y >= r.Min.Y+inset && y < r.Max.Y-inset
}

func (m model) updateKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Esc clears a search or a filter; it never moves focus around.
	if key.Matches(msg, m.keys.Back) {
		switch {
		case m.search.Active() || m.searchApplied:
			m.search.Deactivate()
			m.search.Clear()
			m.searchApplied = false
			m.view.ClearSearch()
			m.setSize()
			return m, nil
		case m.focus == focusCommitFiles && m.files.CommitFilesFiltered():
			return m, m.updateCommitFiles(msg)
		case m.focus == focusSidebar && m.files.SidebarFiltered():
			return m, m.updateFiles(msg)
		case m.view.RangeActive() || !m.view.Pending().Empty():
			// Esc steps back to neutral before it moves focus: a range or marks are the
			// nearest thing to undo.
			m.view.ClearRange()
			m.view.ClearPending()
			return m, nil
		}
	}

	// While the sidebar list is filtering, every key belongs to it.
	if m.state == stateShowList && m.focus == focusSidebar && m.files.FilterActive() {
		return m, m.updateFiles(msg)
	}
	if m.state == stateShowList && m.focus == focusCommitFiles && m.files.CommitFilesFiltering() {
		return m, m.updateCommitFiles(msg)
	}

	if m.search.Active() {
		return m.updateSearch(msg)
	}
	if m.noteMode {
		return m.updateNoteKey(msg)
	}
	if m.state == stateFatal {
		return m, tea.Quit
	}
	if m.state == stateCompose {
		return m.updateCompose(msg)
	}
	if m.state == stateConfirm {
		return m.updateConfirm(msg)
	}
	if m.playgroundInput() {
		return m.updateWelcomeKey(msg)
	}

	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	case key.Matches(msg, m.keys.Help):
		m.help = !m.help
		m.setSize()
		return m, nil
	case key.Matches(msg, m.keys.NoteAdd):
		return m.startNote()
	case key.Matches(msg, m.keys.NoteDrop):
		return m.dropNote()
	case key.Matches(msg, m.keys.Refresh):
		m.message = ""
		return m.refresh()
	case key.Matches(msg, m.keys.FilesTab):
		return m.switchTab(filelist.TabFiles)
	case key.Matches(msg, m.keys.CommitsTab):
		return m.switchTab(filelist.TabCommits)
	case key.Matches(msg, m.keys.NextHunk):
		m.dropAnchor()
		return m, m.view.NextHunk()
	case key.Matches(msg, m.keys.PrevHunk):
		m.dropAnchor()
		return m, m.view.PrevHunk()
	case key.Matches(msg, m.keys.NextFile):
		return m.stepFile(1)
	case key.Matches(msg, m.keys.PrevFile):
		return m.stepFile(-1)
	case key.Matches(msg, m.keys.ToggleLeft):
		m.showLeft = !m.showLeft
		// Showing a pane puts the keys in it; hiding it gives them back.
		if m.showLeft {
			m.focus = focusSidebar
		} else {
			m.focus = focusMain
		}
		m.setSize()
		m.cfg.ShowLeftSidebar = m.showLeft
		m.message = "left sidebar " + onOff(m.showLeft)
		m.saveSetting()
		return m, setMessageCmd(m.message)
	case key.Matches(msg, m.keys.ToggleRight):
		m.showRight = !m.showRight
		if m.showRight {
			m.focus = focusCommitFiles
		} else {
			m.focus = focusMain
		}
		m.setSize()
		m.cfg.ShowRightSidebar = m.showRight
		m.message = "right sidebar " + onOff(m.showRight)
		m.saveSetting()
		return m, setMessageCmd(m.message)
	case key.Matches(msg, m.keys.ToggleTree):
		m.files.ToggleTree()
		m.message = "tree view " + onOff(m.files.Tree())
		return m, setMessageCmd(m.message)
	case key.Matches(msg, m.keys.ToggleView):
		m.view.ToggleSplit()
		m.cfg.SplitView = m.view.Split()
		// Wrap is a stacked-layout feature: split columns are narrow already.
		if m.cfg.SplitView && m.cfg.Wrap {
			m.cfg.Wrap = false
			m.view.SetWrap(false)
		}
		m.message = "view " + viewMode(m.cfg.SplitView)
		m.saveSetting()
		return m, setMessageCmd(m.message)
	case key.Matches(msg, m.keys.ToggleWrap):
		m.cfg.Wrap = !m.cfg.Wrap
		if m.cfg.Wrap && m.view.Split() {
			// Wrapping needs the full width, so it leaves the split layout.
			m.view.SetSplit(false)
			m.cfg.SplitView = false
		}
		m.view.SetWrap(m.cfg.Wrap)
		m.message = "wrap " + onOff(m.cfg.Wrap)
		m.saveSetting()
		return m, setMessageCmd(m.message)
	case key.Matches(msg, m.keys.ToggleFold):
		m.view.ToggleFold()
		return m, nil
	case key.Matches(msg, m.keys.ToggleSmooth):
		m.cfg.SmoothScroll = !m.cfg.SmoothScroll
		m.view.SetSmooth(m.cfg.SmoothScroll)
		m.message = "smooth scroll " + onOff(m.cfg.SmoothScroll)
		m.saveSetting()
		return m, setMessageCmd(m.message)
	case key.Matches(msg, m.keys.AllChanges):
		return m.toggleAllChanges()
	// Keys about the view belong to the whole window, so they work from the sidebar
	// too.
	case key.Matches(msg, m.keys.YankFile):
		if text, ok := m.view.SelectedText(); ok && text != "" {
			m.message = "copied selection"
			return m, tea.Batch(tea.SetClipboard(text), setMessageCmd(m.message))
		}
		if patch := m.view.CurrentFilePatch(); patch != "" {
			m.message = "copied patch"
			return m, tea.Batch(tea.SetClipboard(patch), setMessageCmd(m.message))
		}
		m.message = "nothing to copy"
		return m, setMessageCmd(m.message)
	case key.Matches(msg, m.keys.YankHunk):
		if patch := m.view.CurrentHunkPatch(); patch != "" {
			m.message = "copied hunk"
			return m, tea.Batch(tea.SetClipboard(patch), setMessageCmd(m.message))
		}
		m.message = "nothing to copy"
		return m, setMessageCmd(m.message)
	case key.Matches(msg, m.keys.ToggleWS):
		m.cfg.IgnoreWhitespace = !m.cfg.IgnoreWhitespace
		m.message = "ignore whitespace " + onOff(m.cfg.IgnoreWhitespace)
		return m.reloadContent()
	case key.Matches(msg, m.keys.CycleCtx):
		m.cfg.Context = nextContext(m.cfg.Context)
		m.message = "context lines: " + itoa(m.cfg.Context)
		return m.reloadContent()
	case key.Matches(msg, m.keys.SearchNext):
		if m.view.MatchCount() > 0 {
			m.view.HighlightNext()
		}
		return m, nil
	case key.Matches(msg, m.keys.SearchPrev):
		if m.view.MatchCount() > 0 {
			m.view.HighlightPrevious()
		}
		return m, nil
	}

	return m.updateFocus(msg)
}

// switchTab activates a top-level tab.
func (m model) switchTab(tab int) (tea.Model, tea.Cmd) {
	if m.files.Tab() == tab {
		return m, nil
	}
	m.leaveContentTab(m.files.Tab())
	m.files.SetTab(tab)
	m.focus = focusSidebar
	if !m.showLeft || m.showWelcome() {
		m.focus = focusMain
	}
	m.setSize()

	if tab == filelist.TabCommits {
		if m.files.Total() == 0 && !m.logLoaded {
			m.message = "loading commits…"
			return m, tea.Batch(loadLogCmd(m.readContext(), m.cfg.LogLimit), setMessageCmd(m.message))
		}
		if c, ok := m.files.SelectedCommit(); ok {
			return m.showCommit(c)
		}
		if m.logLoaded {
			// A loaded empty log replaces a file diff brought over from the other
			// tab. Otherwise that invisible diff would keep owning the keys.
			m.clearEmptyCommitPane()
			m.setSize()
		}
		return m, nil
	}

	// Back on the files tab: the pane may still be showing a commit diff, so
	// drop the commit notes and force the selected file to reload.
	m.view.SetNotes(nil)
	m.lastLoaded.path, m.lastLoaded.staged = "", false
	if m.files.Total() == 0 {
		m.allChanges = false
		m.allLoading = false
		m.preparePlaygroundInput()
		m.view.SetFile(nil)
		m.d = nil
		m.setSize()
		return m, nil
	}
	if m.allChanges {
		return m.startAllChanges()
	}
	return m.autoLoadFile()
}

// cycleFocus moves focus across the panes, skipping hidden sidebars.
func (m model) cycleFocus(back bool) (tea.Model, tea.Cmd) {
	order := make([]focus, 0, 3)
	if m.showLeft {
		order = append(order, focusSidebar)
	}
	order = append(order, focusMain)
	if m.files.Tab() == filelist.TabCommits && m.showRight && len(m.commitFileList) > 0 {
		order = append(order, focusCommitFiles)
	}
	cur := 0
	for i, f := range order {
		if f == m.focus {
			cur = i
			break
		}
	}
	if back {
		cur = (cur - 1 + len(order)) % len(order)
	} else {
		cur = (cur + 1) % len(order)
	}
	m.focus = order[cur]
	return m, nil
}

func (m model) updateFocus(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// shift+tab walks focus backwards through the same pane order as tab.
	if key.Matches(msg, m.keys.CycleBack) {
		return m.cycleFocus(true)
	}
	switch m.focus {
	case focusSidebar:
		switch {
		case key.Matches(msg, m.keys.Cycle):
			return m.cycleFocus(false)
		case key.Matches(msg, m.keys.Accept):
			// Directories expand/collapse; files open in the main pane.
			if m.files.ToggleSelectedDir() {
				return m, nil
			}
			m.focus = focusMain
			// Make the pane match the row just accepted, even without a key press.
			next, cmd := m.followSelection(nil)
			nm := next.(model)
			if m.files.Tab() == filelist.TabCommits {
				// Enter on a commit lands on the start of its diff.
				nm.view.JumpTo(0)
			}
			return nm, cmd
		case key.Matches(msg, m.keys.Commit):
			return m.startCompose()
		case key.Matches(msg, m.keys.Push):
			return m.startPush()
		case key.Matches(msg, m.keys.Cycle), key.Matches(msg, m.keys.CycleBack):
			// tab is advertised as "next pane" everywhere, so it has to work
			// from the sidebar too and not only from the pane it lands on.
			return m.cycleFocus(key.Matches(msg, m.keys.CycleBack))
		case key.Matches(msg, m.keys.Stage):
			return m.toggleStage(true)
		case key.Matches(msg, m.keys.Unstage):
			return m.toggleStage(false)
		case key.Matches(msg, m.keys.Filter):
			// Delegated to the list below (it owns the filter binding).
		}
		return m.updateSidebar(msg)

	case focusMain:
		switch {
		case key.Matches(msg, m.keys.Back):
			// Esc belongs to the pane: it clears searches and filters, and
			// never steals focus.
			return m, nil
		case key.Matches(msg, m.keys.Cycle):
			return m.cycleFocus(false)
		case key.Matches(msg, m.keys.Top):
			m.dropAnchor()
			return m, m.view.GotoTop()
		case key.Matches(msg, m.keys.Bottom):
			m.dropAnchor()
			return m, m.view.GotoBottom()
		case key.Matches(msg, m.keys.PageDown):
			if !m.view.Selectable() {
				return m.forwardMain(msg)
			}
			m.dropAnchor()
			return m, m.view.PageDown()
		case key.Matches(msg, m.keys.PageUp):
			if !m.view.Selectable() {
				return m.forwardMain(msg)
			}
			m.dropAnchor()
			return m, m.view.PageUp()
		case key.Matches(msg, m.keys.Search):
			cmd := m.search.Activate()
			m.setSize()
			return m, cmd
		case key.Matches(msg, m.keys.Commit):
			return m.startCompose()
		case key.Matches(msg, m.keys.Push):
			return m.startPush()
		case key.Matches(msg, m.keys.StageHere):
			return m.stageHere()
		case key.Matches(msg, m.keys.RangeKey):
			// V starts a range at the cursor and V again takes it back, so the
			// key is its own way out.
			if m.view.RangeActive() {
				m.view.ClearRange()
			} else if !m.view.StartRange() {
				return m.notify("move the cursor first")
			}
			return m, nil
		case key.Matches(msg, m.keys.ApplyMarks) && m.cfg.StageApply == config.StageApplySelect:
			return m.applyMarks()
		case key.Matches(msg, m.keys.Undo):
			return m.undoLast()
		case key.Matches(msg, m.keys.Discard):
			return m.discardHere()
		case key.Matches(msg, m.keys.CursorDown), key.Matches(msg, m.keys.CursorUp):
			// With a staging cursor the pane behaves like a list; without one it
			// stays the reader it has always been, and the commits rail follows
			// the window on its own.
			if !m.view.Selectable() {
				return m.forwardMain(msg)
			}
			// Steering the cursor takes ownership of it away from any pending
			// restore.
			m.dropAnchor()
			delta := 1
			if key.Matches(msg, m.keys.CursorUp) {
				delta = -1
			}
			// A live range is extended by the same keys that move the cursor:
			// V is the whole mode, so there is no second set of keys to learn.
			if m.view.HasRange() || m.view.RangeActive() {
				m.view.ExtendCursor(delta)
			} else {
				m.view.MoveCursor(delta)
			}
			return m, nil
		}
		// Keys belong only to the main pane; the sidebar must not scroll.
		return m.forwardMain(msg)

	default: // focusCommitFiles
		switch {
		case key.Matches(msg, m.keys.Back):
			m.focus = focusMain
			return m, nil
		case key.Matches(msg, m.keys.Cycle):
			return m.cycleFocus(false)
		case key.Matches(msg, m.keys.Accept):
			if idx := m.files.CommitFilesIndex(); idx >= 0 {
				m.focus = focusMain
				m.view.JumpToBandNow(idx)
			}
			return m, nil
		}
		var cmd tea.Cmd
		cmd = m.updateCommitFiles(msg)
		m.focus = focusCommitFiles
		if idx := m.files.CommitFilesIndex(); idx >= 0 {
			m.view.JumpToBandNow(idx)
		}
		return m, cmd
	}
}

// updateSidebar forwards keys to the sidebar list and follows selection
// changes into the main pane.
func (m model) updateSidebar(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	return m.followSelection(m.updateFiles(msg))
}

// followSelection loads the diff for whatever the sidebar now points at.
// extra is folded into the returned command so callers can keep the list
// update command in the same batch.
func (m model) followSelection(extra tea.Cmd) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	// In the all-changes view, and in a pinned commit or range, the pane
	// already holds every diff: following a selection moves the cursor into
	// that file's block and glides the window there, so the sidebar and the
	// pane name the same file.
	if (m.allChanges || m.pinned) && m.files.Tab() == filelist.TabFiles {
		if fs, _ := m.files.SelectedFile(); fs.Path != "" {
			m.view.GotoBand(m.files.SelectedOrdinal() - 1)
		}
		return m, extra
	}

	switch m.files.Tab() {
	case filelist.TabFiles:
		// selectedSide, not the row's staging flag: a partially staged file
		// opens on the work left to stage, the same side the all-changes view
		// shows and the same one a keystroke acts on.
		path, staged := m.selectedSide()
		if path != "" && (path != m.lastLoaded.path || staged != m.lastLoaded.staged || m.lastLoaded.path == "") {
			next, loadCmd := m.showFile(path, staged)
			m = next.(model)
			var preCmd tea.Cmd
			m, preCmd = m.prefetchNeighbors()
			cmd = tea.Batch(loadCmd, preCmd)
		}
	case filelist.TabCommits:
		if c, ok := m.files.SelectedCommit(); ok && c.Hash != m.commit.Hash {
			next, loadCmd := m.showCommit(c)
			m = next.(model)
			cmd = loadCmd
		}
	}

	return m, tea.Batch(extra, cmd)
}

// stepFile moves the selection by delta files and follows it into the main
// pane. It powers the J/K next/previous file bindings.
func (m model) stepFile(delta int) (tea.Model, tea.Cmd) {
	if m.files.Tab() == filelist.TabCommits {
		if m.files.Total() == 0 {
			return m, nil
		}
		m.files.MoveSelection(delta)
		return m.followSelection(nil)
	}
	if !m.files.MoveSelectable(delta) {
		return m, nil
	}
	return m.followSelection(nil)
}

// toggleAllChanges switches the files tab between one-file-at-a-time and a
// single document holding every working-tree change.
func (m model) toggleAllChanges() (tea.Model, tea.Cmd) {
	if m.files.Tab() != filelist.TabFiles {
		m.message = "all changes is only available on the files tab"
		return m, setMessageCmd(m.message)
	}

	m.allChanges = !m.allChanges
	if !m.allChanges {
		m.invalidateAllRead()
		m.allLoading = false
		m.allPendingJump = false
		m.allAdds, m.allDels = 0, 0
		m.message = "single file view"
		next, cmd := m.followSelection(nil)
		return next, tea.Batch(cmd, setMessageCmd(m.message))
	}

	if m.files.Total() == 0 {
		m.allChanges = false
		m.message = "nothing to show"
		return m, setMessageCmd(m.message)
	}

	m.invalidateFileRead()
	m.allLoading = true
	m.lastLoaded.path, m.lastLoaded.staged = "", false
	m.view.SetFile(nil)
	m.view.SetNotes(nil)
	m.d = nil
	m.message = "all changes"
	next, cmd := m.startAllChanges()
	return next, tea.Batch(cmd, setMessageCmd(m.message))
}

// startAllChanges restarts the streaming all-changes document. The generation
// token makes chunks from an older load harmless: they arrive, they are
// dropped.
func (m model) startAllChanges() (tea.Model, tea.Cmd) {
	entries := m.files.OrderedEntries()
	opts := m.diffOptions()

	m.allEntries = entries
	m.allSides = blockSides(m.cfg, entries, 0, len(entries))
	m.allGen++
	m.invalidateBlockReads()
	m.allLoading = true
	m.allPendingJump = false
	m.allAdds, m.allDels = 0, 0
	// A refresh keeps the reader in place; a toggle starts at the file the
	// sidebar selects, which is what the reader just asked for.
	m.allRestore, m.allAnchor = m.allAnchor, -1
	m.view.SetNotes(nil)
	ctx := m.beginRead(allRead)
	m.view.SetDocument(blockLoader(ctx, entries, opts, m.noteStore, m.noteWidth()))
	m.d = &diff.Diff{}

	return m, loadAllChangesCmd(ctx, entries, m.allSides, m.allGen, opts)
}

// blockLoader re-diffs block i when the virtual document needs its rows
// again. The status snapshot and the content-addressed diff cache make this a
// map lookup in the common case.
func blockLoader(ctx context.Context, entries []filelist.Entry, opts git.Options, store notes.Store, width int) func(i int) *diff.File {
	return func(i int) *diff.File {
		if i < 0 || i >= len(entries) {
			return nil
		}
		ctx = nonNilContext(ctx)
		e := entries[i]
		f, err := git.FileDiffContext(ctx, e.Status.Path, e.Staged, opts)
		if err = readResultError(ctx, err); readCanceled(err) {
			return nil
		}
		if err != nil || f == nil {
			return &diff.File{
				OldPath: e.Status.Path,
				NewPath: e.Status.Path,
				Kind:    diff.Modified,
				Lines:   []diff.Line{{Kind: diff.NoNewline, Text: "diff unavailable"}},
			}
		}
		return withNotes(f, store.For(e.Status.Path), width)
	}
}

func (m model) toggleStage(staged bool) (tea.Model, tea.Cmd) {
	if m.pinned {
		return m.notify(readOnlyNotice)
	}
	if dir, dirStaged, ok := m.files.SelectedDir(); ok {
		return m.stageDir(dir, dirStaged, staged)
	}
	fs, isStaged := m.files.SelectedFile()
	if fs.Path == "" {
		return m, nil
	}
	// "s" stages (from the unstaged section), "u" unstages.
	if staged == isStaged {
		return m, nil
	}
	return m, stageCmd(fs.Path, staged)
}

// stageDir stages or unstages a whole folder. The row already says which side
// its files are on, so asking for that same side is asking for nothing.
func (m model) stageDir(dir string, dirStaged, want bool) (tea.Model, tea.Cmd) {
	switch {
	case dirStaged && want:
		return m.notify("already staged: " + dir)
	case !dirStaged && !want:
		return m.notify("nothing staged in " + dir)
	}
	files := m.files.FilesUnder(dir, dirStaged)
	if len(files) == 0 {
		return m.notify("nothing to " + stagingVerb(want) + " in " + dir)
	}
	return m, stageDirCmd(dir, want, len(files))
}

func (m model) startCompose() (tea.Model, tea.Cmd) {
	if m.pinned {
		m.message = readOnlyNotice
		return m, setMessageCmd(m.message)
	}
	if m.files.StagedCount() == 0 {
		m.message = "nothing staged — press s to stage files"
		return m, setMessageCmd(m.message)
	}
	m.state = stateCompose
	m.focus = focusSidebar
	m.amend = false
	m.compose.Reset()
	m.setSize()
	return m, m.compose.Focus()
}

func (m model) updateCompose(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.state = stateShowList
		m.compose.Blur()
		m.setSize()
		return m, nil
	case "ctrl+s", "ctrl+enter":
		text := m.compose.Value()
		if text == "" {
			m.message = "commit message is empty"
			return m, setMessageCmd(m.message)
		}
		return m, commitCmd(text, m.amend)
	case "ctrl+a":
		// Amend is a property of the commit being written, so it belongs in
		// the dialog that writes it rather than on a key in the list.
		m.amend = !m.amend
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	}
	return m.updateChildren(msg)
}

func (m model) updateSearch(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		// Results are already live; enter just leaves the input and keeps the
		// query on screen, muted, until esc clears it.
		m.search.Deactivate()
		m.searchApplied = m.view.SearchTerm() != ""
		m.setSize()
		return m, nil
	case "esc":
		m.search.Deactivate()
		m.search.Clear()
		m.searchApplied = false
		m.view.ClearSearch()
		m.setSize()
		return m, nil
	}

	var cmds []tea.Cmd
	var cmd tea.Cmd
	cmd = m.applySearch(msg)
	cmds = append(cmds, cmd)
	m.spinner, cmd = m.spinner.Update(msg)
	cmds = append(cmds, cmd)

	// Search as the term is typed: the window answers now, the rest of the
	// document follows from the background scan.
	if term := m.search.Value(); term == "" {
		m.view.ClearSearch()
	} else {
		_, searchCmd := m.view.Search(term)
		if searchCmd != nil {
			cmds = append(cmds, searchCmd)
		}
	}
	return m, tea.Batch(cmds...)
}

// forwardMain forwards keys to the diff pane only, so the sidebar never
// scrolls while the main content has focus.
func (m model) forwardMain(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	var cmd tea.Cmd
	before := m.view.YOffset()
	cmd = m.applyView(msg)
	cmds = append(cmds, cmd)
	if m.view.YOffset() != before {
		// Reading somewhere else means the operation's anchor no longer names
		// where the reader is, and a later refresh must not pull them back.
		m.dropAnchor()
	}
	m.spinner, cmd = m.spinner.Update(msg)
	cmds = append(cmds, cmd)
	return m, tea.Batch(cmds...)
}

// refresh reloads the data behind the current page.
func (m model) refresh() (tea.Model, tea.Cmd) {
	switch {
	case m.fromStdin:
		// There is nothing to reload: the bytes were read once and are gone.
		return m.notify("standard input is read once")
	case m.files.Tab() == filelist.TabCommits:
		return m, loadLogCmd(m.readContext(), m.cfg.LogLimit)
	case m.pinned:
		return m, loadPinnedCmd(m.readContext(), m.src, m.diffOptions())
	default:
		status := m.requestStatus(false)
		return m, status
	}
}

// reloadContent regenerates whatever diff the main pane is showing. The
// cached copy for the old options is dropped because the options changed.
func (m model) reloadContent() (tea.Model, tea.Cmd) {
	if m.fromStdin {
		return m.notify("standard input is read once")
	}
	if m.pinned {
		return m, tea.Batch(loadPinnedCmd(m.readContext(), m.src, m.diffOptions()), setMessageCmd(m.message))
	}
	if m.files.Tab() == filelist.TabCommits {
		m.cache.Delete(commitCacheKey(m.commit.Hash, m.cfg))
		next, cmd := m.showCommit(m.commit)
		return next, tea.Batch(cmd, setMessageCmd(m.message))
	}
	if m.allChanges {
		next, cmd := m.startAllChanges()
		return next, tea.Batch(cmd, setMessageCmd(m.message))
	}
	fs, staged := m.files.SelectedFile()
	if fs.Path == "" {
		status := m.requestStatus(false)
		return m, tea.Batch(status, setMessageCmd(m.message))
	}
	m.cache.Delete(fileCacheKey(fs.Path, staged, m.cfg))
	next, cmd := m.showFile(fs.Path, staged)
	return next, tea.Batch(cmd, setMessageCmd(m.message))
}

func (m *model) applyStyles(st styles.Styles) {
	m.styles = st
	m.files.SetStyles(st)
	m.view.SetStyles(st)
	m.status.SetStyles(st)
	m.search.SetStyles(st)
	m.compose.SetStyles(st)
	m.spinner = spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(st.SpinnerStyle()))
}

// setSize computes the persistent chrome and the pane rectangles with the
// ultraviolet layout engine. The help view lives below the footer bar, like
// glow, so it eats into the content height while open.
func (m *model) setSize() {
	w, h := m.width, m.height
	if w < 1 || h < 1 {
		return
	}

	helpH := 0
	if m.help {
		helpH = m.helpHeight()
	}
	contentH := max(1, h-2-helpH) // header bar + footer bar

	var header, body, footer uv.Rectangle
	layout.Vertical(layout.Len(1), layout.Len(contentH), layout.Len(1)).
		Split(uv.Rect(0, 0, w, h)).
		Assign(&header, &body, &footer)

	sidebarW := min(max(10, m.cfg.SidebarWidth), max(10, w/2))
	filesW := min(30, max(14, w/4))
	hideSidebars := m.files.Tab() == filelist.TabCommits && m.showWelcome()
	if !m.showLeft || hideSidebars {
		sidebarW = 0
	}
	if !m.showRight || hideSidebars {
		filesW = 0
	}

	// The search line (input or applied) takes a row of the main pane, so the
	// diff renders one row shorter and its scrollbar ends up right above it.
	searchRows := 0
	if m.search.Active() || m.searchApplied {
		searchRows = 1
	}
	inset := m.paneInset()
	gapLeft, gapRight := 0, 0
	if m.cfg.Borderless {
		if sidebarW > 0 {
			gapLeft = 1
		}
		if filesW > 0 {
			gapRight = 1
		}
	}

	switch m.files.Tab() {
	case filelist.TabCommits:
		var commits, leftGap, main, rightGap, commitFiles uv.Rectangle
		layout.Horizontal(layout.Len(sidebarW), layout.Len(gapLeft), layout.Fill(1), layout.Len(gapRight), layout.Len(filesW)).
			Split(body).
			Assign(&commits, &leftGap, &main, &rightGap, &commitFiles)
		m.sideRect = commits
		m.mainRect = main
		m.commitFilesRct = commitFiles
		m.files.SetSize(max(1, max(0, sidebarW-2*inset)), max(1, commits.Dy()-2*inset))
		m.files.SetCommitFilesSize(max(1, max(0, filesW-2*inset)), max(1, commitFiles.Dy()-2*inset))
		m.view.SetSize(max(1, main.Dx()-2*inset), max(1, main.Dy()-2*inset-searchRows))
	default:
		var side, gap, main uv.Rectangle
		layout.Horizontal(layout.Len(sidebarW), layout.Len(gapLeft), layout.Fill(1)).
			Split(body).
			Assign(&side, &gap, &main)
		m.sideRect = side
		m.mainRect = main
		m.commitFilesRct = uv.Rect(0, 0, 0, 0)
		m.files.SetSize(max(1, max(0, side.Dx()-2*inset)), max(1, side.Dy()-2*inset))
		m.view.SetSize(max(1, main.Dx()-2*inset), max(1, main.Dy()-2*inset-searchRows))
	}

	m.status.SetWidth(w)
	m.search.SetWidth(max(1, m.mainRect.Dx()-2*inset))

	// Notes wrap on their own, so a resize lays them out again.
	if nw := m.noteWidth(); nw != m.noteWrapWidth {
		m.noteWrapWidth = nw
		if len(m.noteStore.Notes) > 0 && !m.noteMode {
			m.reannotate()
		}
	}
}

func nextContext(current int) int {
	for i, c := range contextCycle {
		if c == current {
			return contextCycle[(i+1)%len(contextCycle)]
		}
	}
	return 3
}

func viewMode(split bool) string {
	if split {
		return "split"
	}
	return "unified"
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

// commitNotes renders the commit metadata block shown above a commit diff.
func commitNotes(st styles.Styles, c git.Commit, files []*diff.File) []string {
	// No left margin: the pane's own gutter already separates text from the
	// border, and a leading space shows up as an indent when wrap is off.
	hash := lipgloss.NewStyle().Foreground(st.HashActiveFg()).Bold(true).Render(c.Hash)
	meta := st.Subtle().Render(c.Author + " · " + c.When)
	title := lipgloss.NewStyle().Foreground(st.TitleActiveFg()).Bold(true).Render(c.Subject)
	lines := []string{
		hash + " " + meta,
		title,
	}
	// The commit body belongs to the diff pane, under the subject, and is
	// shown in full: every line the message has, wrapped at the pane width.
	body := lipgloss.NewStyle().Foreground(st.DescNormalFg())
	if desc := strings.TrimSpace(c.Description); desc != "" {
		for _, line := range strings.Split(desc, "\n") {
			lines = append(lines, body.Render(strings.TrimRight(line, " \t")))
		}
	}
	lines = append(lines, changedFileNotes(st, files)...)
	return append(lines, "")
}

// commitFileNoteLimit caps the file summary in the notes: a commit with a
// thousand files already has its per-file bands in the diff below.
const commitFileNoteLimit = 20

// documentNotes is the pane header for a document with no commit behind it.
func documentNotes(st styles.Styles, label string, files []*diff.File, preamble []string) []string {
	title := lipgloss.NewStyle().Foreground(st.TitleActiveFg()).Bold(true).Render(label)
	lines := []string{title}
	lines = append(lines, preambleNotes(st, preamble)...)
	lines = append(lines, changedFileNotes(st, files)...)
	return append(lines, "")
}

// preambleNoteLimit caps the mail shown above the file list.
const preambleNoteLimit = 30

func preambleNotes(st styles.Styles, preamble []string) []string {
	if len(preamble) == 0 {
		return nil
	}
	shown := min(len(preamble), preambleNoteLimit)
	lines := make([]string, 0, shown+2)
	lines = append(lines, "")
	lines = append(lines, preamble[:shown]...)
	if rest := len(preamble) - shown; rest > 0 {
		lines = append(lines, st.Subtle().Render(" … "+itoa(rest)+" more"))
	}
	return lines
}

// changedFileNotes renders the commit's changed files with their line counts,
// so the pane says what changed before the first hunk is scrolled into view.
// Paths form one column and the two count columns line up to their right; the
// header carries the totals in the same columns. Counts that are not known yet
// (a lazily loaded commit) leave their columns off.
func changedFileNotes(st styles.Styles, files []*diff.File) []string {
	if len(files) == 0 {
		return nil
	}
	shown := min(len(files), commitFileNoteLimit)

	maxPath, maxAdd, maxDel := 0, 0, 0
	totalAdd, totalDel, known := 0, 0, 0
	for _, f := range files {
		maxPath = max(maxPath, ansi.StringWidth(f.Path()))
		if f.Additions >= 0 && f.Deletions >= 0 {
			totalAdd += f.Additions
			totalDel += f.Deletions
			known++
		}
	}
	for _, f := range files[:shown] {
		if f.Additions >= 0 && f.Deletions >= 0 {
			maxAdd = max(maxAdd, len("+"+itoa(f.Additions)))
			maxDel = max(maxDel, len("-"+itoa(f.Deletions)))
		}
	}
	if known > 0 {
		maxAdd = max(maxAdd, len("+"+itoa(totalAdd)))
		maxDel = max(maxDel, len("-"+itoa(totalDel)))
	}
	// The header shares the path column, so it counts towards its width.
	maxPath = max(maxPath, ansi.StringWidth(plural(len(files), "file")+" changed"))

	// row pads the label into the path column, then right-aligns the counts in
	// their own columns so every line reads as a table.
	row := func(plain, styled string, add, del int, counts bool) string {
		if !counts {
			return styled
		}
		gap := strings.Repeat(" ", max(1, maxPath-ansi.StringWidth(plain)+4))
		a, d := "+"+itoa(add), "-"+itoa(del)
		return styled + gap +
			strings.Repeat(" ", maxAdd-len(a)) + st.GreenFg(a) + "  " +
			strings.Repeat(" ", maxDel-len(d)) + st.RedFg(d)
	}

	header := plural(len(files), "file") + " changed"
	lines := []string{"", row(header, st.Subtle().Render(" "+header), totalAdd, totalDel, known > 0)}
	pathStyle := lipgloss.NewStyle().Foreground(st.DescNormalFg())
	for _, f := range files[:shown] {
		counts := f.Additions >= 0 && f.Deletions >= 0
		lines = append(lines, row(f.Path(), " "+pathStyle.Render(f.Path()), f.Additions, f.Deletions, counts))
	}
	if rest := len(files) - shown; rest > 0 {
		lines = append(lines, st.Subtle().Render(" … "+itoa(rest)+" more"))
	}
	return lines
}

func nonNilContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func loadStatusCmd(ctx context.Context, seq int, polled bool) tea.Cmd {
	return func() tea.Msg {
		ctx = nonNilContext(ctx)
		start := time.Now()
		st, err := git.WorkingTreeContext(ctx)
		return statusLoadedMsg{
			staged:      st.Staged,
			unstaged:    st.Unstaged,
			fingerprint: st.Fingerprint,
			cost:        time.Since(start),
			polled:      polled,
			seq:         seq,
			err:         readResultError(ctx, err),
		}
	}
}

// loadRepoInfoCmd resolves the header label: the branch and the repository name.
// It opens the repository, so it runs as a command rather than in front of the
// first frame.
func loadRepoInfoCmd(ctx context.Context) tea.Cmd {
	return func() tea.Msg {
		ctx = nonNilContext(ctx)
		if err := ctx.Err(); err != nil {
			return repoInfoMsg{err: err}
		}
		branch := git.BranchContext(ctx)
		if err := ctx.Err(); err != nil {
			return repoInfoMsg{err: err}
		}
		project := git.ProjectNameContext(ctx)
		return repoInfoMsg{branch: branch, project: project, err: readResultError(ctx, nil)}
	}
}

func loadFileDiffCmd(ctx context.Context, path string, staged bool, opts git.Options, seq int) tea.Cmd {
	return func() tea.Msg {
		ctx = nonNilContext(ctx)
		f, err := git.FileDiffContext(ctx, path, staged, opts)
		return fileLoadedMsg{file: f, err: readResultError(ctx, err), path: path, staged: staged, seq: seq}
	}
}

func loadCommitDiffCmd(ctx context.Context, c git.Commit, opts git.Options, seq int) tea.Cmd {
	return func() tea.Msg {
		ctx = nonNilContext(ctx)
		d, err := git.DiffContext(ctx, git.Source{Kind: git.SourceCommit, Ref1: c.Hash}, opts)
		if err = readResultError(ctx, err); err != nil {
			return commitLoadedMsg{commit: c, err: err, seq: seq}
		}
		return commitLoadedMsg{file: diff.Aggregate(d.Files), files: d.Files, commit: c, seq: seq}
	}
}

// loadPinnedCmd builds the diff a startup ref asked for: a commit or a range,
// as one document, with the same aggregate the commits tab uses.
func loadPinnedCmd(ctx context.Context, src git.Source, opts git.Options) tea.Cmd {
	return func() tea.Msg {
		ctx = nonNilContext(ctx)
		d, err := git.DiffContext(ctx, src, opts)
		if err = readResultError(ctx, err); err != nil {
			return pinnedLoadedMsg{src: src, err: err}
		}
		return pinnedLoadedMsg{src: src, file: diff.Aggregate(d.Files), files: d.Files}
	}
}

// loadCommitListCmd asks for a commit's changed paths, which comes from tree
// data alone and works even when the content is not present locally.
func loadCommitListCmd(ctx context.Context, c git.Commit, seq int) tea.Cmd {
	return func() tea.Msg {
		ctx = nonNilContext(ctx)
		changes, err := git.CommitChangeListContext(ctx, c.Hash)
		return commitListMsg{ctx: ctx, commit: c, changes: changes, seq: seq, err: readResultError(ctx, err)}
	}
}

// loadCommitChunkCmd diffs the next slice of a large commit's files.
func loadCommitChunkCmd(ctx context.Context, c git.Commit, changes []git.CommitChange, from, seq int, opts git.Options) tea.Cmd {
	return func() tea.Msg {
		ctx = nonNilContext(ctx)
		msg := commitChunkMsg{ctx: ctx, commit: c, changes: changes, from: from, seq: seq}
		if err := ctx.Err(); err != nil {
			msg.err = err
			return msg
		}
		end := min(from+commitChunkFiles, len(changes))
		msg.files = make([]*diff.File, 0, max(0, end-from))
		for _, ch := range changes[from:end] {
			f, err := git.FileAtCommitContext(ctx, c.Hash, ch, opts)
			if err != nil {
				if readCanceled(err) {
					msg.err = err
					msg.files = nil
					return msg
				}
				f = diff.Unavailable(ch.Path, err.Error())
			}
			msg.files = append(msg.files, f)
		}
		if msg.err = readResultError(ctx, nil); msg.err != nil {
			msg.files = nil
		}
		return msg
	}
}

func loadLogCmd(ctx context.Context, limit int) tea.Cmd {
	return func() tea.Msg {
		ctx = nonNilContext(ctx)
		commits, err := git.LogContext(ctx, limit)
		return logLoadedMsg{commits: commits, err: readResultError(ctx, err)}
	}
}

// allChunkSize is how many files the all-changes loader diffs per message.
// Small enough that the per-message overhead disappears, large enough that the
// background generation of a big repository stays far ahead of the reader.
const allChunkSize = 24

// allFirstChunkSize is how many files the very first all-changes message diffs.
// It is deliberately tiny: the first frame must paint as soon as the reader asks
// for all changes, before the rest of the stream has even been generated. Later
// chunks jump to allChunkSize for throughput.
const allFirstChunkSize = 2

// allChunkFiles is how many files the chunk starting at from should hold.
func allChunkFiles(from int) int {
	if from == 0 {
		return allFirstChunkSize
	}
	return allChunkSize
}

const (
	// commitEagerFiles is how many changed files a commit may have before its
	// document is built lazily. Below it the per-file stats are worth diffing
	// everything up front; above it, generating every file before the first
	// screen would make a large merge commit expensive to even look at.
	commitEagerFiles = 64

	// commitChunkFiles is how many of a large commit's files are diffed per
	// message while its document streams in.
	commitChunkFiles = 12
)

// loadAllChangesCmd starts the all-changes document. Files are diffed a chunk
// at a time and appended to the document as they arrive, so a repository with
// thousands of changed files still shows its first screen immediately.
func loadAllChangesCmd(ctx context.Context, entries []filelist.Entry, sides []diffview.BlockSide, gen int, opts git.Options) tea.Cmd {
	return loadAllChunkCmd(ctx, entries, sides, 0, gen, opts)
}

func loadAllChunkCmd(ctx context.Context, entries []filelist.Entry, sides []diffview.BlockSide, from, gen int, opts git.Options) tea.Cmd {
	return func() tea.Msg {
		ctx = nonNilContext(ctx)
		end := min(from+allChunkFiles(from), len(entries))
		targets := make([]git.DiffTarget, end-from)
		for i, e := range entries[from:end] {
			targets[i] = git.DiffTarget{Path: e.Status.Path, Staged: e.Staged}
		}
		files, err := git.DiffTargetsContext(ctx, targets, opts)
		sideEnd := min(end, len(sides))
		sideFrom := min(from, sideEnd)
		return allChunkMsg{
			ctx:     ctx,
			entries: entries,
			files:   files,
			sides:   sides[sideFrom:sideEnd],
			from:    from,
			gen:     gen,
			done:    end >= len(entries),
			err:     readResultError(ctx, err),
		}
	}
}

// stageCmd stages or unstages one whole file. It reports the scope as "file"
// so the reader can be moved on to the next file afterwards: a file that has
// just been dealt with is no longer the thing to look at.
func stageCmd(path string, staged bool) tea.Cmd {
	return func() tea.Msg {
		var err error
		op := "stage"
		if staged {
			err = git.Stage(path)
		} else {
			op = "unstage"
			err = git.Unstage(path)
		}
		return stageDoneMsg{staged: staged, op: op, path: path, scope: "file", err: err}
	}
}

// stageDirCmd stages or unstages every file under a folder in one git call. The
// scope is "dir", so the reader stays where they are: the folder they just
// dealt with is the thing to look at, unlike a file, which is done.
func stageDirCmd(path string, staged bool, files int) tea.Cmd {
	return func() tea.Msg {
		var err error
		op := "stage"
		if staged {
			err = git.Stage(path)
		} else {
			op = "unstage"
			err = git.Unstage(path)
		}
		return stageDoneMsg{staged: staged, op: op, path: path, scope: "dir", files: files, err: err}
	}
}

func commitCmd(message string, amend bool) tea.Cmd {
	return func() tea.Msg {
		hash, err := git.CommitWith(message, git.CommitOptions{Amend: amend})
		return committedMsg{hash: hash, err: err}
	}
}

// startPush runs the push in the background and marks the footer busy. A push
// goes over the network, so it can take a while, and a silent pause would read
// as a hang.
func (m model) startPush() (tea.Model, tea.Cmd) {
	if m.pushing || m.pinned {
		return m, nil
	}
	m.pushing = true
	m.message = ""
	return m, pushCmd()
}

func pushCmd() tea.Cmd {
	return func() tea.Msg {
		return pushedMsg{err: git.Push()}
	}
}

// noticeKindOf classifies a footer message into a notice colour family. Every
// site already names its outcome in the text, so the text is the classifier.
func noticeKindOf(text string) styles.NoticeKind {
	switch {
	case text == "":
		return styles.NoticeInfo
	case looksLikeFailure(text):
		return styles.NoticeFail
	case strings.HasPrefix(text, "nothing"), strings.HasPrefix(text, "no "),
		strings.Contains(text, "unavailable"):
		return styles.NoticeWarn
	case strings.HasPrefix(text, "copied"), strings.HasPrefix(text, "committed"),
		strings.HasPrefix(text, "undid"), strings.HasPrefix(text, "staged"),
		strings.HasPrefix(text, "unstaged"), strings.HasPrefix(text, "discarded"),
		text == "pushed!":
		return styles.NoticeOkay
	default:
		return styles.NoticeInfo
	}
}

// looksLikeFailure reports whether a message came from an error, which every
// other classification must not claim as an ordinary notice.
func looksLikeFailure(text string) bool {
	for _, word := range []string{
		"error", "failed", "fatal", "invalid", "denied", "refused", "unable",
		"cannot", "no such", "not found", "conflict", "timeout", "panic",
	} {
		if strings.Contains(strings.ToLower(text), word) {
			return true
		}
	}
	return false
}

// noticeTick asks the model for the next scramble frame.
func noticeTick() tea.Cmd {
	return tea.Tick(statusbar.NoticeDuration/10, func(time.Time) tea.Msg {
		return noticeTickMsg{}
	})
}

func setMessageCmd(string) tea.Cmd {
	return tea.Tick(messageHold, func(time.Time) tea.Msg {
		return clearMsgMsg{}
	})
}

// ---------------------------------------------------------------- config file

// configWatchInterval is how often the config file is re-checked. A tick is
// cheaper than a filesystem watcher dependency, and a second of latency on an
// edit made in another window is not worth one.
const configWatchInterval = time.Second

// configTickMsg asks the model to look at the config file again.
type configTickMsg struct{}

func configTick() tea.Cmd {
	return tea.Tick(configWatchInterval, func(time.Time) tea.Msg {
		return configTickMsg{}
	})
}

type notesTickMsg struct{}

const notesWatchInterval = time.Second

func notesTick() tea.Cmd {
	return tea.Tick(notesWatchInterval, func(time.Time) tea.Msg {
		return notesTickMsg{}
	})
}

// watchNotes reloads the store when another process wrote it, and leaves a
// draft in progress alone.
func (m model) watchNotes() (tea.Model, tea.Cmd) {
	if m.notesPath == "" || m.noteMode {
		return m, notesTick()
	}
	stamp := fileStamp(m.notesPath)
	if stamp == m.notesStamp {
		return m, notesTick()
	}
	m.notesStamp = stamp
	return m, tea.Batch(loadNotesCmd(), notesTick())
}

// fileStamp fingerprints one file by mtime and size. An empty stamp means the
// file does not exist yet.
func fileStamp(path string) string {
	if path == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
}

// applyConfig makes a freshly loaded config take effect without a restart.
func (m *model) applyConfig(cfg config.Config) tea.Cmd {
	old := m.cfg
	m.cfg = cfg
	m.view.SetSmooth(cfg.SmoothScroll)
	m.view.SetLineNumbers(cfg.LineNumbers)
	// Wrap cannot ride on top of the two-column layout: the columns are
	// already narrow, and wrapped columns would need variable row heights.
	cfg.SplitView = cfg.SplitView && !cfg.Wrap
	m.view.SetWrap(cfg.Wrap)
	m.view.SetSplit(cfg.SplitView)
	m.view.SetSyntax(cfg.Syntax)
	m.view.SetBorderless(cfg.Borderless)
	// The sidebars are also toggled by hand, so they only move when the file
	// on disk actually says something different from what is on screen.
	if cfg.ShowLeftSidebar != old.ShowLeftSidebar {
		m.showLeft = cfg.ShowLeftSidebar
		if !m.showLeft && m.focus == focusSidebar {
			m.focus = focusMain
		}
	}
	if cfg.ShowRightSidebar != old.ShowRightSidebar {
		m.showRight = cfg.ShowRightSidebar
		if !m.showRight && m.focus == focusCommitFiles {
			m.focus = focusMain
		}
	}
	if cfg.SidebarWidth != old.SidebarWidth || cfg.LogLimit != old.LogLimit ||
		cfg.ShowLeftSidebar != old.ShowLeftSidebar || cfg.ShowRightSidebar != old.ShowRightSidebar ||
		cfg.Borderless != old.Borderless {
		m.setSize()
	}
	var watchCmd tea.Cmd
	if cfg.Watch != old.Watch {
		m.pollGen++
		if cfg.Watch {
			// A watcher that failed before is worth retrying: the reason may
			// have been a limit that was raised since.
			m.watchOff = false
			dirs, files := m.watchTargets()
			watchCmd = tea.Batch(m.startWatch(dirs, files), m.statusTick())
		} else {
			m.stopWatch()
		}
	}
	if cfg.Context != old.Context || cfg.IgnoreWhitespace != old.IgnoreWhitespace {
		// The diffs change shape with the options, and a snapshot taken under
		// the old ones cannot be compared with a diff taken under the new ones.
		m.forgetDiffs()
		next, cmd := m.reloadContent()
		*m = next.(model)
		return tea.Batch(watchCmd, cmd)
	}
	return watchCmd
}

// saveSetting persists one TUI toggle, appending the failure to the current
// message instead of dropping it. The file is always written whole, so it
// stays a complete configuration whatever was toggled.
func (m *model) saveSetting() {
	if err := m.saveConfig(); err != nil {
		m.message += " (not saved: " + err.Error() + ")"
	}
}

// saveConfig writes the current settings back to the config file, so a toggle
// survives the next start. The stamp is refreshed so the watcher does not read
// our own write as an external edit.
func (m *model) saveConfig() error {
	if m.cfgPath == "" {
		return nil
	}
	if err := config.Save(m.cfgPath, m.cfg); err != nil {
		return err
	}
	m.cfgStamp = fileStamp(m.cfgPath)
	return nil
}

// watchConfig reloads the config file when it changed on disk, so an edit made
// in another window shows up in the running TUI. Twig's own saves refresh the
// stamp first, so they never trigger a reload.
func (m model) watchConfig() (tea.Model, tea.Cmd) {
	if m.cfgPath == "" {
		m.configTicking = false
		return m, nil
	}

	stamp := fileStamp(m.cfgPath)
	if stamp == m.cfgStamp {
		return m, configTick()
	}
	m.cfgStamp = stamp
	if stamp == "" {
		// The file was removed: keep the settings that are running.
		return m, configTick()
	}

	cfg, err := config.Load(m.cfgPath)
	if err != nil {
		m.message = "config: " + err.Error()
		return m, tea.Batch(configTick(), setMessageCmd(m.message))
	}

	cmd := m.applyConfig(cfg)
	m.message = "config reloaded"
	return m, tea.Batch(cmd, configTick(), setMessageCmd(m.message))
}
