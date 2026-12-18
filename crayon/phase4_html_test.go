package crayon

import (
	"slices"
	"testing"
)

func TestPhase4HTMLGenericParity(t *testing.T) {
	lines := []string{
		`<div class="wrap" id="main">`,
		`<p>a "quoted" word, and a <!-- inline --> comment</p>`,
		`<script>alert(1)</script>`,
		`<style>body { color: red; }</style>`,
		`<div title="<script>">x</div>`,
		`<!-- <script> -->`,
		`<scripted>hi</scripted>`,
		`<SCRIPT src="x.js">`,
		`</script>`,
		`<script`,
		`  setup`,
		`  lang="ts"`,
		`>`,
		`const x = 1`,
		`</script>`,
		`<a href="{{ url }}">link</a>`,
		`<p>text &amp; more < 1</p>`,
		`<![CDATA[ raw <script> ]]>`,
		`<div class=unquoted data-x=1>`,
		`<input disabled>`,
		`<!DOCTYPE html>`,
		`<?xml version="1.0"?>`,
		`<div class="{{ a }}">`,
		`<p>a < b and c > d</p>`,
		`<br/>`,
	}
	hot := NewScanner(htmlLang)
	gen := NewScanner(htmlLang)
	var buf, gbuf []Span
	for i, line := range lines {
		buf = hot.ScanLine(buf[:0], line)
		var gd []Span
		gd, gen.st = gen.scan(gd, line, gen.st, &gen.in, &gen.hd, &gen.seenHost)
		if gen.st != 0 {
			gen.updateDegraded(&gen.degraded, gen.st, &gen.in, gen.hd)
		}
		if !slices.Equal(buf, gd) {
			t.Fatalf("line %d %q:\n fast=%v\n gen =%v", i+1, line, buf, gd)
		}
		_ = gbuf
	}
}
