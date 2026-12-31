// SPDX-License-Identifier: AGPL-3.0-only

package main

// ui_theme.go: fixed colours. Terminals let a theme redefine the 16 basic
// colours, so "black" can be shown as any colour. The names are therefore
// mapped to RGB values, or to the fixed part of the 256-colour palette when
// the terminal has no RGB support, and look the same under every theme.

import (
	"os"

	"github.com/gdamore/tcell/v2"
	"github.com/gdamore/tcell/v2/terminfo"
	"github.com/nightwolf2908/cotorra/config"
	"github.com/rivo/tview"
)

// basicColors are the values used for the 16 names a terminal theme can change.
var basicColors = map[string]int32{
	"black":   0x0a0a0a,
	"maroon":  0xb8434e,
	"green":   0x7fd88f,
	"olive":   0xb89b4a,
	"navy":    0x3b5bb5,
	"purple":  0x9d7cd8,
	"teal":    0x3f9ca8,
	"silver":  0xb8b8b8,
	"gray":    0x808080,
	"grey":    0x808080,
	"red":     0xe06c75,
	"lime":    0xa6e3a1,
	"yellow":  0xe5c07b,
	"blue":    0x5c9cf5,
	"fuchsia": 0xd787d7,
	"aqua":    0x56b6c2,
	"white":   0xeeeeee,
}

// rgbTerminal is false when colours must come from the 256-colour palette.
var rgbTerminal = true

// fixedPalette is the 256-colour palette without the 16 themed entries.
var fixedPalette = func() []tcell.Color {
	p := make([]tcell.Color, 0, 240)
	for i := 16; i < 256; i++ {
		p = append(p, tcell.PaletteColor(i))
	}
	return p
}()

// terminalHasRGB reports whether tcell will send RGB colours to this terminal.
func terminalHasRGB() bool {
	if os.Getenv("TCELL_TRUECOLOR") == "disable" {
		return false
	}
	ti, err := terminfo.LookupTerminfo(os.Getenv("TERM"))
	return err == nil && (ti.SetFgBgRGB != "" || ti.SetFgRGB != "" || ti.SetBgRGB != "")
}

// fixedColor returns c as a colour that no terminal theme changes.
func fixedColor(c tcell.Color) tcell.Color {
	if !c.Valid() {
		return c // "default" deliberately keeps the terminal's own colour
	}
	if rgbTerminal {
		return c.TrueColor()
	}
	return tcell.FindColor(c, fixedPalette)
}

// uiColor resolves a configured colour: a name or "#rrggbb".
func uiColor(name string) tcell.Color { return fixedColor(tcell.GetColor(name)) }

// blend mixes percent of b into a.
func blend(a, b tcell.Color, percent int32) tcell.Color {
	if !a.Valid() {
		a = tcell.NewHexColor(basicColors["black"])
	}
	if !b.Valid() {
		b = tcell.NewHexColor(basicColors["white"])
	}
	r1, g1, b1 := a.RGB()
	r2, g2, b2 := b.RGB()
	mix := func(x, y int32) int32 { return x + (y-x)*percent/100 }
	return fixedColor(tcell.NewRGBColor(mix(r1, r2), mix(g1, g2), mix(b1, b2)))
}

// applyTheme fixes the named colours, which tview's colour tags also use, and
// the widget defaults. Call it before any widget is created.
func applyTheme(rgb bool) {
	rgbTerminal = rgb
	for name, hex := range basicColors {
		tcell.ColorNames[name] = tcell.NewHexColor(hex)
	}
	for name, c := range tcell.ColorNames {
		tcell.ColorNames[name] = fixedColor(c)
	}
	colors := config.Config.Colors
	background, text := uiColor(colors.Background), uiColor(colors.Text)
	inverse := background
	if !inverse.Valid() {
		inverse = uiColor("black")
	}
	tview.Styles = tview.Theme{
		PrimitiveBackgroundColor:    background,
		ContrastBackgroundColor:     blend(background, text, 10),
		MoreContrastBackgroundColor: blend(background, text, 16),
		BorderColor:                 uiColor(colors.Borders),
		TitleColor:                  text,
		GraphicsColor:               uiColor(colors.Borders),
		PrimaryTextColor:            text,
		SecondaryTextColor:          uiColor(colors.ListHeader),
		TertiaryTextColor:           uiColor(colors.Positive),
		InverseTextColor:            inverse,
		ContrastSecondaryTextColor:  blend(background, text, 55),
	}
}

// selectedStyle marks the selected row of a list.
func selectedStyle() tcell.Style {
	return tcell.StyleDefault.Foreground(tview.Styles.InverseTextColor).Background(tview.Styles.PrimaryTextColor)
}

// fillBackground paints the whole screen before each draw, because dialogs
// cover only part of it and the rest would show the terminal's own colour.
func fillBackground(screen tcell.Screen) bool {
	screen.Fill(' ', tcell.StyleDefault.Foreground(tview.Styles.PrimaryTextColor).Background(tview.Styles.PrimitiveBackgroundColor))
	return false // go on with the normal draw
}
