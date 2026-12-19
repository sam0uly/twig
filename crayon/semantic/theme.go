package semantic

import (
	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/theme"
)

// RoleForClass returns the theme palette role used to style c. Theme styles are
// indexed by [crayon.Class], so the role is c itself for valid classes;
// out-of-range classes degrade to [crayon.Plain].
func RoleForClass(c crayon.Class) crayon.Class {
	if c < crayon.Plain || c >= crayon.ClassCount {
		return crayon.Plain
	}
	return c
}

// StyleForClass returns the [theme.Style] for c from th. A nil th selects
// [theme.Default]. If a custom theme leaves a class style zero, StyleForClass
// falls back to c's [crayon.Class.Fallback] style.
func StyleForClass(th *theme.Theme, c crayon.Class) theme.Style {
	if th == nil {
		th = theme.Default
	}
	role := RoleForClass(c)
	st := th.Style(role)
	if st.IsZero() && role != crayon.Plain {
		if fb := role.Fallback(); fb != role {
			if fallback := th.Style(fb); !fallback.IsZero() {
				return fallback
			}
		}
	}
	return st
}

// ColorForClass returns the foreground color for c from th, falling back to the
// theme foreground when c has no explicit foreground. A nil th selects
// [theme.Default].
func ColorForClass(th *theme.Theme, c crayon.Class) theme.Color {
	if th == nil {
		th = theme.Default
	}
	if st := StyleForClass(th, c); st.Foreground.Set {
		return st.Foreground
	}
	return th.Foreground()
}
