package diff

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestGenerateContextMatchesGenerate(t *testing.T) {
	for _, tt := range []struct {
		kind    ChangeKind
		oldText string
		newText string
	}{
		{kind: Modified, oldText: "one\ntwo\nthree\n", newText: "one\nchanged\nthree\n"},
		{kind: Added, oldText: "", newText: "one\ntwo\n"},
		{kind: Modified, oldText: "one\ntwo\n", newText: "one\ntwo\nthree\n"},
		{kind: Modified, oldText: "before\x00after", newText: "changed"},
	} {
		legacy := Generate("file", tt.kind, tt.oldText, tt.newText, GenerateOptions{Context: 3})
		contextual, err := GenerateContext(context.Background(), "file", tt.kind, tt.oldText, tt.newText, GenerateOptions{Context: 3})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(legacy, contextual) {
			t.Fatalf("context diff differs for %+v: %+v versus %+v", tt, legacy, contextual)
		}
	}
}

func TestGenerateContextCancelsAtCheckpoint(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan struct{})
	resume := make(chan struct{})
	var once sync.Once
	hook := func() {
		once.Do(func() {
			close(entered)
			<-resume
		})
	}
	type result struct {
		file *File
		err  error
	}
	finished := make(chan result, 1)
	go func() {
		file, err := generateContext(
			ctx,
			"file",
			Modified,
			"one\ntwo\nthree\n",
			"one\nchanged\nthree\n",
			GenerateOptions{Context: 3},
			pageRows,
			hook,
		)
		finished <- result{file: file, err: err}
	}()
	<-entered
	cancel()
	close(resume)

	select {
	case got := <-finished:
		if !errors.Is(got.err, context.Canceled) {
			t.Fatalf("generation error = %v, want context cancellation", got.err)
		}
		if got.file != nil {
			t.Fatalf("canceled generation returned a partial file: %+v", got.file)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("generation did not stop after cancellation")
	}
}
