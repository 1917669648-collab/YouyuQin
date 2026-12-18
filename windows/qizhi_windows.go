package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/draw"
	"image/png"
	"math"
)

//go:embed qizhi.png
var qizhiPNG []byte

const qizhiName = "祁栀"

func (p preferences) qizhiArt() bool {
	return !p.Background && themes[p.Theme] == qizhiName
}

func blendRGB(a, b uint32, f float64) uint32 {
	if f <= 0 {
		return a
	}
	if f >= 1 {
		return b
	}
	w := uint32(f * 256)
	return ((((a&0xff00ff)*(256-w) + (b&0xff00ff)*w) >> 8) & 0xff00ff) | ((((a&0xff00)*(256-w) + (b&0xff00)*w) >> 8) & 0xff00)
}

// Render the supplied wide scene in two areas. Keep the entire instrument and
// the rabbit within the portrait column; use the sky as a quiet list backdrop.
func qizhiScene() surface {
	src, err := png.Decode(bytes.NewReader(qizhiPNG))
	if err != nil {
		panic(err)
	}
	w, h := px(clientWidth), px(600)
	s := bitmap(w, h)
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	// Subpixel sampling keeps the thin glasses and instrument strings legible.
	pixels := image.NewRGBA(src.Bounds())
	draw.Draw(pixels, pixels.Bounds(), src, image.Point{}, draw.Src)
	at := func(x, y int) uint32 { v := pixels.RGBAAt(x, y); return uint32(v.R)<<16 | uint32(v.G)<<8 | uint32(v.B) }
	sample := func(x, y float64) uint32 {
		ix, iy := int(x), int(y)
		dx, dy := x-float64(ix), y-float64(iy)
		return blendRGB(blendRGB(at(ix, iy), at(ix+1, iy), dx), blendRGB(at(ix, iy+1), at(ix+1, iy+1), dx), dy)
	}
	for y := 0; y < h; y++ {
		v := float64(y) * 600 / float64(h)
		dusk := blendRGB(0x43385e, 0x262441, (v-490)/110)
		fade := max(0.0, min(1.0, (v-469)/81))
		fade = fade * fade * (3 - 2*fade)
		for x := 0; x < w; x++ {
			u := float64(x) * clientWidth / float64(w)
			if x < px(portraitWidth) {
				col := dusk
				if fade < 1 {
					sx := (u + 82) * float64(sh) / 553
					sy := v * float64(sh) / 553
					col = blendRGB(sample(sx, sy), dusk, fade)
				}
				s.data[y*w+x] = col
			} else {
				base := blendRGB(0xe5eeff, 0xfffaf4, v/330)
				sky := sample(float64(sw)*(.59+.408*(u-portraitWidth)/560), float64(sh)*(.10+.83*v/600))
				s.data[y*w+x] = blendRGB(base, sky, .023+.12*math.Exp(-v/75)+.05*math.Exp((v-600)/70))
			}
		}
	}
	return s
}
