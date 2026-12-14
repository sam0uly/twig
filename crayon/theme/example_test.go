package theme_test

import (
	"fmt"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/theme"
)

func Example() {
	th := theme.Lookup("tokyo-night")
	kw := th.Style(crayon.Keyword)
	cmt := th.Style(crayon.Comment)
	fmt.Printf("theme=%s bg=%s kw=%s cmt=%s italic=%v\n",
		th.Name(), th.Background(), kw.Foreground, cmt.Foreground, cmt.Italic)
	// Output:
	// theme=tokyo-night bg=#1a1b26 kw=#9d7cd8 cmt=#565f89 italic=true
}

func ExampleLookup() {
	fmt.Println(theme.Lookup("charmtone").Name())
	fmt.Println(theme.Lookup("dark").Name())
	fmt.Println(theme.Lookup("light").Name())
	fmt.Println(theme.Lookup("gruvbox").Name())
	// Output:
	// charmtone-panther
	// github-dark
	// github-light
	// gruvbox-dark
}

func ExampleAll() {
	for _, th := range theme.All() {
		fmt.Printf("%s (%s)\n", th.Name(), th.Background())
	}
	// Output:
	// catppuccin-latte (#eff1f5)
	// catppuccin-mocha (#1e1e2e)
	// charmtone-panther (#201f26)
	// charmtone-tigra-blanca (#f1f0f5)
	// dracula (#282a36)
	// github-dark (#0d1117)
	// github-light (#ffffff)
	// gruvbox-dark (#282828)
	// gruvbox-light (#fbf1c7)
	// monokai (#272822)
	// nord (#2e3440)
	// one-dark (#282c34)
	// rose-pine (#191724)
	// rose-pine-dawn (#faf4ed)
	// tokyo-night (#1a1b26)
}

func ExampleHex() {
	c, ok := theme.Hex("#f9e")
	r, g, b, a := c.RGBA()
	fmt.Printf("ok=%v hex=%s rgba=(%#x,%#x,%#x,%#x)\n", ok, c.Hex(), r, g, b, a)
	// Output:
	// ok=true hex=#ff99ee rgba=(0xffff,0x9999,0xeeee,0xffff)
}

func ExampleRGB() {
	c := theme.RGB(137, 180, 250)
	fmt.Println(c.Hex())
	// Output:
	// #89b4fa
}

func ExampleNew() {
	custom := theme.New(theme.Spec{
		Name:       "ocean",
		Background: theme.RGB(15, 23, 42),
		Foreground: theme.RGB(226, 232, 240),
		Styles: [crayon.ClassCount]theme.Style{
			crayon.Keyword: {Foreground: theme.RGB(56, 189, 248), Bold: true},
		},
	})
	st := custom.Style(crayon.Keyword)
	fmt.Printf("name=%s kw=%s bold=%v\n", custom.Name(), st.Foreground, st.Bold)
	// Output:
	// name=ocean kw=#38bdf8 bold=true
}
