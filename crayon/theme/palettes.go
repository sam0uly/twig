package theme

import (
	"slices"
	"strings"

	"samouly.fun/twig/crayon"
)

func fg(hex string) Style {
	return Style{Foreground: mustHex(hex)}
}

func fgItalic(hex string) Style {
	return Style{Foreground: mustHex(hex), Italic: true}
}

var (
	// CharmTonePanther is the CharmTone dark syntax palette.
	CharmTonePanther = New(Spec{
		Name:       "charmtone-panther",
		Background: mustHex("#201f26"),
		Foreground: mustHex("#ecebf0"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#00a4ff"),
			crayon.Type:     fg("#7272ff"),
			crayon.Function: fg("#12c78f"),
			crayon.String:   fg("#bf976f"),
			crayon.Escape:   fg("#68ffd6"),
			crayon.Number:   fg("#00ffb2"),
			crayon.Constant: fg("#68ffd6"),
			crayon.Boolean:  fg("#00a4ff"),
			crayon.Key:      fg("#8b75ff"),
			crayon.Tag:      fg("#d46eff"),
			crayon.Comment:  fgItalic("#605f6b"),
			crayon.Doc:      fgItalic("#605f6b"),
			crayon.Operator: fg("#ff7f90"),
			crayon.Punct:    fg("#e8fe96"),
		},
	})

	// CharmToneTigraBlanca is the CharmTone light syntax palette.
	CharmToneTigraBlanca = New(Spec{
		Name:       "charmtone-tigra-blanca",
		Background: mustHex("#f1f0f5"),
		Foreground: mustHex("#4d4c57"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#4fbefe"),
			crayon.Type:     fg("#719afc"),
			crayon.Function: fg("#10b1ae"),
			crayon.String:   fg("#ab2454"),
			crayon.Escape:   fg("#12c78f"),
			crayon.Number:   fg("#18463d"),
			crayon.Constant: fg("#10b1ae"),
			crayon.Boolean:  fg("#4fbefe"),
			crayon.Key:      fg("#719afc"),
			crayon.Tag:      fg("#e940b0"),
			crayon.Comment:  fgItalic("#4d4c57"),
			crayon.Doc:      fgItalic("#4d4c57"),
			crayon.Operator: fg("#605f6b"),
			crayon.Punct:    fg("#605f6b"),
		},
	})

	// GitHubDark is the GitHub dark color palette.
	GitHubDark = New(Spec{
		Name:       "github-dark",
		Background: mustHex("#0d1117"),
		Foreground: mustHex("#e6edf3"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#ff7b72"),
			crayon.Type:     fg("#ffa657"),
			crayon.Function: fg("#d2a8ff"),
			crayon.String:   fg("#a5d6ff"),
			crayon.Escape:   fg("#79c0ff"),
			crayon.Number:   fg("#79c0ff"),
			crayon.Constant: fg("#79c0ff"),
			crayon.Boolean:  fg("#79c0ff"),
			crayon.Key:      fg("#79c0ff"),
			crayon.Tag:      fg("#7ee787"),
			crayon.Comment:  fgItalic("#8b949e"),
			crayon.Doc:      fgItalic("#8b949e"),
			crayon.Operator: fg("#ff7b72"),
			crayon.Punct:    fg("#e6edf3"),
		},
	})

	// GitHubLight is the GitHub light color palette.
	GitHubLight = New(Spec{
		Name:       "github-light",
		Background: mustHex("#ffffff"),
		Foreground: mustHex("#1f2328"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#cf222e"),
			crayon.Type:     fg("#953800"),
			crayon.Function: fg("#8250df"),
			crayon.String:   fg("#0a3069"),
			crayon.Escape:   fg("#0550ae"),
			crayon.Number:   fg("#0550ae"),
			crayon.Constant: fg("#0550ae"),
			crayon.Boolean:  fg("#0550ae"),
			crayon.Key:      fg("#0550ae"),
			crayon.Tag:      fg("#116329"),
			crayon.Comment:  fgItalic("#59636e"),
			crayon.Doc:      fgItalic("#59636e"),
			crayon.Operator: fg("#cf222e"),
			crayon.Punct:    fg("#1f2328"),
		},
	})

	// CatppuccinMocha is the Catppuccin Mocha dark color palette.
	CatppuccinMocha = New(Spec{
		Name:       "catppuccin-mocha",
		Background: mustHex("#1e1e2e"),
		Foreground: mustHex("#cdd6f4"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#cba6f7"),
			crayon.Type:     fg("#f9e2af"),
			crayon.Function: fg("#89b4fa"),
			crayon.String:   fg("#a6e3a1"),
			crayon.Escape:   fg("#f5c2e7"),
			crayon.Number:   fg("#fab387"),
			crayon.Constant: fg("#fab387"),
			crayon.Boolean:  fg("#fab387"),
			crayon.Key:      fg("#89b4fa"),
			crayon.Tag:      fg("#cba6f7"),
			crayon.Comment:  fgItalic("#6c7086"),
			crayon.Doc:      fgItalic("#7f849c"),
			crayon.Operator: fg("#89dceb"),
			crayon.Punct:    fg("#9399b2"),
		},
	})

	// CatppuccinLatte is the Catppuccin Latte light color palette.
	CatppuccinLatte = New(Spec{
		Name:       "catppuccin-latte",
		Background: mustHex("#eff1f5"),
		Foreground: mustHex("#4c4f69"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#8839ef"),
			crayon.Type:     fg("#df8e1d"),
			crayon.Function: fg("#1e66f5"),
			crayon.String:   fg("#40a02b"),
			crayon.Escape:   fg("#ea76cb"),
			crayon.Number:   fg("#fe640b"),
			crayon.Constant: fg("#fe640b"),
			crayon.Boolean:  fg("#fe640b"),
			crayon.Key:      fg("#1e66f5"),
			crayon.Tag:      fg("#8839ef"),
			crayon.Comment:  fgItalic("#9ca0b0"),
			crayon.Doc:      fgItalic("#7c7f93"),
			crayon.Operator: fg("#04a5e5"),
			crayon.Punct:    fg("#7c7f93"),
		},
	})

	// GruvboxDark is the Gruvbox dark color palette.
	GruvboxDark = New(Spec{
		Name:       "gruvbox-dark",
		Background: mustHex("#282828"),
		Foreground: mustHex("#ebdbb2"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#fb4934"),
			crayon.Type:     fg("#fabd2f"),
			crayon.Function: fg("#b8bb26"),
			crayon.String:   fg("#b8bb26"),
			crayon.Escape:   fg("#fe8019"),
			crayon.Number:   fg("#d3869b"),
			crayon.Constant: fg("#d3869b"),
			crayon.Boolean:  fg("#d3869b"),
			crayon.Key:      fg("#83a598"),
			crayon.Tag:      fg("#8ec07c"),
			crayon.Comment:  fgItalic("#928374"),
			crayon.Doc:      fgItalic("#a89984"),
			crayon.Operator: fg("#fe8019"),
			crayon.Punct:    fg("#ebdbb2"),
		},
	})

	// GruvboxLight is the Gruvbox light color palette.
	GruvboxLight = New(Spec{
		Name:       "gruvbox-light",
		Background: mustHex("#fbf1c7"),
		Foreground: mustHex("#3c3836"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#9d0006"),
			crayon.Type:     fg("#b57614"),
			crayon.Function: fg("#79740e"),
			crayon.String:   fg("#79740e"),
			crayon.Escape:   fg("#af3a03"),
			crayon.Number:   fg("#8f3f71"),
			crayon.Constant: fg("#8f3f71"),
			crayon.Boolean:  fg("#8f3f71"),
			crayon.Key:      fg("#076678"),
			crayon.Tag:      fg("#427b58"),
			crayon.Comment:  fgItalic("#928374"),
			crayon.Doc:      fgItalic("#7c6f64"),
			crayon.Operator: fg("#af3a03"),
			crayon.Punct:    fg("#3c3836"),
		},
	})

	// RosePine is the Rosé Pine dark color palette.
	RosePine = New(Spec{
		Name:       "rose-pine",
		Background: mustHex("#191724"),
		Foreground: mustHex("#e0def4"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#31748f"),
			crayon.Type:     fg("#9ccfd8"),
			crayon.Function: fg("#ebbcba"),
			crayon.String:   fg("#f6c177"),
			crayon.Escape:   fg("#c4a7e7"),
			crayon.Number:   fg("#eb6f92"),
			crayon.Constant: fg("#f6c177"),
			crayon.Boolean:  fg("#eb6f92"),
			crayon.Key:      fg("#9ccfd8"),
			crayon.Tag:      fg("#9ccfd8"),
			crayon.Comment:  fgItalic("#6e6a86"),
			crayon.Doc:      fgItalic("#908caa"),
			crayon.Operator: fg("#908caa"),
			crayon.Punct:    fg("#908caa"),
		},
	})

	// RosePineDawn is the Rosé Pine Dawn light color palette.
	RosePineDawn = New(Spec{
		Name:       "rose-pine-dawn",
		Background: mustHex("#faf4ed"),
		Foreground: mustHex("#575279"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#286983"),
			crayon.Type:     fg("#56949f"),
			crayon.Function: fg("#d7827e"),
			crayon.String:   fg("#ea9d34"),
			crayon.Escape:   fg("#907aa9"),
			crayon.Number:   fg("#b4637a"),
			crayon.Constant: fg("#ea9d34"),
			crayon.Boolean:  fg("#b4637a"),
			crayon.Key:      fg("#56949f"),
			crayon.Tag:      fg("#56949f"),
			crayon.Comment:  fgItalic("#9893a5"),
			crayon.Doc:      fgItalic("#797593"),
			crayon.Operator: fg("#797593"),
			crayon.Punct:    fg("#797593"),
		},
	})

	// TokyoNight is the Tokyo Night dark color palette.
	TokyoNight = New(Spec{
		Name:       "tokyo-night",
		Background: mustHex("#1a1b26"),
		Foreground: mustHex("#c0caf5"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#9d7cd8"),
			crayon.Type:     fg("#2ac3de"),
			crayon.Function: fg("#7aa2f7"),
			crayon.String:   fg("#9ece6a"),
			crayon.Escape:   fg("#bb9af7"),
			crayon.Number:   fg("#ff9e64"),
			crayon.Constant: fg("#ff9e64"),
			crayon.Boolean:  fg("#ff9e64"),
			crayon.Key:      fg("#73daca"),
			crayon.Tag:      fg("#f7768e"),
			crayon.Comment:  fgItalic("#565f89"),
			crayon.Doc:      fgItalic("#6b75a3"),
			crayon.Operator: fg("#89ddff"),
			crayon.Punct:    fg("#a9b1d6"),
		},
	})

	// OneDark is the Atom One Dark color palette.
	OneDark = New(Spec{
		Name:       "one-dark",
		Background: mustHex("#282c34"),
		Foreground: mustHex("#abb2bf"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#c678dd"),
			crayon.Type:     fg("#e5c07b"),
			crayon.Function: fg("#61afef"),
			crayon.String:   fg("#98c379"),
			crayon.Escape:   fg("#56b6c2"),
			crayon.Number:   fg("#d19a66"),
			crayon.Constant: fg("#d19a66"),
			crayon.Boolean:  fg("#d19a66"),
			crayon.Key:      fg("#e06c75"),
			crayon.Tag:      fg("#e06c75"),
			crayon.Comment:  fgItalic("#5c6370"),
			crayon.Doc:      fgItalic("#7f848e"),
			crayon.Operator: fg("#56b6c2"),
			crayon.Punct:    fg("#abb2bf"),
		},
	})

	// Dracula is the Dracula dark color palette.
	Dracula = New(Spec{
		Name:       "dracula",
		Background: mustHex("#282a36"),
		Foreground: mustHex("#f8f8f2"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#ff79c6"),
			crayon.Type:     fgItalic("#8be9fd"),
			crayon.Function: fg("#50fa7b"),
			crayon.String:   fg("#f1fa8c"),
			crayon.Escape:   fg("#ff79c6"),
			crayon.Number:   fg("#bd93f9"),
			crayon.Constant: fg("#bd93f9"),
			crayon.Boolean:  fg("#bd93f9"),
			crayon.Key:      fg("#8be9fd"),
			crayon.Tag:      fg("#ff79c6"),
			crayon.Comment:  fgItalic("#6272a4"),
			crayon.Doc:      fgItalic("#7888bc"),
			crayon.Operator: fg("#ff79c6"),
			crayon.Punct:    fg("#f8f8f2"),
		},
	})

	// Nord is the Nord arctic dark color palette.
	Nord = New(Spec{
		Name:       "nord",
		Background: mustHex("#2e3440"),
		Foreground: mustHex("#d8dee9"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#81a1c1"),
			crayon.Type:     fg("#8fbcbb"),
			crayon.Function: fg("#88c0d0"),
			crayon.String:   fg("#a3be8c"),
			crayon.Escape:   fg("#ebcb8b"),
			crayon.Number:   fg("#b48ead"),
			crayon.Constant: fg("#d08770"),
			crayon.Boolean:  fg("#81a1c1"),
			crayon.Key:      fg("#88c0d0"),
			crayon.Tag:      fg("#81a1c1"),
			crayon.Comment:  fgItalic("#616e88"),
			crayon.Doc:      fgItalic("#6d7b96"),
			crayon.Operator: fg("#81a1c1"),
			crayon.Punct:    fg("#eceff4"),
		},
	})

	// Monokai is the Monokai dark color palette.
	Monokai = New(Spec{
		Name:       "monokai",
		Background: mustHex("#272822"),
		Foreground: mustHex("#f8f8f2"),
		Styles: [crayon.ClassCount]Style{
			crayon.Keyword:  fg("#f92672"),
			crayon.Type:     fgItalic("#66d9ef"),
			crayon.Function: fg("#a6e22e"),
			crayon.String:   fg("#e6db74"),
			crayon.Escape:   fg("#ae81ff"),
			crayon.Number:   fg("#ae81ff"),
			crayon.Constant: fg("#ae81ff"),
			crayon.Boolean:  fg("#ae81ff"),
			crayon.Key:      fg("#66d9ef"),
			crayon.Tag:      fg("#f92672"),
			crayon.Comment:  fgItalic("#75715e"),
			crayon.Doc:      fgItalic("#8c8772"),
			crayon.Operator: fg("#f92672"),
			crayon.Punct:    fg("#f8f8f2"),
		},
	})

	// Default is the built-in theme used when formatters receive a nil *Theme.
	Default = CharmTonePanther
)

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
