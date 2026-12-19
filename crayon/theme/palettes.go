package theme

import (
	"slices"
	"strings"

	"samouly.fun/twig/crayon"
)

// packedItalic is ORed into the high byte of a packed style/color word to
// record an italic foreground style.
const packedItalic uint32 = 1 << 24

// packedTheme is the static, compact representation of a built-in palette.
// Each color word holds 0xRRGGBB in the low 24 bits and the italic flag in
// the high byte. styles covers Keyword..Punct in class order; extended
// classes inherit their Fallback style during expansion.
type packedTheme struct {
	name   string
	bg, fg uint32
	styles [14]uint32
}

func expandColor(v uint32) Color {
	if v == 0 {
		return Color{}
	}
	return RGB(uint8(v>>16), uint8(v>>8), uint8(v))
}

func expandStyle(v uint32) Style {
	if v == 0 {
		return Style{}
	}
	return Style{
		Foreground: RGB(uint8(v>>16), uint8(v>>8), uint8(v)),
		Italic:     v&packedItalic != 0,
	}
}

var builtInThemes [15]Theme

var (
	// CharmTonePanther is the CharmTone dark syntax palette.
	CharmTonePanther = &builtInThemes[0]

	// CharmToneTigraBlanca is the CharmTone light syntax palette.
	CharmToneTigraBlanca = &builtInThemes[1]

	// GitHubDark is the GitHub dark color palette.
	GitHubDark = &builtInThemes[2]

	// GitHubLight is the GitHub light color palette.
	GitHubLight = &builtInThemes[3]

	// CatppuccinMocha is the Catppuccin Mocha dark color palette.
	CatppuccinMocha = &builtInThemes[4]

	// CatppuccinLatte is the Catppuccin Latte light color palette.
	CatppuccinLatte = &builtInThemes[5]

	// GruvboxDark is the Gruvbox dark color palette.
	GruvboxDark = &builtInThemes[6]

	// GruvboxLight is the Gruvbox light color palette.
	GruvboxLight = &builtInThemes[7]

	// RosePine is the Rosé Pine dark color palette.
	RosePine = &builtInThemes[8]

	// RosePineDawn is the Rosé Pine Dawn light color palette.
	RosePineDawn = &builtInThemes[9]

	// TokyoNight is the Tokyo Night dark color palette.
	TokyoNight = &builtInThemes[10]

	// OneDark is the Atom One Dark color palette.
	OneDark = &builtInThemes[11]

	// Dracula is the Dracula dark color palette.
	Dracula = &builtInThemes[12]

	// Nord is the Nord arctic dark color palette.
	Nord = &builtInThemes[13]

	// Monokai is the Monokai dark color palette.
	Monokai = &builtInThemes[14]

	// Default is the built-in theme used when formatters receive a nil *Theme.
	Default = CharmTonePanther
)

var builtInPacked = [...]packedTheme{
	{
		name: "charmtone-panther", bg: 0x201f26, fg: 0xecebf0,
		styles: [14]uint32{
			0x0000a4ff, 0x007272ff, 0x0012c78f, 0x00bf976f, 0x0068ffd6,
			0x0000ffb2, 0x0068ffd6, 0x0000a4ff, 0x008b75ff, 0x00d46eff,
			0x01605f6b, 0x01605f6b, 0x00ff7f90, 0x00e8fe96,
		},
	},
	{
		name: "charmtone-tigra-blanca", bg: 0xf1f0f5, fg: 0x4d4c57,
		styles: [14]uint32{
			0x004fbefe, 0x00719afc, 0x0010b1ae, 0x00ab2454, 0x0012c78f,
			0x0018463d, 0x0010b1ae, 0x004fbefe, 0x00719afc, 0x00e940b0,
			0x014d4c57, 0x014d4c57, 0x00605f6b, 0x00605f6b,
		},
	},
	{
		name: "github-dark", bg: 0x0d1117, fg: 0xe6edf3,
		styles: [14]uint32{
			0x00ff7b72, 0x00ffa657, 0x00d2a8ff, 0x00a5d6ff, 0x0079c0ff,
			0x0079c0ff, 0x0079c0ff, 0x0079c0ff, 0x0079c0ff, 0x007ee787,
			0x018b949e, 0x018b949e, 0x00ff7b72, 0x00e6edf3,
		},
	},
	{
		name: "github-light", bg: 0xffffff, fg: 0x1f2328,
		styles: [14]uint32{
			0x00cf222e, 0x00953800, 0x008250df, 0x000a3069, 0x000550ae,
			0x000550ae, 0x000550ae, 0x000550ae, 0x000550ae, 0x00116329,
			0x0159636e, 0x0159636e, 0x00cf222e, 0x001f2328,
		},
	},
	{
		name: "catppuccin-mocha", bg: 0x1e1e2e, fg: 0xcdd6f4,
		styles: [14]uint32{
			0x00cba6f7, 0x00f9e2af, 0x0089b4fa, 0x00a6e3a1, 0x00f5c2e7,
			0x00fab387, 0x00fab387, 0x00fab387, 0x0089b4fa, 0x00cba6f7,
			0x016c7086, 0x017f849c, 0x0089dceb, 0x009399b2,
		},
	},
	{
		name: "catppuccin-latte", bg: 0xeff1f5, fg: 0x4c4f69,
		styles: [14]uint32{
			0x008839ef, 0x00df8e1d, 0x001e66f5, 0x0040a02b, 0x00ea76cb,
			0x00fe640b, 0x00fe640b, 0x00fe640b, 0x001e66f5, 0x008839ef,
			0x019ca0b0, 0x017c7f93, 0x0004a5e5, 0x007c7f93,
		},
	},
	{
		name: "gruvbox-dark", bg: 0x282828, fg: 0xebdbb2,
		styles: [14]uint32{
			0x00fb4934, 0x00fabd2f, 0x00b8bb26, 0x00b8bb26, 0x00fe8019,
			0x00d3869b, 0x00d3869b, 0x00d3869b, 0x0083a598, 0x008ec07c,
			0x01928374, 0x01a89984, 0x00fe8019, 0x00ebdbb2,
		},
	},
	{
		name: "gruvbox-light", bg: 0xfbf1c7, fg: 0x3c3836,
		styles: [14]uint32{
			0x009d0006, 0x00b57614, 0x0079740e, 0x0079740e, 0x00af3a03,
			0x008f3f71, 0x008f3f71, 0x008f3f71, 0x00076678, 0x00427b58,
			0x01928374, 0x017c6f64, 0x00af3a03, 0x003c3836,
		},
	},
	{
		name: "rose-pine", bg: 0x191724, fg: 0xe0def4,
		styles: [14]uint32{
			0x0031748f, 0x009ccfd8, 0x00ebbcba, 0x00f6c177, 0x00c4a7e7,
			0x00eb6f92, 0x00f6c177, 0x00eb6f92, 0x009ccfd8, 0x009ccfd8,
			0x016e6a86, 0x01908caa, 0x00908caa, 0x00908caa,
		},
	},
	{
		name: "rose-pine-dawn", bg: 0xfaf4ed, fg: 0x575279,
		styles: [14]uint32{
			0x00286983, 0x0056949f, 0x00d7827e, 0x00ea9d34, 0x00907aa9,
			0x00b4637a, 0x00ea9d34, 0x00b4637a, 0x0056949f, 0x0056949f,
			0x019893a5, 0x01797593, 0x00797593, 0x00797593,
		},
	},
	{
		name: "tokyo-night", bg: 0x1a1b26, fg: 0xc0caf5,
		styles: [14]uint32{
			0x009d7cd8, 0x002ac3de, 0x007aa2f7, 0x009ece6a, 0x00bb9af7,
			0x00ff9e64, 0x00ff9e64, 0x00ff9e64, 0x0073daca, 0x00f7768e,
			0x01565f89, 0x016b75a3, 0x0089ddff, 0x00a9b1d6,
		},
	},
	{
		name: "one-dark", bg: 0x282c34, fg: 0xabb2bf,
		styles: [14]uint32{
			0x00c678dd, 0x00e5c07b, 0x0061afef, 0x0098c379, 0x0056b6c2,
			0x00d19a66, 0x00d19a66, 0x00d19a66, 0x00e06c75, 0x00e06c75,
			0x015c6370, 0x017f848e, 0x0056b6c2, 0x00abb2bf,
		},
	},
	{
		name: "dracula", bg: 0x282a36, fg: 0xf8f8f2,
		styles: [14]uint32{
			0x00ff79c6, 0x018be9fd, 0x0050fa7b, 0x00f1fa8c, 0x00ff79c6,
			0x00bd93f9, 0x00bd93f9, 0x00bd93f9, 0x008be9fd, 0x00ff79c6,
			0x016272a4, 0x017888bc, 0x00ff79c6, 0x00f8f8f2,
		},
	},
	{
		name: "nord", bg: 0x2e3440, fg: 0xd8dee9,
		styles: [14]uint32{
			0x0081a1c1, 0x008fbcbb, 0x0088c0d0, 0x00a3be8c, 0x00ebcb8b,
			0x00b48ead, 0x00d08770, 0x0081a1c1, 0x0088c0d0, 0x0081a1c1,
			0x01616e88, 0x016d7b96, 0x0081a1c1, 0x00eceff4,
		},
	},
	{
		name: "monokai", bg: 0x272822, fg: 0xf8f8f2,
		styles: [14]uint32{
			0x00f92672, 0x0166d9ef, 0x00a6e22e, 0x00e6db74, 0x00ae81ff,
			0x00ae81ff, 0x00ae81ff, 0x00ae81ff, 0x0066d9ef, 0x00f92672,
			0x0175715e, 0x018c8772, 0x00f92672, 0x00f8f8f2,
		},
	},
}

func init() {
	for i := range builtInPacked {
		p := &builtInPacked[i]
		th := &builtInThemes[i]
		th.name = p.name
		th.background = expandColor(p.bg)
		th.foreground = expandColor(p.fg)
		for j, v := range p.styles {
			th.styles[crayon.Keyword+crayon.Class(j)] = expandStyle(v)
		}
		for cls := crayon.Directive; cls < crayon.ClassCount; cls++ {
			if th.styles[cls].IsZero() {
				th.styles[cls] = th.styles[cls.Fallback()]
			}
		}
	}
}

var builtIns = []*Theme{
	CatppuccinLatte,
	CatppuccinMocha,
	CharmTonePanther,
	CharmToneTigraBlanca,
	Dracula,
	GitHubDark,
	GitHubLight,
	GruvboxDark,
	GruvboxLight,
	Monokai,
	Nord,
	OneDark,
	RosePine,
	RosePineDawn,
	TokyoNight,
}

// Lookup returns the built-in [Theme] matching name (case-insensitive, with
// surrounding ASCII whitespace trimmed), or nil if unknown. Supported aliases
// include "charmtone", "panther", "tigra-blanca", "dark", "light", "github",
// "catppuccin", "gruvbox", "rosepine", "onedark", and "tokyonight".
func Lookup(name string) *Theme {
	name = strings.Trim(name, " \t\r\n")
	if name == "" {
		return nil
	}
	switch strings.ToLower(name) {
	case "charmtone-panther", "charmtone", "panther":
		return CharmTonePanther
	case "charmtone-tigra-blanca", "tigra-blanca":
		return CharmToneTigraBlanca
	case "github-dark", "github", "dark":
		return GitHubDark
	case "github-light", "light":
		return GitHubLight
	case "catppuccin-mocha", "catppuccin":
		return CatppuccinMocha
	case "catppuccin-latte":
		return CatppuccinLatte
	case "gruvbox-dark", "gruvbox":
		return GruvboxDark
	case "gruvbox-light":
		return GruvboxLight
	case "rose-pine", "rosepine":
		return RosePine
	case "rose-pine-dawn":
		return RosePineDawn
	case "tokyo-night", "tokyonight":
		return TokyoNight
	case "one-dark", "onedark":
		return OneDark
	case "dracula":
		return Dracula
	case "nord":
		return Nord
	case "monokai":
		return Monokai
	default:
		return nil
	}
}

// All returns a fresh slice of all built-in themes sorted by [Theme.Name].
func All() []*Theme {
	out := slices.Clone(builtIns)
	slices.SortFunc(out, func(a, b *Theme) int {
		return strings.Compare(a.name, b.name)
	})
	return out
}
