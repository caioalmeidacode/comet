package studio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"lookingglass/internal/gifs"
	"lookingglass/internal/images"
	"lookingglass/internal/video"
)

type OptimizeRequest struct {
	GIF   gifs.OptimizeOptions `json:"gif"`
	Image images.Options       `json:"image"`
}

type VideoRequest struct {
	Edit   video.Edit           `json:"edit"`
	Format string               `json:"format"`
	GIF    gifs.OptimizeOptions `json:"gif"`
}

func (a *App) Optimize(path, source, name, kind string, r OptimizeRequest) *Job {
	j := &Job{Source: source, Name: name, Kind: kind, Before: fileSize(path)}
	j.run = func(j *Job) (Item, error) {
		dir, err := a.outputDir()
		if err != nil {
			return Item{}, err
		}
		id := RandomID()
		if kind == "image" {
			o := r.Image
			o.Progress = func(v float64) { j.report(a, "encode", v) }
			o.Stop = j.canceled
			res, dst, err := images.Optimize(path, filepath.Join(dir, id), o)
			if err != nil {
				return Item{}, err
			}
			j.Fits = res.Fits
			switch {
			case res.Kept:
				j.Note = "já estava otimizada; mantida igual"
			case res.Format == "jpeg":
				j.Note = fmt.Sprintf("JPEG qualidade %d", res.Quality)
			case res.Colors > 0:
				j.Note = fmt.Sprintf("PNG com %d cores", res.Colors)
			default:
				j.Note = "PNG sem perdas"
			}
			return a.addItem(Item{Kind: "optimized", Path: dst, Width: res.Width, Height: res.Height, Frames: 1, Source: source}), nil
		}
		src, err := gifs.Open(path)
		if err != nil {
			return Item{}, fmt.Errorf("não foi possível ler o GIF: %w", err)
		}
		o := r.GIF
		o.Progress = func(stage string, v float64) { j.report(a, stage, v) }
		o.Stop = j.canceled
		dst := filepath.Join(dir, id+".gif")
		res, err := gifs.Optimize(src, dst, o)
		if err != nil {
			return Item{}, err
		}
		j.Fits = res.Fits
		j.Note = fmt.Sprintf("%d quadros · %d cores", res.Frames, res.Colors)
		if res.Step > 1 {
			j.Note += fmt.Sprintf(" · 1 a cada %d quadros", res.Step)
		}
		return a.addItem(Item{Kind: "optimized", Path: dst, Width: res.Width, Height: res.Height, Frames: res.Frames, Duration: res.Duration, Colors: res.Colors, Source: source}), nil
	}
	return a.enqueue(j)
}

func (a *App) ExportVideo(path, source, name string, r VideoRequest) *Job {
	j := &Job{Source: source, Name: name, Kind: "video", Before: fileSize(path)}
	j.run = func(j *Job) (Item, error) {
		dir, err := a.outputDir()
		if err != nil {
			return Item{}, err
		}
		if r.Format == "gif" {
			return a.videoToGIF(j, path, dir, name, source, r)
		}
		dst := uniquePath(dir, editedName(name, "mp4"))
		res, err := video.Export(path, dst, r.Edit, func(v float64) { j.report(a, "encode", v) }, j.canceled)
		if err != nil {
			return Item{}, err
		}
		j.Fits = true
		return a.addItem(Item{Kind: "edited", Path: dst, Width: res.Width, Height: res.Height, Duration: res.Duration, Source: source}), nil
	}
	return a.enqueue(j)
}

func (a *App) videoToGIF(j *Job, path, dir, name, source string, r VideoRequest) (Item, error) {
	tmp := filepath.Join(a.TempDir(), "frames-"+RandomID()+".bin")
	var store *gifs.Frames
	defer func() {
		if store != nil {
			store.Remove()
		}
	}()
	e := r.Edit
	if e.FPS <= 0 {
		e.FPS = 15
	}
	_, _, end, err := video.Frames(path, e, func(bgra []byte, w, h, ms int) error {
		if store == nil {
			s, err := gifs.NewFrames(tmp, w, h)
			if err != nil {
				return err
			}
			store = s
		}
		return store.Add(bgra, ms)
	}, func(v float64) { j.report(a, "decode", v*0.4) }, j.canceled)
	if err != nil {
		return Item{}, err
	}
	if store == nil {
		return Item{}, video.ErrEmpty
	}
	if err := store.Finish(int(end)); err != nil {
		return Item{}, err
	}
	if store.Count() < 1 {
		return Item{}, video.ErrEmpty
	}
	o := r.GIF
	o.Progress = func(stage string, v float64) { j.report(a, stage, 0.4+0.6*v) }
	o.Stop = j.canceled
	dst := uniquePath(dir, editedName(name, "gif"))
	res, err := gifs.Optimize(store, dst, o)
	if err != nil {
		return Item{}, err
	}
	j.Fits = res.Fits
	j.Note = fmt.Sprintf("%d quadros · %d cores", res.Frames, res.Colors)
	return a.addItem(Item{Kind: "edited", Path: dst, Width: res.Width, Height: res.Height, Frames: res.Frames, Duration: res.Duration, Colors: res.Colors, Source: source}), nil
}

func (a *App) ExportTrack(id, format string) (*Job, error) {
	t, ok := a.Track(id)
	if !ok {
		return nil, errors.New("o áudio foi fechado")
	}
	format = strings.ToLower(format)
	if format != "wav" && format != "m4a" {
		format = "mp3"
	}
	clip := t.Project.Snapshot()
	j := &Job{Source: id, Name: t.Name, Kind: "audio", Before: fileSize(t.Path)}
	j.run = func(j *Job) (Item, error) {
		dir, err := a.outputDir()
		if err != nil {
			return Item{}, err
		}
		dst := uniquePath(dir, editedName(t.Name, format))
		if err := encodeClip(clip, dst, format, func(v float64) { j.report(a, "encode", v) }); err != nil {
			os.Remove(dst)
			return Item{}, err
		}
		j.Fits = true
		return a.addItem(Item{Kind: "audio", Path: dst, Duration: clip.Frames() * 1000 / clip.Rate, Source: t.Source}), nil
	}
	return a.enqueue(j), nil
}
