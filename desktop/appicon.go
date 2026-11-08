package main

import (
	"bytes"
	"errors"
	"image"
	_ "image/gif"  // decodes GIF icons
	_ "image/jpeg" // decodes JPEG icons
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	_ "golang.org/x/image/webp" // decodes WebP icons
)

// iconSize is the size SVG icons are drawn at for the taskbar.
const iconSize = 256

// windowIcon reads an app's icon file and returns it in a format the OS can
// show as the viewer's Dock or taskbar icon, or nil if it can't be shown.
//
// macOS reads every format Cubby allows for icons, SVG included, so the file
// is used as is. Windows only reads PNG and ICO, so other formats are
// converted to PNG.
func windowIcon(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil // no icon just means the default one
	}
	if runtime.GOOS == "darwin" {
		return data
	}
	icon, err := toPNG(data, strings.ToLower(filepath.Ext(path)))
	if err != nil {
		return nil
	}
	return icon
}

// toPNG converts an icon to PNG, unless it's already PNG or ICO.
func toPNG(data []byte, ext string) ([]byte, error) {
	var img image.Image
	var err error
	switch ext {
	case ".png", ".ico":
		return data, nil
	case ".svg":
		img, err = drawSVG(data, iconSize)
	default:
		img, _, err = image.Decode(bytes.NewReader(data))
	}
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// drawSVG draws an SVG into a size×size image, scaled to fit.
func drawSVG(data []byte, size int) (image.Image, error) {
	icon, err := oksvg.ReadIconStream(bytes.NewReader(data), oksvg.WarnErrorMode)
	if err != nil {
		return nil, err
	}
	if icon.ViewBox.W <= 0 || icon.ViewBox.H <= 0 {
		return nil, errors.New("the SVG has no size")
	}
	icon.SetTarget(0, 0, float64(size), float64(size))
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	icon.Draw(rasterx.NewDasher(size, size, rasterx.NewScannerGV(size, size, img, img.Bounds())), 1)
	return img, nil
}
