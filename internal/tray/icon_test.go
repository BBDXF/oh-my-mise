package tray

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

// The tray icon must be a decodable PNG with nontrivial content; a broken/empty
// icon is the usual reason XFCE's StatusNotifier host shows a blank slot.
func TestIconPNGDecodesAndHasPixels(t *testing.T) {
	b := iconPNG(32)
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("png decode: %v", err)
	}
	bnd := img.Bounds()
	if bnd.Dx() != 32 || bnd.Dy() != 32 {
		t.Fatalf("bounds = %v, want 32x32", bnd)
	}
	// count non-background pixels: must be > 0 (the white "m" arches)
	nonEmpty := 0
	rgba := img.(*image.NRGBA)
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			c := rgba.NRGBAAt(x, y)
			if c.A > 0 && !(c.R == 0x2f && c.G == 0x6f && c.B == 0xed) {
				nonEmpty++
			}
		}
	}
	if nonEmpty == 0 {
		t.Fatal("icon has no visible (non-background) pixels")
	}
	t.Logf("icon ok: %dx%d, %d non-background px", bnd.Dx(), bnd.Dy(), nonEmpty)
}
