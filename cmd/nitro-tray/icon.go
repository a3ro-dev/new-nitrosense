package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
)

// icon.png is assets/icon.svg rendered at 64px (the Nitro N).
//
//go:embed icon.png
var iconPNG []byte

// icon wraps the PNG as a PNG-in-ICO, which is what the Windows tray loader wants.
func icon() []byte {
	var b bytes.Buffer
	b.Write([]byte{0, 0, 1, 0, 1, 0, 64, 64, 0, 0}) // ICONDIR (1 image) + entry: w, h, no palette
	binary.Write(&b, binary.LittleEndian, struct {
		Planes, BPP uint16
		Size, Off   uint32
	}{1, 32, uint32(len(iconPNG)), 22})
	b.Write(iconPNG)
	return b.Bytes()
}
