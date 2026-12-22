package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"

	"github.com/theappfoundryco/catalyst/internal/kit"
)

// The app icon is a simple Kit on a night-navy tile, in the colours of internal/kit.
// The tile follows Apple's grid (824 of 1024, corner 185), and Kit fills the tile's 10% safe area by its longer side.
var (
	iconTop    = [3]float64{0x16, 0x30, 0x5A}
	iconBottom = [3]float64{0x0B, 0x1B, 0x33}
)

// iconKit is the Kit on the icon. It is kept here, plainer than the others, so that it still reads at 16 pixels.
var iconKit = []string{
	"..K.......K....",
	".KRK.....KRK...",
	".KKKKKKKKKKK...",
	".KKEKKKKKEKK..D",
	".KKEKKKKKEKK..D",
	"WKKKKKNKKKKKW.D",
	".KKKKKKKKKKK.DD",
	"..DD.....DD.DD.",
}

// iconSizes are the files an .iconset holds, by name and pixel size.
var iconSizes = []struct {
	name string
	px   int
}{
	{"icon_16x16", 16}, {"icon_16x16@2x", 32}, {"icon_32x32", 32}, {"icon_32x32@2x", 64},
	{"icon_128x128", 128}, {"icon_128x128@2x", 256}, {"icon_256x256", 256}, {"icon_256x256@2x", 512},
	{"icon_512x512", 512}, {"icon_512x512@2x", 1024},
}

// writeIconset fills dir with the icon at every size, for iconutil to pack into an .icns.
func writeIconset(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, s := range iconSizes {
		f, err := os.Create(filepath.Join(dir, s.name+".png"))
		if err != nil {
			return err
		}
		err = png.Encode(f, Icon(s.px))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Icon draws the icon at n by n pixels. Each pixel is sampled 4 by 4 times, so the tile's corners and Kit's edges stay
// smooth at 16 pixels as well as 1024.
func Icon(n int) *image.NRGBA {
	rows := iconKit
	minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
	for y, r := range rows {
		for x := 0; x < len(r); x++ {
			if r[x] != '.' {
				minX, minY = min(minX, x), min(minY, y)
				maxX, maxY = max(maxX, x), max(maxY, y)
			}
		}
	}
	w, h := float64(maxX-minX+1), float64(maxY-minY+1)
	scale := float64(n) / 1024
	tile, off, radius := 824*scale, 100*scale, 185*scale
	px := tile * 0.8 / math.Max(w, h) // the 10% safe area on each side leaves 80% for Kit's longer side
	kx, ky := off+(tile-w*px)/2, off+(tile-h*px)/2

	colorAt := func(x, y float64) (c [3]float64, a float64) {
		if !inRounded(x-off, y-off, tile, radius) {
			return c, 0
		}
		gx, gy := math.Floor((x-kx)/px), math.Floor((y-ky)/px)
		if gx >= 0 && gy >= 0 && gx < w && gy < h {
			if ch := rows[minY+int(gy)][minX+int(gx)]; ch != '.' {
				return hex(kit.Palette[ch]), 1
			}
		}
		f := (y - off) / tile
		for i := range c {
			c[i] = iconTop[i] + (iconBottom[i]-iconTop[i])*f
		}
		return c, 1
	}
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	const k = 4
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var sum [3]float64
			var cover float64
			for sy := 0; sy < k; sy++ {
				for sx := 0; sx < k; sx++ {
					c, a := colorAt(float64(x)+(float64(sx)+0.5)/k, float64(y)+(float64(sy)+0.5)/k)
					for i := range sum {
						sum[i] += c[i] * a
					}
					cover += a
				}
			}
			if cover == 0 {
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{uint8(sum[0]/cover + 0.5), uint8(sum[1]/cover + 0.5), uint8(sum[2]/cover + 0.5), uint8(cover/(k*k)*255 + 0.5)})
		}
	}
	return img
}

// inRounded says whether a point lies on a square of side s with corners of radius r, starting at the origin.
func inRounded(x, y, s, r float64) bool {
	if x < 0 || y < 0 || x >= s || y >= s {
		return false
	}
	cx, cy := math.Min(math.Max(x, r), s-r), math.Min(math.Max(y, r), s-r)
	return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r
}

// hex reads "#RRGGBB".
func hex(s string) [3]float64 {
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		panic(fmt.Sprintf("kit palette colour %q", s))
	}
	return [3]float64{float64(v >> 16), float64(v >> 8 & 0xff), float64(v & 0xff)}
}
