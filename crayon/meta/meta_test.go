package meta

import (
	"reflect"
	"testing"

	"samouly.fun/twig/crayon"
)

func TestInspectGoLineLayersAndLookups(t *testing.T) {
	lang := crayon.Detect("main.go", "")
	in := NewInspector(lang)
	if in.Language() != lang {
		t.Fatalf("Language() = %v, want %v", in.Language(), lang)
	}
	line := `var s = "hi" // c`
	li := in.InspectLine(line)
	if li.Line != 0 {
		t.Fatalf("Line = %d, want 0", li.Line)
	}
	if len(li.Spans) == 0 {
		t.Fatal("expected spans")
	}
	if li.EmbedLanguage != "" {
		t.Fatalf("EmbedLanguage = %q, want empty", li.EmbedLanguage)
	}
	if len(li.Layers) == 0 {
		t.Fatal("expected layers")
	}
	if li.Layers[0].Start != 0 || int(li.Layers[len(li.Layers)-1].End) != len(line) {
		t.Fatalf("layers do not cover line: %+v", li.Layers)
	}
	for i := 1; i < len(li.Layers); i++ {
		if li.Layers[i-1].End != li.Layers[i].Start {
			t.Fatalf("layers not contiguous: %+v", li.Layers)
		}
	}
	for _, layer := range li.Layers {
		if layer.Embed || layer.Language != "go" {
			t.Fatalf("host layer metadata = %+v", layer)
		}
	}

	if sp, ok := li.TokenAt(1); !ok || sp.Class != crayon.Keyword {
		t.Fatalf("TokenAt(1) = %+v, %v", sp, ok)
	}
	if sp, ok := TokenAt(li.Spans, 8); !ok || sp.Class != crayon.String {
		t.Fatalf("TokenAt(8) = %+v, %v", sp, ok)
	}
	if sp, ok := li.TokenAt(13); !ok || sp.Class != crayon.Comment {
		t.Fatalf("TokenAt(13) = %+v, %v", sp, ok)
	}
	if _, ok := li.TokenAt(4); ok {
		t.Fatal("expected gap offset 4 to have no token")
	}
	if _, ok := li.TokenAt(-1); ok {
		t.Fatal("negative offset should not match")
	}
	if _, ok := li.TokenAt(len(line)); ok {
		t.Fatal("end offset should not match")
	}

	if layer, ok := li.LayerAt(8); !ok || layer.Kind != StringLayer {
		t.Fatalf("LayerAt(8) = %+v, %v", layer, ok)
	}
	if layer, ok := li.LayerAt(13); !ok || layer.Kind != CommentLayer {
		t.Fatalf("LayerAt(13) = %+v, %v", layer, ok)
	}
	if layer, ok := li.LayerAt(4); !ok || layer.Kind != CodeLayer {
		t.Fatalf("LayerAt(4) = %+v, %v", layer, ok)
	}
	if _, ok := LayerAt(nil, 0); ok {
		t.Fatal("empty layers should not match")
	}
	if _, ok := TokenAt(nil, 0); ok {
		t.Fatal("empty spans should not match")
	}
}

func TestInspectMultilineStateAndEmbed(t *testing.T) {
	c := Inspect(crayon.Detect("a.c", ""), "/* start\nbody\n*/\n")
	if len(c) != 3 {
		t.Fatalf("lines = %d, want 3", len(c))
	}
	if !c[0].State.Block || c[0].State.BlockDepth != 1 {
		t.Fatalf("line 0 state = %+v", c[0].State)
	}
	if !c[1].State.Block {
		t.Fatalf("line 1 state = %+v", c[1].State)
	}
	if c[2].State.Block || c[2].State.OpenDelimiters != 0 {
		t.Fatalf("line 2 state = %+v", c[2].State)
	}

	mdSrc := "# title\n```go\nvar x = 1 // hi\n```\n"
	lines := Inspect(crayon.Detect("notes.md", ""), mdSrc)
	if len(lines) != 4 {
		t.Fatalf("markdown lines = %d, want 4", len(lines))
	}
	if lines[0].EmbedLanguage != "" {
		t.Fatalf("heading embed = %q", lines[0].EmbedLanguage)
	}
	if lines[1].State.EmbedDepth != 1 {
		t.Fatalf("fence opener state = %+v", lines[1].State)
	}
	body := lines[2]
	if body.Line != 2 || body.EmbedLanguage != "go" {
		t.Fatalf("body line = %d embed = %q", body.Line, body.EmbedLanguage)
	}
	if len(body.Layers) == 0 {
		t.Fatal("body has no layers")
	}
	for _, layer := range body.Layers {
		if !layer.Embed || layer.Language != "go" {
			t.Fatalf("embed layer metadata = %+v", layer)
		}
	}
	if body.Layers[0].Kind != CodeLayer {
		t.Fatalf("first body layer = %+v", body.Layers[0])
	}
	foundComment := false
	for _, layer := range body.Layers {
		if layer.Kind == CommentLayer {
			foundComment = true
		}
	}
	if !foundComment {
		t.Fatalf("expected comment layer in embed line: %+v", body.Layers)
	}
}

func TestInspectorLifecycleAndNilSafety(t *testing.T) {
	if got := Inspect(nil, ""); got != nil {
		t.Fatalf("empty inspect = %+v", got)
	}
	if got := Inspect(crayon.Detect("a.go", ""), ""); got != nil {
		t.Fatalf("empty source inspect = %+v", got)
	}

	nilIn := (*Inspector)(nil)
	_ = nilIn.Language()
	nilIn.Reset()
	_ = nilIn.State()
	if got := nilIn.InspectLine("x"); !reflect.DeepEqual(got, LineInfo{}) {
		t.Fatalf("nil InspectLine = %+v", got)
	}
	if got := nilIn.Inspect("x"); got != nil {
		t.Fatalf("nil Inspect = %+v", got)
	}

	noLang := NewInspector(nil)
	li := noLang.InspectLine("anything")
	if li.Line != 0 || li.Spans != nil || li.Layers != nil || li.EmbedLanguage != "" {
		t.Fatalf("nil-lang line = %+v", li)
	}
	if st := noLang.State(); !reflect.DeepEqual(st, crayon.StateInfo{}) {
		t.Fatalf("nil-lang state = %+v", st)
	}

	in := NewInspector(crayon.Detect("a.go", ""))
	in.InspectLine("package p")
	in.InspectLine("func f() {}")
	if got := in.State(); got.Block || got.EmbedDepth != 0 {
		t.Fatalf("unexpected state before reset: %+v", got)
	}
	in.Reset()
	if li := in.InspectLine("package q"); li.Line != 0 {
		t.Fatalf("line after reset = %d, want 0", li.Line)
	}
}
