package crayon

import "testing"

// TestFastPathOptParity checks that the optimized Java text-block, doc-block,
// and C/C++ classification paths match the generic scanner span-for-span and
// state-for-state.
func TestFastPathOptParity(t *testing.T) {
	cases := []struct {
		name  string
		lang  *Language
		lines []string
	}{
		{
			name: "java text blocks",
			lang: javaLang,
			lines: []string{
				`static String describe() {`,
				`    return """`,
				`           {`,
				`             "kind": "lru",`,
				`             "capacity": %d`,
				`           }`,
				`           """.formatted(0b10000);`,
				`}`,
			},
		},
		{
			name: "java text block escapes and printf",
			lang: javaLang,
			lines: []string{
				`String s = """hello %s \n world""";`,
				`String t = """a "quoted" line""";`,
				`String u = """abc"""";`,
				`String v = """abc""""";`,
				`String w = """%d %-5s %%""";`,
				`String x = """open`,
				`body %d line`,
				`and \\n text""";`,
			},
		},
		{
			name: "java doc blocks",
			lang: javaLang,
			lines: []string{
				`/** Simple doc block. */`,
				`/** @param x the value */`,
				`/** Multi-line`,
				` * doc @return result`,
				` */`,
				`int value = 1;`,
			},
		},
		{
			name: "java member and type classification",
			lang: javaLang,
			lines: []string{
				`import java.util.List;`,
				`public final class LruCache implements Runnable {`,
				`    private final List<String> slots;`,
				`    public Optional<String> get(String key) {`,
				`        return slots.stream().filter(key::equals).findFirst();`,
				`    }`,
				`    static final long MASK = 0xff_ffL << 1;`,
				`    void call () { obj.member = value; }`,
				`}`,
			},
		},
		{
			name: "java single letter and record names",
			lang: javaLang,
			lines: []string{
				`public static <T> T identity(T value) {`,
				`@interface result {}`,
				`record point(int x);`,
				`class lowercaseName {}`,
			},
		},
		{
			name: "c single letter names",
			lang: cLang,
			lines: []string{
				`T x = 0;`,
				`int f(T y) { return y; }`,
			},
		},
		{
			name: "c fields and members",
			lang: cLang,
			lines: []string{
				`typedef struct {`,
				`    unsigned head;`,
				`    int slots[4];`,
				`} ring_t;`,
				`struct Point { int x; int y; };`,
				`struct One { int only; };`,
				`union U { int i; float f; };`,
				`static inline unsigned next(unsigned i) { return (i + 1) & MASK; }`,
				`int main(void) {`,
				`    ring_t ring = {0};`,
				`    r->head = ring.slots[0];`,
				`    free (ptr);`,
				`    #define FOO(x) ((x) + 1)`,
				`    return ring.head;`,
				`}`,
			},
		},
		{
			name: "cpp templates and raw strings",
			lang: cppLang,
			lines: []string{
				`namespace twig {`,
				`template <typename T, std::size_t N>`,
				`class Ring {`,
				`public:`,
				`    void push(const T& value) { slots_[(head_++) % N] = value; }`,
				`    std::optional<T> back() const { return slots_[0]; }`,
				`private:`,
				`    std::array<T, N> slots_{};`,
				`    std::size_t head_ = 0;`,
				`};`,
				`const auto raw = R"json({"ok": true, "n": 3})json";`,
				`const auto s = R"("quoted")";`,
				`int main() { twig::Ring<std::string, 16> ring; ring.push("hello"); return 0; }`,
				`}`,
			},
		},
		{
			name: "cuda fields and templates",
			lang: cudaLang,
			lines: []string{
				`struct Vec { float x; float y; };`,
				`__global__ void kernel(float2* p) { p->x = 1.0f; }`,
				`template <typename T> __device__ T f(T x) { return x; }`,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkFastPathParity(t, tc.lang, tc.name, tc.lines)
		})
	}
}

// TestFastPathOptZeroAllocs verifies the Java text-block, doc-block, and
// C/C++ fast paths stay allocation-free when reusing a span buffer.
func TestFastPathOptZeroAllocs(t *testing.T) {
	cases := []struct {
		name  string
		lang  *Language
		lines []string
	}{
		{
			name: "java text block",
			lang: javaLang,
			lines: []string{
				`static String describe() {`,
				`    return """`,
				`           { "capacity": %d }`,
				`           """.formatted(0b10000);`,
				`}`,
			},
		},
		{
			name:  "java doc block",
			lang:  javaLang,
			lines: []string{`/** Doc block. */`, `int x = 1;`},
		},
		{
			name: "c struct and members",
			lang: cLang,
			lines: []string{
				`typedef struct { unsigned head; int slots[4]; } ring_t;`,
				`int f(ring_t *r) { r->head = 0; return r->slots[0]; }`,
			},
		},
		{
			name:  "cpp raw string",
			lang:  cppLang,
			lines: []string{`const auto raw = R"json({"ok": true})json";`},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := NewScanner(tc.lang)
			buf := make([]Span, 0, 64)
			for _, line := range tc.lines {
				buf = s.ScanLine(buf[:0], line)
			}
			if n := testing.AllocsPerRun(50, func() {
				for _, line := range tc.lines {
					buf = s.ScanLine(buf[:0], line)
				}
			}); n != 0 {
				t.Fatalf("%v allocs, want 0", n)
			}
		})
	}
}

// TestPreparedFastProfile checks that the cached fast-scan profile agrees with
// the language flags it derives from.
func TestPreparedFastProfile(t *testing.T) {
	for _, l := range preparedLangList {
		p := l.prepared()
		cWide := p.has(pfCWideStr)
		wantLocal := (!p.has(pfPlainHooks) && p.has(pfHints) && p.lookupPost != postPromQL &&
			(p.fbHook == fbNone || p.fbHook == fbRust)) || cWide
		if got := p.scanProf&spLocalClass != 0; got != wantLocal {
			t.Fatalf("%s: spLocalClass = %v, want %v", l.name, got, wantLocal)
		}
		if got, want := p.scanProf&spVerilog != 0, l == verilogLang; got != want {
			t.Fatalf("%s: spVerilog = %v, want %v", l.name, got, want)
		}
		if got, want := p.scanProf&spCppLike != 0, l == cppLang || l == cudaLang; got != want {
			t.Fatalf("%s: spCppLike = %v, want %v", l.name, got, want)
		}
		if got, want := p.strMask, func() uint8 {
			m := smDbl | smBackslash
			if l.literals&litPrintf != 0 {
				m |= smPercent
			}
			if l.literals&litBraceFmt != 0 {
				m |= smBrace
			}
			return m
		}(); got != want {
			t.Fatalf("%s: strMask = %d, want %d", l.name, got, want)
		}
	}
}
