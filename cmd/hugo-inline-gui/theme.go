package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

var (
	colBackground = color.NRGBA{0xf1, 0xf2, 0xf4, 0xff} // light grey, not pure white
	colSurface    = color.NRGBA{0xfa, 0xfa, 0xfb, 0xff} // inputs and boxes
	colBorder     = color.NRGBA{0xd9, 0xdc, 0xe1, 0xff}
	colText       = color.NRGBA{0x1f, 0x23, 0x28, 0xff}
	colMuted      = color.NRGBA{0x6b, 0x72, 0x80, 0xff}
	colBlue       = color.NRGBA{0x1d, 0x5f, 0xd6, 0xff}
	colGreen      = color.NRGBA{0x1a, 0x7f, 0x37, 0xff}
	colRed        = color.NRGBA{0xc6, 0x28, 0x28, 0xff}

	// The logs look like a terminal.
	termBackground = color.NRGBA{0x0e, 0x11, 0x16, 0xff}
	termText       = color.NRGBA{0xe6, 0xed, 0xf3, 0xff}
	termMuted      = color.NRGBA{0x8b, 0x94, 0x9e, 0xff}
	termBlue       = color.NRGBA{0x79, 0xc0, 0xff, 0xff}
	termOrange     = color.NRGBA{0xff, 0xa6, 0x57, 0xff}
)

// appTheme is Fyne's light theme with our colors and roomier sizes.
type appTheme struct{}

func (appTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameBackground:
		return colBackground
	case theme.ColorNameInputBackground, theme.ColorNameDisabledButton:
		return colSurface
	case theme.ColorNameButton:
		return color.NRGBA{0xe2, 0xe5, 0xe9, 0xff}
	case theme.ColorNameInputBorder, theme.ColorNameSeparator:
		return colBorder
	case theme.ColorNameForeground:
		return colText
	case theme.ColorNameDisabled, theme.ColorNamePlaceHolder:
		return colMuted
	case theme.ColorNamePrimary, theme.ColorNameHyperlink:
		return colBlue
	case theme.ColorNameFocus: // a faint tint, so a focused field or dropdown does not turn blue
		return color.NRGBA{0x1d, 0x5f, 0xd6, 0x14}
	}
	return theme.DefaultTheme().Color(name, theme.VariantLight)
}

func (appTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameText:
		return 13
	case theme.SizeNamePadding:
		return 7
	case theme.SizeNameInnerPadding:
		return 9
	case theme.SizeNameInputRadius, theme.SizeNameSelectionRadius:
		return 4
	}
	return theme.DefaultTheme().Size(name)
}

func (appTheme) Font(s fyne.TextStyle) fyne.Resource     { return theme.DefaultTheme().Font(s) }
func (appTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return theme.DefaultTheme().Icon(n) }
