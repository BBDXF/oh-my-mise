package tray

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"
)

func TestIcon(t *testing.T) {
	p := iconPNG(32)
	img, err := png.Decode(bytes.NewReader(p))
	if err != nil || img.Bounds().Dx() != 32 {
		t.Fatalf("png: %v", err)
	}
	// corner transparent (rounded), centre not
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Error("corner should be transparent")
	}
	if _, _, _, a := img.At(16, 28).RGBA(); a == 0 {
		t.Error("tile should be opaque")
	}
	ico := icoFromPNG(p, 32)
	if binary.LittleEndian.Uint16(ico[2:]) != 1 || binary.LittleEndian.Uint16(ico[4:]) != 1 {
		t.Fatal("ico header")
	}
	if off := binary.LittleEndian.Uint32(ico[18:]); off != 22 || !bytes.Equal(ico[22:], p) {
		t.Fatal("ico payload")
	}
}
