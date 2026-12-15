package ui

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"samouly.fun/twig/internal/git"
	"samouly.fun/twig/internal/watch"
)

// TestWatchDisabledKeepsNoWatcher covers the config switch: nothing is started
// and any running watcher is closed.
func TestWatchDisabledKeepsNoWatcher(t *testing.T) {
	m := testModel(120, 30)
	m.cfg.Watch = false

	if cmd := m.watchCommands([]git.FileStatus{{Path: "a.go", Letter: "M"}}, nil); cmd != nil {
		t.Fatal("a watcher command was issued while watching is off")
	}
	if m.watcher != nil {
		t.Fatal("a watcher was installed while watching is off")
	}
	if m.statusTick() != nil {
		t.Fatal("the poll chain kept running while watching is off")
	}
}

// TestRequestStatusIsSingleFlight covers the guard that keeps refreshes from
// stacking: a second request while one is in flight is dropped, and the next
// one after the result is allowed again.
func TestRequestStatusIsSingleFlight(t *testing.T) {
	m := testModel(120, 30)

	first := m.requestStatus(false)
	if first == nil {
		t.Fatal("the first request should schedule a status run")
	}
	if !m.statusPending {
		t.Fatal("the run was not marked in flight")
	}
	if second := m.requestStatus(false); second != nil {
		t.Fatal("a second request was queued behind the first")
	}

	next, _ := m.Update(statusLoadedMsg{fingerprint: "f", seq: m.statusSeq})
	after := next.(model)
	if after.statusPending {
		t.Fatal("the result did not clear the in-flight mark")
	}
	if again := after.requestStatus(false); again == nil {
		t.Fatal("no request was allowed after the previous result landed")
	}
}

// TestRefreshModeOnlyWhenDegraded covers the footer pill: nothing while the
// watcher is live or still starting, "polling" once events are not carrying
// the view.
func TestRefreshModeOnlyWhenDegraded(t *testing.T) {
	m := testModel(120, 30)
	if got := m.refreshMode(); got != "" {
		t.Fatalf("refresh mode = %q while the watcher is starting", got)
	}

	m.watchOff = true
	if got := m.refreshMode(); got != "polling" {
		t.Fatalf("refresh mode = %q without a backend, want polling", got)
	}
	m.watchOff = false

	w, err := watch.New(watch.Options{Dirs: []string{t.TempDir()}})
	if err != nil {
		t.Skipf("no watcher on this platform: %v", err)
	}
	t.Cleanup(func() { _ = w.Close() })
	m.watcher = w
	m.watchHealth = w.Health()
	if got := m.refreshMode(); got != "" {
		t.Fatalf("refresh mode = %q with a live watcher", got)
	}

	// a partial set is not live, and has to say so
	m.watchHealth.Failed = 1
	if got := m.refreshMode(); got != "polling" {
		t.Fatalf("refresh mode = %q with a failed watch, want polling", got)
	}
}

// TestPollMissDegradesTheWatcher covers a watcher that is installed but never
// delivers: the poll finding a change it did not report is the only symptom.
func TestPollMissDegradesTheWatcher(t *testing.T) {
	fresh := testModel(120, 30)
	fresh.watchHealth = watch.Health{Backend: "fake", Dirs: 1}
	fresh.watchLastEvent = time.Now()
	if fresh.checkWatchTrust(true, true) {
		t.Fatal("a recent event should not degrade the watcher")
	}

	manual := testModel(120, 30)
	manual.watchHealth = watch.Health{Backend: "fake", Dirs: 1}
	manual.watchLastEvent = time.Now().Add(-time.Minute)
	if manual.checkWatchTrust(false, true) {
		t.Fatal("a run the poll did not ask for should not degrade the watcher")
	}
	if manual.checkWatchTrust(true, false) {
		t.Fatal("a poll that found nothing should not degrade the watcher")
	}

	m := testModel(120, 30)
	m.watchHealth = watch.Health{Backend: "fake", Dirs: 1}
	m.watchLastEvent = time.Now().Add(-time.Minute)
	if !m.checkWatchTrust(true, true) {
		t.Fatal("a poll that found an unreported change should degrade the watcher")
	}
	if got := m.refreshMode(); got != "polling" {
		t.Fatalf("refresh mode = %q after degrading, want polling", got)
	}
	if m.checkWatchTrust(true, true) {
		t.Fatal("degrading twice should not report twice")
	}
	if m.watching() {
		t.Fatal("a degraded watcher must not count as watching")
	}
}

func TestWatchToggleKeepsOnePollGeneration(t *testing.T) {
	m := testModel(120, 30)
	cfg := m.cfg
	if !cfg.Watch {
		cfg.Watch = true
		_ = m.applyConfig(cfg)
	}

	var stale []statusPollMsg
	for range 4 {
		superseded := statusPollMsg{gen: m.pollGen}
		stale = append(stale, superseded)
		cfg.Watch = false
		_ = m.applyConfig(cfg)
		next, cmd := m.update(superseded)
		m = next.(model)
		if cmd != nil || m.statusPending {
			t.Fatal("a poll arrived after watching was disabled")
		}

		cfg.Watch = true
		if cmd := m.applyConfig(cfg); cmd == nil {
			t.Fatal("enabling watching did not schedule a poll")
		}
	}

	for _, poll := range stale {
		next, cmd := m.update(poll)
		m = next.(model)
		if cmd != nil || m.statusPending {
			t.Fatalf("stale poll generation %d was rearmed", poll.gen)
		}
	}

	next, cmd := m.update(statusPollMsg{gen: m.pollGen})
	m = next.(model)
	if cmd == nil || !m.statusPending {
		t.Fatal("the current poll did not request status and rearm")
	}
	raw := cmd()
	batch, ok := raw.(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatalf("current poll returned %T, want one status request and one timer", raw)
	}

	next, cmd = m.update(statusPollMsg{gen: m.pollGen})
	m = next.(model)
	if cmd == nil || !m.statusPending {
		t.Fatal("a pending status request stopped the timer or was duplicated")
	}
}

func TestWatchAndDiffOptionApplyKeepPollAndReloadLifecycle(t *testing.T) {
	for _, option := range []string{"context", "ignore whitespace"} {
		for _, enable := range []bool{true, false} {
			direction := "disable"
			if enable {
				direction = "enable"
			}
			t.Run(option+"/"+direction, func(t *testing.T) {
				m := testModel(120, 30)
				m.cfg.Watch = !enable
				m.files.SetFiles(nil, []git.FileStatus{{Path: "a.go", Letter: "M"}})
				cfg := m.cfg
				cfg.Watch = enable
				if option == "context" {
					cfg.Context++
				} else {
					cfg.IgnoreWhitespace = !cfg.IgnoreWhitespace
				}
				stale := statusPollMsg{gen: m.pollGen}
				generation := m.pollGen

				cmd := m.applyConfig(cfg)
				if m.pollGen != generation+1 {
					t.Fatalf("poll generation = %d, want %d", m.pollGen, generation+1)
				}
				if cmd == nil {
					t.Fatal("combined watcher and diff-option update dropped the reload")
				}

				reload := cmd
				if enable {
					raw := cmd()
					batch, ok := raw.(tea.BatchMsg)
					if !ok || len(batch) != 2 {
						t.Fatalf("combined update returned %T, want watcher and reload commands", raw)
					}
					reload = batch[1]
				}
				m.readOwner.shutdown()
				msg := reload()
				if batch, ok := msg.(tea.BatchMsg); ok {
					if len(batch) == 0 {
						t.Fatal("reload batch has no file read")
					}
					msg = batch[0]()
				}
				loaded, ok := msg.(fileLoadedMsg)
				if !ok || !errors.Is(loaded.err, context.Canceled) {
					t.Fatalf("reload returned %T with error %v, want canceled file read", msg, loaded.err)
				}

				next, staleCmd := m.update(stale)
				m = next.(model)
				if staleCmd != nil || m.statusPending {
					t.Fatal("stale poll restarted status work")
				}
			})
		}
	}
}

func TestWatchShutdownClosesUndeliveredWatcher(t *testing.T) {
	m := testModel(120, 30)
	cmd := m.startWatch([]string{t.TempDir()}, nil)
	if cmd == nil {
		t.Fatal("watcher construction was not scheduled")
	}
	msg, ok := cmd().(watchStartedMsg)
	if !ok || msg.err != nil {
		t.Skipf("no watcher on this platform: %v", msg.err)
	}
	if msg.closed {
		t.Fatal("a live watcher was rejected before shutdown")
	}

	m.shutdownWatch()
	requireWatcherClosed(t, msg.w)
}

func TestWatcherCreatedAfterShutdownIsClosed(t *testing.T) {
	m := testModel(120, 30)
	cmd := m.startWatch([]string{t.TempDir()}, nil)
	if cmd == nil {
		t.Fatal("watcher construction was not scheduled")
	}

	start := make(chan struct{})
	result := make(chan watchStartedMsg, 1)
	go func() {
		<-start
		msg, _ := cmd().(watchStartedMsg)
		result <- msg
	}()
	m.shutdownWatch()
	close(start)
	msg := <-result
	if msg.err != nil {
		t.Skipf("no watcher on this platform: %v", msg.err)
	}
	if msg.w == nil || !msg.closed {
		t.Fatal("late watcher was handed off after shutdown")
	}
	requireWatcherClosed(t, msg.w)
}

func requireWatcherClosed(t *testing.T, w *watch.Watcher) {
	t.Helper()
	if w == nil {
		t.Fatal("no watcher was returned")
	}
	timeout := time.After(2 * time.Second)
	for {
		select {
		case _, ok := <-w.Events():
			if !ok {
				return
			}
		case <-timeout:
			t.Fatal("watcher events are still open")
		}
	}
}
