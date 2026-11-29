package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
)

// icon draws a green rounded square with a white N (mirrors assets/icon.svg)
// and wraps it as a PNG-in-ICO, which is what the Windows tray loader wants.
func icon() []byte {
	const n = 64
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	green, white := color.NRGBA{5, 150, 105, 255}, color.NRGBA{255, 255, 255, 255}
	for y := range n {
		for x := range n {
			switch {
			case !inRound(x, y, n, 14):
			case inN(x, y):
				img.SetNRGBA(x, y, white)
			default:
				img.SetNRGBA(x, y, green)
			}
		}
	}
	var p, b bytes.Buffer
	png.Encode(&p, img)
	b.Write([]byte{0, 0, 1, 0, 1, 0, n, n, 0, 0}) // ICONDIR (1 image) + entry: w, h, no palette
	binary.Write(&b, binary.LittleEndian, struct {
		Planes, BPP uint16
		Size, Off   uint32
	}{1, 32, uint32(p.Len()), 22})
	b.Write(p.Bytes())
	return b.Bytes()
}

func inRound(x, y, n, r int) bool {
	dx, dy := max(r-x, x-(n-1-r), 0), max(r-y, y-(n-1-r), 0)
	return dx*dx+dy*dy <= r*r
}

func inN(x, y int) bool {
	if y < 16 || y >= 48 {
		return false
	}
	d := x - (18 + (y-16)*28/31) // distance from the diagonal stroke
	return (x >= 18 && x < 25) || (x >= 39 && x < 46) || (x >= 18 && x < 46 && d >= -3 && d <= 3)
}
