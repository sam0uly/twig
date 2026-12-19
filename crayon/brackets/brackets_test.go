package brackets

import (
	"testing"

	"samouly.fun/twig/crayon"
)

func TestMatchedNestedAndRainbow(t *testing.T) {
	lang := crayon.Detect("main.go", "")
	src := "func f() {\n\txs := []int{1}\n\t_ = (xs)\n}"
	res := Analyze(lang, src)
	if len(res.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", res.Diagnostics)
	}
	if res.Depth != 0 || res.MaxDepth != 2 {
		t.Fatalf("depth = %d, max = %d, want 0 and 2", res.Depth, res.MaxDepth)
	}
	if len(res.Pairs) != 5 {
		t.Fatalf("pairs = %d, want 5: %+v", len(res.Pairs), res.Pairs)
	}
	for _, p := range res.Pairs {
		if p.Open.Line < 0 || p.Close.Line < p.Open.Line {
			t.Fatalf("bad pair positions: %+v", p)
		}
		if p.Rainbow < 0 || p.Rainbow > 5 {
			t.Fatalf("bad rainbow: %+v", p)
		}
	}
}

func TestIgnoresStringsAndComments(t *testing.T) {
	lang := crayon.Detect("main.go", "")
	src := "s := \"( [ {\"\n// ) ] }\nvar _ = `([{`\n"
	res := Analyze(lang, src)
	if len(res.Pairs) != 0 || len(res.Diagnostics) != 0 {
		t.Fatalf("brackets inside string/comment counted: %+v %+v", res.Pairs, res.Diagnostics)
	}
}

func TestUnmatchedAndMismatch(t *testing.T) {
	lang := crayon.Detect("main.go", "")
	res := Analyze(lang, "([)]")
	if len(res.Pairs) != 1 || res.Pairs[0].Kind != Paren {
		t.Fatalf("pairs = %+v, want one paren pair", res.Pairs)
	}
	if len(res.Diagnostics) != 2 {
		t.Fatalf("diagnostics = %+v, want unmatched open [ and close ]", res.Diagnostics)
	}
}

func TestJSONNeutralPunctuationStillMatches(t *testing.T) {
	lang := crayon.Detect("data.json", "")
	res := Analyze(lang, `{"a":[1,2]}`)
	if len(res.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", res.Diagnostics)
	}
	if len(res.Pairs) != 2 || res.MaxDepth != 2 {
		t.Fatalf("pairs=%d maxdepth=%d, want 2 and 2", len(res.Pairs), res.MaxDepth)
	}
}

func TestCRLFAndEmpty(t *testing.T) {
	lang := crayon.Detect("main.go", "")
	res := Analyze(lang, "f(\r\n\tx,\r\n)")
	if len(res.Pairs) != 1 || len(res.Diagnostics) != 0 {
		t.Fatalf("CRLF result: %+v", res)
	}
	if got := Analyze(lang, ""); len(got.Pairs) != 0 || len(got.Diagnostics) != 0 {
		t.Fatalf("empty result: %+v", got)
	}
	if got := Analyze(nil, "()"); len(got.Pairs) != 0 {
		t.Fatalf("nil language result: %+v", got)
	}
}
