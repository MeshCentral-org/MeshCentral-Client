package main

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"unicode"

	qt "github.com/mappu/miqt/qt6"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

// Font Awesome Free icons (CC BY 4.0, attribution in each file). They're
// rasterized here rather than by Qt's SVG plugin, which static builds would
// have to link in, and tinted with the palette so they follow the theme.
//
//go:embed icons/*.svg
var iconFiles embed.FS

// The app's icon and its simpler drawing for the smallest sizes, made from
// docs/icon by package/icons.sh.
//
//go:embed Icon.png
var appIconPNG []byte

//go:embed Icon-small.png
var appIconSmallPNG []byte

// iconSizes are rendered for every icon, QIcon scales the nearest one.
var iconSizes = []int{16, 18, 24, 32, 36, 48, 64}

// iconCache holds the icons tinted for the current palette, cleared when it
// changes.
var iconCache = map[string]*qt.QIcon{}

// icon returns the named icon with a pixmap per size for the normal (text
// color), disabled and selected (highlighted text) modes.
func icon(name string) *qt.QIcon {
	if ic, ok := iconCache[name]; ok {
		return ic
	}
	src, err := iconFiles.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic("no icon " + name)
	}
	pal := qt.QGuiApplication_Palette()
	ic := qt.NewQIcon()
	for _, m := range []struct {
		mode qt.QIcon__Mode
		cg   qt.QPalette__ColorGroup
		role qt.QPalette__ColorRole
	}{
		{qt.QIcon__Normal, qt.QPalette__Active, qt.QPalette__WindowText},
		{qt.QIcon__Disabled, qt.QPalette__Disabled, qt.QPalette__WindowText},
		{qt.QIcon__Selected, qt.QPalette__Active, qt.QPalette__HighlightedText},
	} {
		addPixmaps(ic, src, pal.Color(m.cg, m.role), m.mode, qt.QIcon__Off)
	}
	iconCache[name] = ic
	return ic
}

// addPixmaps adds src in color c to ic, a pixmap per size.
func addPixmaps(ic *qt.QIcon, src []byte, c *qt.QColor, mode qt.QIcon__Mode, state qt.QIcon__State) {
	tint := color.NRGBA{uint8(c.Red()), uint8(c.Green()), uint8(c.Blue()), 0xff}
	for _, s := range iconSizes {
		pm := pixmapPNG(rasterize(src, s, tint))
		ic.AddPixmap3(pm, mode, state)
		pm.Delete()
	}
}

// buttonIcon is icon for buttons that aren't flat, with pixmaps for the
// checked state in a color that reads on the style's checked background.
func buttonIcon(name string) *qt.QIcon {
	k := name + " button"
	if ic, ok := iconCache[k]; ok {
		return ic
	}
	ic := qt.NewQIcon3(icon(name))
	src, _ := iconFiles.ReadFile("icons/" + name + ".svg") // icon panics without it
	addPixmaps(ic, src, checkedColor(), qt.QIcon__Normal, qt.QIcon__On)
	// Else Qt grays the checked one for a checked button that's disabled.
	pal := qt.QGuiApplication_Palette()
	addPixmaps(ic, src, pal.Color(qt.QPalette__Disabled, qt.QPalette__WindowText), qt.QIcon__Disabled, qt.QIcon__On)
	iconCache[k] = ic
	return ic
}

// checkedIconColor caches checkedColor's.
var checkedIconColor *qt.QColor

// checkedColor is the text color or the base's, whichever reads better on a
// checked button. Styles fill those with the system's accent (Windows 11), a
// gray (Fusion), or the accent only in the active window (macOS), so it's
// judged by what the style draws, in both.
func checkedColor() *qt.QColor {
	if checkedIconColor != nil {
		return checkedIconColor
	}
	pal := qt.QGuiApplication_Palette()
	b := qt.NewQPushButton2()
	defer b.Delete()
	b.EnsurePolished()
	opt := qt.NewQStyleOptionButton()
	defer opt.Delete()
	opt.InitFrom(b.QWidget)
	opt.SetStyleObject(nil) // no fading in
	r := qt.NewQRect4(0, 0, 48, 32)
	defer r.Delete()
	opt.SetRect(*r)
	// Copies, the palette's own go with it.
	text, base := qt.NewQColor10(pal.ColorWithCr(qt.QPalette__WindowText)), qt.NewQColor10(pal.ColorWithCr(qt.QPalette__Base))
	onText, onBase := 21.0, 21.0 // the worse of the two windows'
	for _, active := range []bool{true, false} {
		state, cg := qt.QStyle__State_Enabled|qt.QStyle__State_On, qt.QPalette__Inactive
		if active {
			state, cg = state|qt.QStyle__State_Active, qt.QPalette__Active
		}
		opt.SetState(state)
		p := b.Palette()
		p.SetCurrentColorGroup(cg)
		opt.SetPalette(*p)
		bg := drawnColor(r, pal.ColorWithCr(qt.QPalette__Window), func(p *qt.QPainter) {
			b.Style().DrawControl(qt.QStyle__CE_PushButtonBevel, opt.QStyleOption, p, b.QWidget)
		})
		onText, onBase = min(onText, contrast(text, bg)), min(onBase, contrast(base, bg))
	}
	checkedIconColor = text
	if onBase > onText {
		checkedIconColor = base
	}
	return checkedIconColor
}

// rowPixmaps holds the icons at the row size, rows paint them all the time.
// QIcon.Pixmap returns a new pixmap each call, freed by a finalizer on
// another thread.
var rowPixmaps = map[struct {
	name string
	mode qt.QIcon__Mode
}]*qt.QPixmap{}

func rowPixmap(name string, mode qt.QIcon__Mode) *qt.QPixmap {
	k := struct {
		name string
		mode qt.QIcon__Mode
	}{name, mode}
	pm, ok := rowPixmaps[k]
	if !ok {
		s := qt.NewQSize2(rowIconSize, rowIconSize)
		defer s.Delete()
		pm = icon(name).Pixmap5(s, mode)
		rowPixmaps[k] = pm
	}
	return pm
}

// tinted caches tintedPixmap's, by name, size and color.
var tinted = map[string]*qt.QPixmap{}

// tintedPixmap is the named icon at size px in color c, for icons painted
// in a color of their own rather than the text's.
func tintedPixmap(name string, size int, c *qt.QColor) *qt.QPixmap {
	k := fmt.Sprint(name, size, c.Rgba())
	pm, ok := tinted[k]
	if !ok {
		src, err := iconFiles.ReadFile("icons/" + name + ".svg")
		if err != nil {
			panic("no icon " + name)
		}
		pm = pixmapPNG(rasterize(src, size, color.NRGBA{uint8(c.Red()), uint8(c.Green()), uint8(c.Blue()), 0xff}))
		tinted[k] = pm
	}
	return pm
}

// osColors are the logos' own colors, the others follow the text.
var osColors = map[string]string{
	"windows": "#0a84d8", "ubuntu": "#e95420", "debian": "#d70a53", "fedora": "#51a2da", "opensuse": "#73ba25",
	"redhat": "#ee0000", "raspberry-pi": "#c51a4a", "android": "#3ddc84",
}

var osPixmaps = map[string]*qt.QPixmap{}

// osPixmap is an OS icon in its color for a list row, some are too light for
// a light list.
func osPixmap(name string, pal *qt.QPalette) *qt.QPixmap {
	pm, ok := osPixmaps[name]
	if !ok {
		pm = tintedPixmap(name, rowIconSize, readable(qt.NewQColor6(osColors[name]), pal))
		osPixmaps[name] = pm
	}
	return pm
}

// resetIcons drops the tinted icons after a palette change.
func resetIcons() {
	for _, ic := range iconCache {
		ic.Delete()
	}
	clear(iconCache)
	checkedIconColor = nil
	clear(readableColors)
	clear(rowPixmaps) // freed by their finalizers
	clear(tinted)
	clear(osPixmaps)
}

// rasterize draws an SVG centered in a size×size square, filled with tint.
func rasterize(src []byte, size int, tint color.NRGBA) *image.NRGBA {
	// The files fill with currentColor, which oksvg doesn't know. Only the
	// shape matters, the tint colors it.
	svg, err := oksvg.ReadIconStream(strings.NewReader(strings.ReplaceAll(string(src), "currentColor", "#000")))
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	if err != nil {
		return img
	}
	vb := svg.ViewBox
	scale := min(float64(size)/vb.W, float64(size)/vb.H)
	w, h := vb.W*scale, vb.H*scale
	svg.SetTarget((float64(size)-w)/2, (float64(size)-h)/2, w, h)
	mask := image.NewRGBA(img.Rect)
	svg.Draw(rasterx.NewDasher(size, size, rasterx.NewScannerGV(size, size, mask, mask.Bounds())), 1)
	for i := 3; i < len(mask.Pix); i += 4 {
		a := mask.Pix[i]
		img.Pix[i-3], img.Pix[i-2], img.Pix[i-1], img.Pix[i] = tint.R, tint.G, tint.B, uint8(uint16(a)*uint16(tint.A)/0xff)
	}
	return img
}

func pixmapPNG(img image.Image) *qt.QPixmap {
	var b bytes.Buffer
	png.Encode(&b, img)
	pm := qt.NewQPixmap()
	pm.LoadFromData4(b.Bytes(), "PNG")
	return pm
}

// appIcon is the window icon.
func appIcon() *qt.QIcon {
	ic := qt.NewQIcon()
	for _, src := range []struct {
		png   []byte
		sizes []int
	}{{appIconSmallPNG, []int{16, 20}}, {appIconPNG, []int{24, 32, 48, 64, 128, 256, 512}}} {
		pm := qt.NewQPixmap()
		pm.LoadFromData4(src.png, "PNG")
		for _, s := range src.sizes {
			ic.AddPixmap(pm.ScaledToHeight2(s, qt.SmoothTransformation))
		}
		pm.Delete()
	}
	return ic
}

// osIconName picks the icon for an OS description, the one for base, the OS
// its agent is for, where it names none with an icon. Android comes before
// Linux, which its description can mention; iOS and iPadOS are whole words,
// so "bios" isn't one.
func osIconName(desc, base string) string {
	s := strings.ToLower(desc)
	words := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if slices.ContainsFunc(words, func(w string) bool { return w == "ios" || w == "ipados" || w == "iphone" || w == "ipad" }) {
		return "apple"
	}
	for _, m := range [][2]string{
		{"android", "android"}, {"windows", "windows"}, {"raspbian", "raspberry-pi"}, {"raspberry", "raspberry-pi"},
		{"ubuntu", "ubuntu"}, {"fedora", "fedora"}, {"debian", "debian"}, {"suse", "opensuse"}, {"red hat", "redhat"},
		{"rhel", "redhat"}, {"macos", "apple"}, {"mac os", "apple"}, {"darwin", "apple"}, {"linux", "linux"}, {"chromeos", "linux"},
	} {
		if strings.Contains(s, m[0]) {
			return m[1]
		}
	}
	if base != "" {
		return osIconName(base, "")
	}
	return "server"
}
