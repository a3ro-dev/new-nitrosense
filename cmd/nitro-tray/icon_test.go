package main

import (
	"bytes"
	"image/png"
	"testing"
)

func TestIcon(t *testing.T) {
	b := icon()
	if !bytes.HasPrefix(b, []byte{0, 0, 1, 0, 1, 0, 64, 64}) {
		t.Fatalf("not a 64px ICO: % x", b[:8])
	}
	img, err := png.Decode(bytes.NewReader(b[22:]))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 64 {
		t.Fatalf("icon.png must be 64px to match the ICO header, got %d", img.Bounds().Dx())
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Error("corner should be transparent")
	}
}
