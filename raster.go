package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
)

func loadPNG(path string, width int, dither, invert bool, order string) ([][]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 100000000 {
		return nil, fmt.Errorf("PNG exceeds 100 million pixel limit")
	}
	height := int((int64(cfg.Height)*int64(width) + int64(cfg.Width)/2) / int64(cfg.Width))
	if height < 1 {
		height = 1
	}
	if height > 200000 {
		return nil, fmt.Errorf("resized receipt exceeds 200000 rows")
	}
	if _, err = f.Seek(0, 0); err != nil {
		return nil, err
	}
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	return raster(img, width, height, dither, invert, order), nil
}

func raster(img image.Image, width, height int, dither, invert bool, order string) [][]byte {
	bounds := img.Bounds()
	rows := make([][]byte, height)
	current, next := make([]float64, width+2), make([]float64, width+2)
	for y := 0; y < height; y++ {
		row := make([]byte, width/8)
		for x := 0; x < width; x++ {
			// Nearest-neighbor scaling preserves hard edges in monochrome receipts.
			r, g, b, a := img.At(bounds.Min.X+x*bounds.Dx()/width, bounds.Min.Y+y*bounds.Dy()/height).RGBA()
			// RGBA is premultiplied; composite transparency on white paper.
			lum := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b) + float64(65535-a)) / 257
			if dither {
				lum += current[x+1]
			}
			black := lum < 128
			if dither {
				target := 255.0
				if black {
					target = 0
				}
				e := lum - target
				current[x+2] += e * 7 / 16
				next[x] += e * 3 / 16
				next[x+1] += e * 5 / 16
				next[x+2] += e / 16
			}
			if black != invert {
				bit := uint(x % 8)
				if order == "msb" {
					bit = 7 - bit
				}
				row[x/8] |= 1 << bit
			}
		}
		rows[y] = row
		current, next = next, current
		clear(next)
	}
	return rows
}
