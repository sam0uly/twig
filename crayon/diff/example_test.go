package diff_test

import (
	"fmt"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/diff"
)

func Example() {
	lang := crayon.Detect("main.go", "")
	b := diff.NewBuilder(lang)
	b.Context("package main", 1, 1)
	b.Old("func old() {}", 2)
	b.New("func next() {}", 2)

	idx := b.Build()
	const oldLine = "func old() {}"
	const newLine = "func next() {}"
	for _, tok := range idx.Old(2) {
		if tok.Class() == crayon.Function {
			fmt.Println("old fn:", oldLine[tok.Start():tok.End()])
		}
	}
	for _, tok := range idx.New(2) {
		if tok.Class() == crayon.Function {
			fmt.Println("new fn:", newLine[tok.Start():tok.End()])
		}
	}
	// Output:
	// old fn: old
	// new fn: next
}

func ExampleBuilder() {
	lang := crayon.Lookup("go")
	b := diff.NewBuilder(lang)
	b.Context("package demo", 1, 1)
	b.Old("/* removed closer missing", 2)
	b.New("x := 1", 2)
	b.Context("return x", 3, 3)

	idx := b.Build()
	for _, tok := range idx.Old(3) {
		fmt.Printf("old: %s\n", tok.Class())
	}
	for _, tok := range idx.New(3) {
		if tok.Class() == crayon.Keyword {
			fmt.Printf("new: %s\n", tok.Class())
		}
	}
	// Output:
	// old: Comment
	// new: Keyword
}

func ExampleBuilder_SkipContext() {
	b := diff.NewBuilder(crayon.Lookup("go"))
	b.SkipContext("/* shared opener")
	b.SkipOld("old stays in comment")
	b.SkipNew("new closes comment */")
	b.Context("return 1", 10, 10)

	idx := b.Build()
	fmt.Println("old:", idx.Old(10)[0].Class())
	fmt.Println("new:", idx.New(10)[0].Class())
	// Output:
	// old: Comment
	// new: Keyword
}

func ExampleBuilder_Cursors() {
	lang := crayon.Lookup("go")
	b := diff.NewBuilder(lang)
	b.Old("/* open on old", 1)
	b.New("x := 1", 1)

	oldCur, newCur := b.Cursors()
	resumed := diff.NewBuilderCap(lang, 4)
	resumed.SetCursors(oldCur, newCur)
	resumed.Context("return 0", 2, 2)

	idx := resumed.Build()
	fmt.Printf("old=%s new=%s\n", idx.Old(2)[0].Class(), idx.New(2)[0].Class())
	// Output:
	// old=Comment new=Keyword
}

func ExampleBuilder_ResetOld() {
	b := diff.NewBuilder(crayon.Lookup("go"))
	b.Context("/* both open", 1, 1)
	b.ResetOld()
	b.Context("return 1", 2, 2)

	idx := b.Build()
	fmt.Printf("old=%s new=%s\n", idx.Old(2)[0].Class(), idx.New(2)[0].Class())
	// Output:
	// old=Keyword new=Comment
}

func ExampleBuilder_SeedMidFile() {
	b := diff.NewBuilder(crayon.Detect("page.php", ""))
	b.SeedMidFile("<?php", "<?php echo 1; ?>", 50, 50)
	b.Context("echo $name", 50, 50)

	idx := b.Build()
	fmt.Printf("old=%s new_tokens=%d\n", idx.Old(50)[0].Class(), len(idx.New(50)))
	// Output:
	// old=Keyword new_tokens=0
}

func ExampleBuilder_SetMaxLineBytes() {
	b := diff.NewBuilder(crayon.Lookup("go"))
	b.SetMaxLineBytes(12)
	b.Context("x := 1 /* longer than limit", 1, 1)
	b.Context("*/ return 1", 2, 2)

	idx := b.Build()
	fmt.Printf("line1=%d line2_last=%s\n", len(idx.New(1)), idx.New(2)[len(idx.New(2))-1].Class())
	// Output:
	// line1=0 line2_last=Number
}

func ExampleBuilder_Context_embedded() {
	b := diff.NewBuilder(crayon.Detect("app.html", ""))
	b.Context("<script>", 1, 1)
	b.Old("const a = 1", 2)
	b.New("const b = 2", 2)

	idx := b.Build()
	fmt.Printf("old=%s new=%s\n", idx.Old(2)[0].Class(), idx.New(2)[0].Class())
	// Output:
	// old=Keyword new=Keyword
}
