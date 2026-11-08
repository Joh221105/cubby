package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestSVGIconsBecomePNGs(t *testing.T) {
	svg, err := os.ReadFile(filepath.Join("..", "examples", "textbook", "assets", "icon.svg"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := toPNG(svg, ".svg")
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("not a PNG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != iconSize || b.Dy() != iconSize {
		t.Errorf("size = %v, want %d×%d", b, iconSize, iconSize)
	}
	if _, _, _, a := img.At(iconSize/2, iconSize/2).RGBA(); a == 0 {
		t.Error("the middle of the icon is empty")
	}
}

func TestPNGIconsPassThrough(t *testing.T) {
	data := []byte("\x89PNG\r\n\x1a\n...")
	if got, err := toPNG(data, ".png"); err != nil || !bytes.Equal(got, data) {
		t.Errorf("toPNG(png) = %q, %v", got, err)
	}
	if _, err := toPNG([]byte("<svg"), ".svg"); err == nil {
		t.Error("a broken SVG converted")
	}
}
