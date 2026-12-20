package http

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

const (
	ogWidth  = 1200
	ogHeight = 630
)

// renderOGImage nakreslí kartu 1200×630 s „11:11“ sedmisegmentovými
// číslicemi. Bez fontů a bez externích souborů.
func renderOGImage() []byte {
	bg := color.RGBA{0x1b, 0x1f, 0x3b, 0xff}
	fg := color.RGBA{0xff, 0xd2, 0x3f, 0xff}
	img := image.NewRGBA(image.Rect(0, 0, ogWidth, ogHeight))
	draw.Draw(img, img.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)

	rect := func(x, y, w, h int) {
		draw.Draw(img, image.Rect(x, y, x+w, y+h), &image.Uniform{fg}, image.Point{}, draw.Src)
	}
	const (
		digitW = 150
		digitH = 300
		thick  = 40
		gap    = 50
		colonW = 60
	)
	total := 4*digitW + 4*gap + colonW
	x := (ogWidth - total) / 2
	y := (ogHeight - digitH) / 2

	// „1“ = pravé horní a pravé dolní svislé segmenty (jedna dlouhá tyč).
	one := func(x int) { rect(x+digitW-thick, y, thick, digitH) }

	one(x)
	x += digitW + gap
	one(x)
	x += digitW + gap
	// dvojtečka
	rect(x+(colonW-thick)/2, y+digitH/3-thick/2, thick, thick)
	rect(x+(colonW-thick)/2, y+2*digitH/3-thick/2, thick, thick)
	x += colonW + gap
	one(x)
	x += digitW + gap
	one(x)

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err) // kódování do paměti nemůže selhat
	}
	return buf.Bytes()
}
