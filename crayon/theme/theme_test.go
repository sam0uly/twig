package theme_test

import (
	"image/color"
	"slices"
	"testing"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/theme"
)

func TestColorAndHex(t *testing.T) {
	c, ok := theme.Hex(" #aBc ")
	if !ok || !c.Set || c.R != 0xaa || c.G != 0xbb || c.B != 0xcc {
		t.Fatalf("Hex(3-digit) = (%+v, %v)", c, ok)
	}
	if c.Hex() != "#aabbcc" || c.String() != "#aabbcc" {
		t.Fatalf("Hex/String = %q / %q, want #aabbcc", c.Hex(), c.String())
	}

	c6, ok := theme.Hex("123456")
	if !ok || c6 != theme.RGB(0x12, 0x34, 0x56) {
		t.Fatalf("Hex(6-digit) = (%+v, %v)", c6, ok)
	}

	for _, bad := range []string{"", "#", "#12", "#1234", "#gggggg", "#1234567"} {
		if got, ok := theme.Hex(bad); ok || got != (theme.Color{}) {
			t.Fatalf("Hex(%q) = (%+v, %v), want invalid", bad, got, ok)
		}
	}

	var iface color.Color = c6
	r, g, b, a := iface.RGBA()
	if r != 0x1212 || g != 0x3434 || b != 0x5656 || a != 0xffff {
		t.Fatalf("Color.RGBA() = (%#x, %#x, %#x, %#x)", r, g, b, a)
	}

	var zero theme.Color
	zr, zg, zb, za := zero.RGBA()
	if zr != 0 || zg != 0 || zb != 0 || za != 0 || zero.Hex() != "" {
		t.Fatalf("zero Color = (%d,%d,%d,%d,%q)", zr, zg, zb, za, zero.Hex())
	}
}

func TestBuiltInThemesAndLookup(t *testing.T) {
	all := theme.All()
	if len(all) != 15 {
		t.Fatalf("len(All()) = %d, want 15", len(all))
	}
	if theme.Default != theme.CharmTonePanther {
		t.Fatalf("Default = %v, want CharmTonePanther", theme.Default)
	}
	prev := ""
	for _, th := range all {
		if th.Name() == "" || th.String() != th.Name() {
			t.Fatalf("invalid theme name: %q / %q", th.Name(), th.String())
		}
		if th.Name() < prev {
			t.Fatalf("All() not sorted: %q after %q", th.Name(), prev)
		}
		prev = th.Name()

		if !th.Background().Set || !th.Foreground().Set {
			t.Fatalf("%s missing base foreground/background", th.Name())
		}
		if !th.Style(crayon.Plain).IsZero() {
			t.Fatalf("%s unexpectedly styled Plain", th.Name())
		}
		for cls := crayon.Keyword; cls < crayon.ClassCount; cls++ {
			if th.Style(cls).IsZero() {
				t.Fatalf("%s has empty style for %s", th.Name(), cls)
			}
		}
		if !th.Style(crayon.ClassCount).IsZero() {
			t.Fatalf("%s out-of-range style not zero", th.Name())
		}
	}

	// Mutating All() result must not affect subsequent calls.
	all[0] = nil
	if slices.Contains(theme.All(), nil) {
		t.Fatal("mutating All() affected subsequent call")
	}

	cases := map[string]*theme.Theme{
		"charmtone-panther":      theme.CharmTonePanther,
		"charmtone":              theme.CharmTonePanther,
		"panther":                theme.CharmTonePanther,
		"charmtone-tigra-blanca": theme.CharmToneTigraBlanca,
		"tigra-blanca":           theme.CharmToneTigraBlanca,
		"github-dark":            theme.GitHubDark,
		" DARK ":                 theme.GitHubDark,
		"light":                  theme.GitHubLight,
		"github":                 theme.GitHubDark,
		"catppuccin":             theme.CatppuccinMocha,
		"catppuccin-latte":       theme.CatppuccinLatte,
		"gruvbox":                theme.GruvboxDark,
		"gruvbox-light":          theme.GruvboxLight,
		"rose-pine":              theme.RosePine,
		"rosepine":               theme.RosePine,
		"rose-pine-dawn":         theme.RosePineDawn,
		"one-dark":               theme.OneDark,
		"onedark":                theme.OneDark,
		"tokyonight":             theme.TokyoNight,
		"Dracula":                theme.Dracula,
		"NORD":                   theme.Nord,
		"monokai":                theme.Monokai,
	}
	for query, want := range cases {
		if got := theme.Lookup(query); got != want {
			t.Fatalf("Lookup(%q) = %v, want %v", query, got, want)
		}
	}
	if theme.Lookup("") != nil || theme.Lookup("unknown") != nil {
		t.Fatal("Lookup returned theme for unknown input")
	}
}

func TestNilThemeSafety(t *testing.T) {
	var nilTheme *theme.Theme
	if nilTheme.Name() != "" || nilTheme.String() != "" ||
		nilTheme.Background().Set || nilTheme.Foreground().Set ||
		!nilTheme.Style(crayon.Keyword).IsZero() {
		t.Fatal("nil *Theme method returned non-zero value")
	}

	custom := theme.New(theme.Spec{
		Name:   "custom",
		Styles: [crayon.ClassCount]theme.Style{crayon.Keyword: {Foreground: theme.RGB(1, 2, 3), Bold: true}},
	})
	if st := custom.Style(crayon.Keyword); !st.Bold || st.Foreground != theme.RGB(1, 2, 3) {
		t.Fatalf("custom style = %+v", st)
	}
}
