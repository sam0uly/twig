package git

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"samouly.fun/twig/internal/diff"
)

// TestWorkCacheBoundedByBytes checks that one oversized file cannot stay
// resident: the limit is on bytes, not on entries, because that is what the
// process actually runs out of.
func TestWorkCacheBoundedByBytes(t *testing.T) {
	const limit = 1024
	c := newWorkCache(limit)

	c.put("big", workEntry{data: strings.Repeat("x", limit+1)})
	if _, ok := c.get("big"); ok {
		t.Fatal("an entry larger than the limit must not be cached")
	}
	if c.bytes != 0 {
		t.Fatalf("bytes = %d, want 0", c.bytes)
	}

	for i := 0; i < 8; i++ {
		name := string(rune('a' + i))
		c.put(name, workEntry{data: strings.Repeat(name, 256)})
	}
	if c.bytes > limit {
		t.Fatalf("bytes = %d, over the %d limit", c.bytes, limit)
	}
	if _, ok := c.get("a"); ok {
		t.Fatal("the oldest entry should have been evicted")
	}
	if _, ok := c.get("h"); !ok {
		t.Fatal("the newest entry should still be cached")
	}
}

// TestWorkCacheReplacesEntry checks that updating a path does not double count
// its bytes nor queue it twice.
func TestWorkCacheReplacesEntry(t *testing.T) {
	c := newWorkCache(1024)
	c.put("a", workEntry{data: strings.Repeat("x", 512)})
	c.put("a", workEntry{data: strings.Repeat("y", 128)})
	if c.bytes != 128 {
		t.Fatalf("bytes = %d, want 128", c.bytes)
	}
	if len(c.order) != 1 {
		t.Fatalf("order = %v, want one entry", c.order)
	}
}

func TestWorkCacheReset(t *testing.T) {
	c := newWorkCache(1024)
	c.put("a", workEntry{data: "abc"})
	c.reset()
	if c.bytes != 0 || len(c.order) != 0 || len(c.m) != 0 {
		t.Fatalf("reset left state behind: %+v", c)
	}
}

// TestDiffCacheBoundedByBytes checks that generated diffs are evicted by size:
// a repository of big files must not keep every diff that was ever opened.
func TestDiffCacheBoundedByBytes(t *testing.T) {
	const limit = 10_000
	c := newDiffCache(limit)

	// Each file estimates at 100 rows * 40 bytes.
	newFile := func(path string) *diff.File {
		return &diff.File{NewPath: path, Lines: make([]diff.Line, 100)}
	}

	c.put("a", newFile("a.go"))
	c.put("b", newFile("b.go"))
	if c.bytes != 8000 {
		t.Fatalf("bytes = %d, want 8000", c.bytes)
	}

	c.put("c", newFile("c.go"))
	if _, ok := c.get("a"); ok {
		t.Fatal("the oldest diff should have been evicted")
	}
	if _, ok := c.get("c"); !ok {
		t.Fatal("the newest diff should be cached")
	}
	if c.bytes > limit {
		t.Fatalf("bytes = %d, over the %d limit", c.bytes, limit)
	}
}

// TestDiffCacheDropsOversized checks that one diff bigger than the whole budget
// is not kept: the viewer holds the file it is showing anyway, and caching it
// would pin the memory a second time.
func TestDiffCacheDropsOversized(t *testing.T) {
	c := newDiffCache(1000)
	c.put("huge", &diff.File{Lines: make([]diff.Line, 1000)})
	if _, ok := c.get("huge"); ok {
		t.Fatal("an oversized diff must not be cached")
	}
	if c.bytes != 0 {
		t.Fatalf("bytes = %d, want 0", c.bytes)
	}
}

// TestDiffCacheKeepsExistingEntry checks that re-putting a key does not charge
// its bytes twice.
func TestDiffCacheKeepsExistingEntry(t *testing.T) {
	c := newDiffCache(10_000)
	c.put("a", &diff.File{Lines: make([]diff.Line, 10)})
	c.put("a", &diff.File{Lines: make([]diff.Line, 10)})
	if c.bytes != 400 {
		t.Fatalf("bytes = %d, want 400", c.bytes)
	}
	if len(c.order) != 1 {
		t.Fatalf("order = %v, want one entry", c.order)
	}
}

func TestAttributeCacheEvictsOldestUniquePaths(t *testing.T) {
	rc := &repoContext{}
	for i := 0; i < 2*maxAttributeEntries; i++ {
		rc.putAttributes(fmt.Sprintf("file-%d", i), attributes{})
	}
	if len(rc.attrs) != maxAttributeEntries || len(rc.attrOrder) != maxAttributeEntries {
		t.Fatalf("cache sizes = %d map and %d order, want %d", len(rc.attrs), len(rc.attrOrder), maxAttributeEntries)
	}
	if _, ok := rc.attrs["file-0"]; ok {
		t.Fatal("oldest path was not evicted")
	}
	newest := fmt.Sprintf("file-%d", 2*maxAttributeEntries-1)
	if _, ok := rc.attrs[newest]; !ok {
		t.Fatal("newest path is not cached")
	}
	for _, path := range rc.attrOrder {
		if _, ok := rc.attrs[path]; !ok {
			t.Fatalf("eviction order contains missing path %q", path)
		}
	}

	rc.putAttributes(newest, attributes{Filtered: true})
	if len(rc.attrs) != maxAttributeEntries || len(rc.attrOrder) != maxAttributeEntries {
		t.Fatal("replacing a path grew the cache")
	}
	occurrences := 0
	for _, path := range rc.attrOrder {
		if path == newest {
			occurrences++
		}
	}
	if occurrences != 1 {
		t.Fatalf("newest path occurs %d times in eviction order, want 1", occurrences)
	}
	if !rc.attrs[newest].Filtered {
		t.Fatal("replacement did not update cached attributes")
	}
}

func TestInvalidateClearsAttributeCache(t *testing.T) {
	rc := &repoContext{
		work:        newWorkCache(1024),
		attrs:       map[string]attributes{"file": {Text: true}},
		attrOrder:   []string{"file"},
		autocrlf:    "true",
		autocrlfSet: true,
	}
	rc.snapshot.Store(&snapshot{})
	rc.snapStamp = "state"
	rc.work.put("file", workEntry{data: "text"})

	rc.invalidate()

	if len(rc.attrs) != 0 || len(rc.attrOrder) != 0 {
		t.Fatalf("attribute cache survived invalidation: %v / %v", rc.attrs, rc.attrOrder)
	}
	if rc.autocrlf != "" || rc.autocrlfSet {
		t.Fatalf("autocrlf state survived invalidation: %q / %t", rc.autocrlf, rc.autocrlfSet)
	}
	if rc.snapshot.Load() != nil || rc.snapStamp != "" {
		t.Fatal("snapshot state survived invalidation")
	}
	if len(rc.work.m) != 0 || len(rc.work.order) != 0 {
		t.Fatal("worktree cache survived invalidation")
	}
}

func TestAttributeReadCannotRepublishAcrossInvalidate(t *testing.T) {
	oldConfigStarted := make(chan struct{})
	finishOldConfig := make(chan struct{})
	var configCalls atomic.Int32
	rc := &repoContext{work: newWorkCache(1024)}
	rc.gitRead = func(_ context.Context, args ...string) (string, error) {
		switch args[0] {
		case "check-attr":
			return "", nil
		case "config":
			if configCalls.Add(1) == 1 {
				close(oldConfigStarted)
				<-finishOldConfig
				return "true\n", nil
			}
			return "false\n", nil
		default:
			return "", fmt.Errorf("unexpected command %v", args)
		}
	}
	type result struct {
		attrs attributes
		err   error
	}
	oldResult := make(chan result, 1)
	go func() {
		a, err := rc.attributesFor("file")
		oldResult <- result{attrs: a, err: err}
	}()
	<-oldConfigStarted

	rc.invalidate()
	fresh, err := rc.attributesFor("file")
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Text {
		t.Fatal("fresh attributes used the old autocrlf setting")
	}
	close(finishOldConfig)
	old := <-oldResult
	if old.err != nil {
		t.Fatal(old.err)
	}
	if !old.attrs.Text {
		t.Fatal("old read did not finish with its own answer")
	}

	cached, err := rc.attributesFor("file")
	if err != nil {
		t.Fatal(err)
	}
	if cached.Text {
		t.Fatal("old read poisoned the fresh cached attributes")
	}
	if got := configCalls.Load(); got != 2 {
		t.Fatalf("config reads = %d, want 2", got)
	}
	rc.attrsMu.Lock()
	defer rc.attrsMu.Unlock()
	if !rc.autocrlfSet || rc.autocrlf != "false" {
		t.Fatalf("cached autocrlf = %q / %t, want false / true", rc.autocrlf, rc.autocrlfSet)
	}
}
