package crayon

import "testing"

func TestPhase4JavaParity(t *testing.T) {
	lines := []string{
		`import java.util.List;`,
		`import java.util.Optional;`,
		`import java.util.List; var x = new com.example.Foo(); int var = 1; list.forEach(obj::method);`,
		`java.util.List x = null;`,
		`package com.example.foo;`,
		`var x = new com.example.Foo();`,
		`int var = 1;`,
		`list.forEach(obj::method);`,
		`obj.method(other.field);`,
		`public LruCache(List<String> slots) {`,
		`public final class LruCache {`,
		`private final List<String> slots;`,
		`@interface result {}`,
		`@Override public String toString() {`,
		`record Point(int x);`,
		`var r = obj.record;`,
		`return slots.stream().filter(key::equals).findFirst();`,
		`new ArrayList<String>().add("x");`,
		`sealed interface Shape permits Circle, Square {}`,
		`yield x + 1;`,
		`int yield = 2;`,
		`this.slots = slots;`,
		`List<List<String>> nested = new ArrayList<>();`,
		`com.example.Foo.bar();`,
		`if (x instanceof Foo f) {`,
		`throw new IllegalStateException("bad");`,
		`static final long MASK = 0xff_ffL << 1;`,
		`Map<String, List<Integer>> m = new HashMap<>();`,
		`try (var in = open()) {`,
		`public static <T> T identity(T value) {`,
		`} else if (a == null) {`,
	}
	checkFastPathParity(t, javaLang, "phase4-extra", lines)
}

func TestPhase4CParityExtra(t *testing.T) {
	lines := []string{
		`typedef struct { unsigned head; int slots[4]; } ring_t;`,
		`class Vec { int x; double y; };`,
		`struct Point { int x; int y; } p;`,
		`int main() { int local = 1; return local; }`,
		`if (next(head) == r->tail) {`,
		`r->slots[head] = value;`,
		`unsigned head = __atomic_load_n(&r->head, __ATOMIC_RELAXED);`,
		`#include <stdio.h>`,
		`#define CAPACITY 256`,
		`#define MASK (CAPACITY - 1)`,
		`printf("pushed %d values\n", CAPACITY - 1);`,
		`int x = s.field;`,
		`struct S { int a; char b; } s = {0};`,
		`static inline unsigned next(unsigned i) {`,
		`foo::bar();`,
	}
	checkFastPathParity(t, cLang, "phase4-c-extra", lines)
	checkFastPathParity(t, cppLang, "phase4-cpp-extra", lines)
}
