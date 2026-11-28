package main

import (
	"image"
	"image/draw"
	"image/gif"
	"os"
)

type gifSource struct {
	g      *gif.GIF
	w, h   int
	delays []int
}

func openGIF(path string) (*gifSource, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		return nil, err
	}
	if len(g.Image) == 0 {
		return nil, errEmpty
	}
	s := &gifSource{g: g, w: g.Config.Width, h: g.Config.Height}
	if s.w == 0 || s.h == 0 {
		b := g.Image[0].Bounds()
		s.w, s.h = b.Max.X, b.Max.Y
	}
	for i := range g.Image {
		d := 10
		if i < len(g.Delay) {
			d = g.Delay[i]
		}
		if d < 2 {
			d = 10
		}
		s.delays = append(s.delays, d*10)
	}
	return s, nil
}

func (s *gifSource) Size() (int, int) { return s.w, s.h }

func (s *gifSource) Count() int { return len(s.g.Image) }

func (s *gifSource) Delays() []int { return s.delays }

func (s *gifSource) Each(from, to int, fn func(i int, img *image.RGBA, ms int) error) error {
	canvas := image.NewRGBA(image.Rect(0, 0, s.w, s.h))
	fillOpaque(canvas, canvas.Rect)
	var saved *image.RGBA
	for i, fr := range s.g.Image {
		if i >= to {
			break
		}
		disposal := byte(0)
		if i < len(s.g.Disposal) {
			disposal = s.g.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			saved = cloneRGBA(canvas)
		}
		draw.Draw(canvas, fr.Bounds(), fr, fr.Bounds().Min, draw.Over)
		if i >= from {
			if err := fn(i, canvas, s.delays[i]); err != nil {
				return err
			}
		}
		switch disposal {
		case gif.DisposalBackground:
			fillOpaque(canvas, fr.Bounds())
		case gif.DisposalPrevious:
			if saved != nil {
				copy(canvas.Pix, saved.Pix)
			}
		}
	}
	return nil
}

func fillOpaque(img *image.RGBA, r image.Rectangle) {
	r = r.Intersect(img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := img.Pix[y*img.Stride+r.Min.X*4 : y*img.Stride+r.Max.X*4]
		for k := 0; k < len(row); k += 4 {
			row[k], row[k+1], row[k+2], row[k+3] = 0, 0, 0, 255
		}
	}
}
