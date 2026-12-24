package books

import (
	"bytes"
	"image"
	ink "image/color"
	"image/draw"
	"image/jpeg"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// slipPhoto draws a receipt lying on a workbench, for the example.
func slipPhoto(lines []string) ([]byte, error) {
	const w, left, top, step = 760, 130, 150, 38
	h := top + len(lines)*step + 160
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w { // boards, with a little grain
			g := uint8((x*7+y/9*13)%17) + uint8(y/7%5) //nolint:gosec // small on purpose
			c := ink.RGBA{150 + g, 110 + g, 74 + g/2, 255}
			if x%190 < 3 {
				c = ink.RGBA{96, 68, 44, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	paper := image.Rect(left-60, 60, w-70, h-60)
	for i := range 18 { // its shadow
		draw.Draw(img, paper.Add(image.Pt(4, 8)).Inset(i-14), &image.Uniform{ink.RGBA{0, 0, 0, 7}}, image.Point{}, draw.Over)
	}
	for y := paper.Min.Y; y < paper.Max.Y; y++ {
		for x := paper.Min.X; x < paper.Max.X; x++ {
			if edge := min(y-paper.Min.Y, paper.Max.Y-1-y); edge < 8 && x/8%2 == 0 && edge < 8-x%8 {
				continue // torn off
			}
			v := uint8(246 - (x-paper.Min.X)*14/paper.Dx()) //nolint:gosec // 232 to 246
			img.SetRGBA(x, y, ink.RGBA{v, v, v - 5, 255})
		}
	}
	f, err := opentype.Parse(gomono.TTF)
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 27, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}
	d := font.Drawer{Dst: img, Src: &image.Uniform{ink.RGBA{52, 50, 60, 255}}, Face: face}
	for i, l := range lines {
		d.Dot = fixed.P(left-24, top+i*step)
		d.DrawString(l)
	}
	var out bytes.Buffer
	err = jpeg.Encode(&out, img, &jpeg.Options{Quality: 82})
	return out.Bytes(), err
}
