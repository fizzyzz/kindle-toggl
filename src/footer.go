package main

import (
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
	"image"
	"image/draw"
)

// Portrait Paperwhite 2. Only sample a strip along the bottom of the X root.
// The two adjacent page-navigation icons are outside our own window.
const (
	stripY       = 930
	stripWidth   = 512
	stripHeight  = 1024 - stripY
	buttonX      = 22
	buttonY      = 958
	buttonWidth  = 176
	buttonHeight = 52
)

func footerVisible(strip []byte) bool {
	if len(strip) != stripWidth*stripHeight {
		return false
	}
	// Estimate background from the free corner. Refuse to cover page text.
	total := 0
	for y := buttonY - stripY; y < buttonY-stripY+buttonHeight; y++ {
		for _, v := range strip[y*stripWidth+buttonX : y*stripWidth+buttonX+buttonWidth] {
			total += int(v)
		}
	}
	bg := total / (buttonWidth * buttonHeight)
	if bg < 145 {
		return false
	}
	dark := func(x, y int) bool { return int(strip[y*stripWidth+x]) < bg-42 }
	ink := 0
	for y := buttonY - stripY; y < buttonY-stripY+buttonHeight; y++ {
		for x := buttonX; x < buttonX+buttonWidth; x++ {
			if dark(x, y) {
				ink++
			}
		}
	}
	if ink > 45 {
		return false
	}
	// Match the outline of the selected left tile. Allow small variations
	// in border and icon widths between the two reader layouts.
	var bars [stripHeight]bool
	for y := 5; y < stripHeight-3; y++ {
		n := 0
		for x := 303; x < 365; x++ {
			if dark(x, y) {
				n++
			}
		}
		bars[y] = n >= 50
	}
	vertical := func(lo, hi, top, bottom int) bool {
		for x := lo; x <= hi; x++ {
			n := 0
			for y := top + 3; y < bottom-2; y++ {
				if dark(x, y) || dark(x+1, y) {
					n++
				}
			}
			if n*4 >= (bottom-top-5)*3 {
				return true
			}
		}
		return false
	}
	for y := 9; y <= 39; y++ {
		if !bars[y] {
			continue
		}
		for b := y + 31; b <= y+52 && b < stripHeight-3; b++ {
			if !bars[b] || !vertical(265, 299, y, b) || !vertical(371, 386, y, b) {
				continue
			}
			// Both sides of the glyph inside the tile must remain empty.
			clear, icon := 0, 0
			for j := y + 6; j < b-5; j++ {
				for i := 302; i < 366; i++ {
					if dark(i, j) {
						if i < 311 || i > 355 {
							clear++
						} else {
							icon++
						}
					}
				}
			}
			if clear < 30 && icon > 45 && icon < 900 {
				return true
			}
		}
	}
	return false
}

func footerImage(running bool) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, buttonWidth, buttonHeight))
	fg, bg := image.Black, image.White
	label := "Старт"
	if running {
		fg, bg = bg, fg
		label = "Стоп"
	}
	draw.Draw(img, img.Bounds().Inset(2), bg, image.Point{}, draw.Src)
	p := panel{}
	d := font.Drawer{Dst: img, Src: fg, Face: p.face(-25)}
	x := (buttonWidth - 26 - d.MeasureString(label).Ceil()) / 2
	if running {
		draw.Draw(img, image.Rect(x, 18, x+16, 34), fg, image.Point{}, draw.Src)
	} else {
		for i := 0; i < 16; i++ {
			h := 10 - i*10/16
			draw.Draw(img, image.Rect(x+i, 26-h, x+i+1, 26+h), fg, image.Point{}, draw.Src)
		}
	}
	d.Dot = fixed.P(x+26, 35)
	d.DrawString(label)
	return img
}
