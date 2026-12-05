package gifs

import (
	"io"
	"math"
	"os"
	"path/filepath"

	"lookingglass/internal/pixels"
)

type OptimizeOptions struct {
	MaxBytes int64                         `json:"maxBytes"`
	MaxPx    int                           `json:"maxPx"`
	StartMs  int                           `json:"startMs"`
	EndMs    int                           `json:"endMs"`
	Dither   float64                       `json:"dither"`
	Colors   int                           `json:"colors"`
	Progress func(stage string, v float64) `json:"-"`
	Stop     func() bool                   `json:"-"`
}

type OptimizeResult struct {
	EncodeResult
	Step int  `json:"step"`
	Fits bool `json:"fits"`
}

type level struct{ step, colors int }

var levels = []level{{1, 255}, {1, 192}, {1, 128}, {2, 128}, {2, 96}, {3, 96}, {3, 64}, {4, 64}, {5, 48}, {6, 32}}

var widthFloors = []int{640, 480, 240}

const sampleFrames = 48

func trimRange(delays []int, startMs, endMs int) (int, int) {
	from, to := 0, len(delays)
	t := 0
	for i, d := range delays {
		begin := t
		t += d
		if startMs > 0 && t <= startMs {
			from = i + 1
		}
		if endMs > 0 && begin >= endMs {
			to = i
			break
		}
	}
	if from >= to {
		return 0, len(delays)
	}
	return from, to
}

func Optimize(src Source, dst string, o OptimizeOptions) (OptimizeResult, error) {
	report := func(stage string, v float64) {
		if o.Progress != nil {
			o.Progress(stage, v)
		}
	}
	sw, sh := src.Size()
	bw, _ := pixels.FitBox(sw, sh, o.MaxPx)
	from, to := trimRange(src.Delays(), o.StartMs, o.EndMs)
	maxColors := 255
	if o.Colors > 0 {
		maxColors = min(o.Colors, 255)
	}
	base := EncodeOptions{Dither: o.Dither, From: from, To: to, Stop: o.Stop}

	choice := level{1, maxColors}
	width := bw
	if o.MaxBytes > 0 {
		target := float64(o.MaxBytes) * 0.97
		found := false
		tries := 0
		for _, floor := range floors(bw) {
			for _, lv := range levels {
				if lv.colors > maxColors {
					continue
				}
				if lv.step > 1 && (to-from)/lv.step < 2 {
					continue
				}
				tries++
				report("search", math.Min(0.95, float64(tries)/20))
				w, err := fitWidth(src, base, lv, bw, floor, target)
				if err != nil {
					return OptimizeResult{}, err
				}
				if w > 0 {
					choice, width, found = lv, w, true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			last := levels[len(levels)-1]
			choice, width = level{last.step, min(last.colors, maxColors)}, min(bw, widthFloors[len(widthFloors)-1])
		}
	}

	tmp := dst + ".part"
	defer os.Remove(tmp)
	var res EncodeResult
	for attempt := 0; attempt < 6; attempt++ {
		opt := base
		opt.Width, opt.Step, opt.Colors = width, choice.step, choice.colors
		opt.Progress = func(v float64) { report("encode", v) }
		f, err := os.Create(tmp)
		if err != nil {
			return OptimizeResult{}, err
		}
		res, err = Encode(src, f, opt)
		f.Close()
		if err != nil {
			return OptimizeResult{}, err
		}
		if o.MaxBytes == 0 || float64(res.Bytes) <= float64(o.MaxBytes) || width <= widthFloors[len(widthFloors)-1] {
			break
		}
		width = max(widthFloors[len(widthFloors)-1], int(float64(width)*math.Sqrt(float64(o.MaxBytes)/float64(res.Bytes))*0.96))
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return OptimizeResult{}, err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return OptimizeResult{}, err
	}
	return OptimizeResult{EncodeResult: res, Step: choice.step, Fits: o.MaxBytes == 0 || res.Bytes <= o.MaxBytes}, nil
}

func floors(maxW int) []int {
	seen := map[int]bool{}
	var out []int
	for _, f := range widthFloors {
		f = min(f, maxW)
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

func fitWidth(src Source, base EncodeOptions, lv level, maxW, minW int, target float64) (int, error) {
	w := maxW
	for i := 0; i < 5; i++ {
		size, err := estimate(src, base, lv, w)
		if err != nil {
			return 0, err
		}
		if size <= target {
			return w, nil
		}
		if w <= minW {
			return 0, nil
		}
		w = max(minW, int(float64(w)*math.Sqrt(target/size)*0.97))
	}
	return 0, nil
}

func estimate(src Source, base EncodeOptions, lv level, width int) (float64, error) {
	opt := base
	opt.Width, opt.Step, opt.Colors = width, lv.step, lv.colors
	outCount := (base.To - base.From + lv.step - 1) / lv.step
	if outCount <= sampleFrames {
		res, err := Encode(src, io.Discard, opt)
		return float64(res.Bytes), err
	}
	span := sampleFrames * lv.step
	mid := base.From + (base.To-base.From-span)/2
	opt.From, opt.To = mid, mid+span
	res, err := Encode(src, io.Discard, opt)
	if err != nil {
		return 0, err
	}
	n := (span + lv.step - 1) / lv.step
	return float64(res.Bytes) * float64(outCount) / float64(n), nil
}
