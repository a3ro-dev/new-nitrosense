package main

import (
	"bytes"
	"image/png"
	"testing"
)

func TestIcon(t *testing.T) {
	b := icon()
	if !bytes.HasPrefix(b, []byte{0, 0, 1, 0, 1, 0}) {
		t.Fatalf("not an ICO: % x", b[:6])
	}
	img, err := png.Decode(bytes.NewReader(b[22:]))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Error("corner should be transparent")
	}
	if r, g, bl, _ := img.At(20, 30).RGBA(); r != 0xffff || g != 0xffff || bl != 0xffff {
		t.Error("N stroke should be white")
	}
}
