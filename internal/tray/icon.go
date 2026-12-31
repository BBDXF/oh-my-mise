package tray

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
)

// iconPNG draws the tray icon: a rounded blue tile with a white "m"-like pair of arches. Generated in code so
// the repo carries no binary asset.
func iconPNG(size int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	bg := color.RGBA{0x2f, 0x6f, 0xed, 0xff}
	fg := color.RGBA{0xff, 0xff, 0xff, 0xff}
	r := float64(size) / 5
	inRound := func(x, y int) bool {
		fx, fy := float64(x)+0.5, float64(y)+0.5
		s := float64(size)
		cx, cy := fx, fy
		if fx < r {
			cx = r
		} else if fx > s-r {
			cx = s - r
		}
		if fy < r {
			cy = r
		} else if fy > s-r {
			cy = s - r
		}
		dx, dy := fx-cx, fy-cy
		return dx*dx+dy*dy <= r*r
	}
	// two arches ("m"): stems at 1/4, 1/2, 3/4 of the width, caps as half-rings
	s := float64(size)
	stem := s / 9
	arch := func(x, y int) bool {
		fx, fy := float64(x)+0.5, float64(y)+0.5
		top, bottom := s*0.30, s*0.74
		for _, cx := range []float64{s * 0.27, s * 0.5, s * 0.73} {
			if fx >= cx-stem/2 && fx <= cx+stem/2 && fy >= top+s*0.08 && fy <= bottom {
				return true
			}
		}
		for _, cx := range []float64{s * 0.385, s * 0.615} {
			rad := s * 0.115
			dx, dy := fx-cx, fy-(top+s*0.12)
			d2 := dx*dx + dy*dy
			if dy <= 0 && d2 <= (rad+stem/2)*(rad+stem/2) && d2 >= (rad-stem/2)*(rad-stem/2) {
				return true
			}
		}
		return false
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			switch {
			case !inRound(x, y):
			case arch(x, y):
				img.SetRGBA(x, y, fg)
			default:
				img.SetRGBA(x, y, bg)
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// icoFromPNG wraps a PNG in a single-image ICO container (Windows tray icons must be .ico; PNG-compressed
// entries are supported since Vista).
func icoFromPNG(p []byte, size int) []byte {
	var b bytes.Buffer
	w := byte(size)
	if size >= 256 {
		w = 0
	}
	binary.Write(&b, binary.LittleEndian, [3]uint16{0, 1, 1}) // reserved, type=icon, count
	b.Write([]byte{w, w, 0, 0})                               // width, height, palette, reserved
	binary.Write(&b, binary.LittleEndian, [2]uint16{1, 32})   // planes, bpp
	binary.Write(&b, binary.LittleEndian, uint32(len(p)))
	binary.Write(&b, binary.LittleEndian, uint32(22)) // data offset: 6 + 16
	b.Write(p)
	return b.Bytes()
}
