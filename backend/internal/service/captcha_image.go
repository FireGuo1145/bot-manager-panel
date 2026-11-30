package service

import (
	"bytes"
	"crypto/rand"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/big"
)

// Minimal 5x7 bitmap font for uppercase letters & digits (zero external font dependencies).
var bitmap5x7 = map[rune][7]string{
	'0': {"01110", "10001", "10011", "10101", "11001", "10001", "01110"},
	'1': {"00100", "01100", "00100", "00100", "00100", "00100", "01110"},
	'2': {"01110", "10001", "00001", "00110", "01000", "10000", "11111"},
	'3': {"11110", "00001", "00001", "01110", "00001", "00001", "11110"},
	'4': {"00010", "00110", "01010", "10010", "11111", "00010", "00010"},
	'5': {"11111", "10000", "11110", "00001", "00001", "10001", "01110"},
	'6': {"01110", "10000", "11110", "10001", "10001", "10001", "01110"},
	'7': {"11111", "00001", "00010", "00100", "01000", "01000", "01000"},
	'8': {"01110", "10001", "10001", "01110", "10001", "10001", "01110"},
	'9': {"01110", "10001", "10001", "01111", "00001", "00001", "01110"},
	'A': {"01110", "10001", "10001", "11111", "10001", "10001", "10001"},
	'B': {"11110", "10001", "10001", "11110", "10001", "10001", "11110"},
	'C': {"01110", "10001", "10000", "10000", "10000", "10001", "01110"},
	'D': {"11100", "10010", "10001", "10001", "10001", "10010", "11100"},
	'E': {"11111", "10000", "10000", "11110", "10000", "10000", "11111"},
	'F': {"11111", "10000", "10000", "11110", "10000", "10000", "10000"},
	'G': {"01110", "10001", "10000", "10111", "10001", "10001", "01110"},
	'H': {"10001", "10001", "10001", "11111", "10001", "10001", "10001"},
	'J': {"00111", "00010", "00010", "00010", "10010", "10010", "01100"},
	'K': {"10001", "10010", "10100", "11000", "10100", "10010", "10001"},
	'L': {"10000", "10000", "10000", "10000", "10000", "10000", "11111"},
	'M': {"10001", "11011", "10101", "10101", "10001", "10001", "10001"},
	'N': {"10001", "11001", "10101", "10011", "10001", "10001", "10001"},
	'P': {"11110", "10001", "10001", "11110", "10000", "10000", "10000"},
	'Q': {"01110", "10001", "10001", "10001", "10101", "10010", "01101"},
	'R': {"11110", "10001", "10001", "11110", "10100", "10010", "10001"},
	'S': {"01111", "10000", "10000", "01110", "00001", "00001", "11110"},
	'T': {"11111", "00100", "00100", "00100", "00100", "00100", "00100"},
	'U': {"10001", "10001", "10001", "10001", "10001", "10001", "01110"},
	'V': {"10001", "10001", "10001", "10001", "10001", "01010", "00100"},
	'W': {"10001", "10001", "10001", "10101", "10101", "11011", "10001"},
	'X': {"10001", "10001", "01010", "00100", "01010", "10001", "10001"},
	'Y': {"10001", "10001", "01010", "00100", "00100", "00100", "00100"},
	'Z': {"11111", "00001", "00010", "00100", "01000", "10000", "11111"},
}

func cryptoRandInt(max int) int {
	if max <= 1 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0
	}
	return int(n.Int64())
}

// RenderAlphanumericPNG renders an anti-OCR alphanumeric captcha image as PNG bytes.
func RenderAlphanumericPNG(code string) ([]byte, error) {
	const (
		width  = 240
		height = 84
		scale  = 5
	)
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	// Soft off-white background
	bg := color.RGBA{246, 248, 252, 255}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, bg)
		}
	}

	// Background interference waves
	for l := 0; l < 5; l++ {
		lineCol := color.RGBA{
			uint8(140 + cryptoRandInt(70)),
			uint8(140 + cryptoRandInt(70)),
			uint8(150 + cryptoRandInt(70)),
			255,
		}
		amp := float64(4 + cryptoRandInt(8))
		freq := 0.03 + float64(cryptoRandInt(5))*0.01
		baseY := float64(15 + cryptoRandInt(height-30))
		for x := 0; x < width; x++ {
			y := int(baseY + amp*math.Sin(freq*float64(x)+float64(l)))
			if y >= 0 && y < height {
				img.SetRGBA(x, y, lineCol)
				if y+1 < height {
					img.SetRGBA(x, y+1, lineCol)
				}
			}
		}
	}

	// Render each character with color & slight vertical jitter
	runes := []rune(code)
	charWidth := 5 * scale
	spacing := (width - 28) / maxInt(len(runes), 1)
	palette := []color.RGBA{
		{30, 64, 175, 255},
		{180, 35, 24, 255},
		{21, 128, 61, 255},
		{126, 34, 206, 255},
		{15, 118, 110, 255},
	}

	for idx, r := range runes {
		glyph, ok := bitmap5x7[r]
		if !ok {
			continue
		}
		col := palette[cryptoRandInt(len(palette))]
		startX := 16 + idx*spacing + (spacing-charWidth)/2
		startY := 16 + cryptoRandInt(22)
		drawGlyph(img, glyph, startX, startY, scale, col)
	}

	// Foreground noise dots
	for i := 0; i < 160; i++ {
		x := cryptoRandInt(width)
		y := cryptoRandInt(height)
		img.SetRGBA(x, y, color.RGBA{
			uint8(90 + cryptoRandInt(120)),
			uint8(90 + cryptoRandInt(120)),
			uint8(90 + cryptoRandInt(120)),
			255,
		})
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// RenderColorWordPNG renders a Stroop color-word challenge (English color word painted in a conflicting ink color).
func RenderColorWordPNG(word string, ink color.RGBA) ([]byte, error) {
	const (
		width  = 280
		height = 96
		scale  = 6
	)
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	bg := color.RGBA{250, 250, 252, 255}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, bg)
		}
	}

	// Subtle grid lines
	grid := color.RGBA{232, 236, 244, 255}
	for x := 0; x < width; x += 20 {
		for y := 0; y < height; y++ {
			img.SetRGBA(x, y, grid)
		}
	}
	for y := 0; y < height; y += 20 {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, grid)
		}
	}

	runes := []rune(word)
	totalW := len(runes)*5*scale + maxInt(len(runes)-1, 0)*scale
	startX := (width - totalW) / 2
	startY := (height - 7*scale) / 2
	for i, r := range runes {
		if glyph, ok := bitmap5x7[r]; ok {
			drawGlyph(img, glyph, startX+i*6*scale, startY, scale, ink)
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func drawGlyph(img *image.RGBA, glyph [7]string, startX, startY, scale int, col color.RGBA) {
	b := img.Bounds()
	for row, line := range glyph {
		for colIdx, ch := range line {
			if ch != '1' {
				continue
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					px := startX + colIdx*scale + dx
					py := startY + row*scale + dy
					if px >= b.Min.X && px < b.Max.X && py >= b.Min.Y && py < b.Max.Y {
						img.SetRGBA(px, py, col)
					}
				}
			}
		}
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
