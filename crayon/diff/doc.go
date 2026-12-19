// Package diff implements two-sided line-incremental syntax indexing built on
// [samouly.fun/twig/crayon].
//
// A [Builder] feeds unchanged lines through [Builder.Context] and edited lines
// through [Builder.Old] and [Builder.New], maintaining independent scanner state
// on each side while sharing a single scan and packed slab storage whenever
// both sides agree.
//
//	b := diff.NewBuilder(crayon.Detect("main.go", ""))
//	b.Context("package main", 1, 1)
//	b.Old("func old() {}", 2)
//	b.New("func next() {}", 2)
//	idx := b.Build()
//
// [Builder] instances maintain mutable scanning state and must not be used
// concurrently. Once constructed via [Builder.Build], an [Index] is immutable
// and safe for concurrent read access across goroutines.
package diff
