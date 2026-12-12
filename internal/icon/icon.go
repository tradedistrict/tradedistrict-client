// Package icon draws the Trade District tray icon (a gold awning over a coin) and encodes it as .ico.
package icon

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"math"
)

var (
	navy     = color.NRGBA{0x0f, 0x1b, 0x2d, 0xff}
	gold     = color.NRGBA{0xe0, 0xb4, 0x4c, 0xff}
	goldDark = color.NRGBA{0xa8, 0x7f, 0x22, 0xff}
	cream    = color.NRGBA{0xf6, 0xe7, 0xb8, 0xff}
)

// shade returns the color at (x, y) in a 0..1 square, or a transparent color.
func shade(x, y float64) color.NRGBA {
	// Rounded navy square.
	const r = 0.2
	dx := math.Max(math.Max(r-x, x-(1-r)), 0)
	dy := math.Max(math.Max(r-y, y-(1-r)), 0)
	if dx*dx+dy*dy > r*r {
		return color.NRGBA{}
	}
	// Awning: band from y=0.14 to 0.36 with a scalloped bottom, striped gold / dark gold.
	if x >= 0.12 && x <= 0.88 && y >= 0.14 {
		const scallops = 4
		w := (0.88 - 0.12) / scallops
		i := math.Floor((x - 0.12) / w)
		cx := 0.12 + (i+0.5)*w
		bottom := 0.34 + math.Sqrt(math.Max(0, (w/2)*(w/2)-(x-cx)*(x-cx)))
		if y <= bottom {
			if int(i)%2 == 0 {
				return gold
			}
			return cream
		}
	}
	// Coin: gold disc with a dark rim and a dark inner mark.
	cx, cy, cr := 0.5, 0.67, 0.22
	d := math.Hypot(x-cx, y-cy)
	if d <= cr {
		if d >= cr-0.045 {
			return goldDark
		}
		if math.Abs(x-cx) <= 0.035 && math.Abs(y-cy) <= 0.1 {
			return goldDark
		}
		return gold
	}
	return navy
}

// Render draws the icon at size×size pixels with 4×4 supersampling.
func Render(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const ss = 4
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					c := shade((float64(px)+(float64(sx)+0.5)/ss)/float64(size), (float64(py)+(float64(sy)+0.5)/ss)/float64(size))
					fa := float64(c.A) / 255
					r += float64(c.R) * fa
					g += float64(c.G) * fa
					b += float64(c.B) * fa
					a += fa
				}
			}
			if a == 0 {
				continue
			}
			img.SetNRGBA(px, py, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(a / ss / ss * 255)})
		}
	}
	return img
}

// Sizes are the images in assets/icon.ico.
var Sizes = []int{16, 20, 24, 32, 48, 64}

// ICO encodes the icon at the given sizes (each at most 255) as a .ico file with 32-bit BMP images.
func ICO(sizes ...int) []byte {
	var images [][]byte
	for _, s := range sizes {
		images = append(images, bmpEntry(Render(s)))
	}
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, [3]uint16{0, 1, uint16(len(sizes))})
	offset := 6 + 16*len(sizes)
	for i, s := range sizes {
		binary.Write(&buf, binary.LittleEndian, struct {
			W, H, Colors, Reserved uint8
			Planes, BPP            uint16
			Size, Offset           uint32
		}{uint8(s), uint8(s), 0, 0, 1, 32, uint32(len(images[i])), uint32(offset)})
		offset += len(images[i])
	}
	for _, im := range images {
		buf.Write(im)
	}
	return buf.Bytes()
}

func bmpEntry(img *image.NRGBA) []byte {
	s := img.Bounds().Dx()
	maskRow := ((s + 31) / 32) * 4
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, struct {
		Size                  uint32
		W, H                  int32
		Planes, BPP           uint16
		Compression, ImgSize  uint32
		XPPM, YPPM            int32
		ClrUsed, ClrImportant uint32
	}{40, int32(s), int32(s * 2), 1, 32, 0, uint32(s*s*4 + maskRow*s), 0, 0, 0, 0})
	for y := s - 1; y >= 0; y-- {
		for x := 0; x < s; x++ {
			c := img.NRGBAAt(x, y)
			buf.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	buf.Write(make([]byte, maskRow*s))
	return buf.Bytes()
}
