// Package theme defines color palettes and token styles for crayon.
//
// A [Theme] maps each [crayon.Class] to foreground/background colors and text
// attributes such as bold and italic. Built-in themes ([CharmTonePanther],
// [CharmToneTigraBlanca], [GitHubDark], [GitHubLight], [CatppuccinMocha],
// [CatppuccinLatte], [GruvboxDark], [GruvboxLight], [RosePine],
// [RosePineDawn], [TokyoNight], [OneDark], [Dracula], [Nord], and [Monokai])
// are immutable, safe for concurrent use, and depend only on the Go standard
// library and [samouly.fun/twig/crayon].
package theme
