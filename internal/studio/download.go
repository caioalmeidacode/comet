package studio

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"comet/internal/events"
	"comet/internal/fetch"
	"comet/internal/media"
)

type SetupState struct {
	Stage    string  `json:"stage"`
	Progress float64 `json:"progress"`
	Done     bool    `json:"done"`
	Error    string  `json:"error,omitempty"`
}

func (a *App) setupTools(ctx context.Context) error {
	if a.Tools.Ready() {
		return a.Tools.Ensure(ctx, nil)
	}
	last := time.Time{}
	err := a.Tools.Ensure(ctx, func(stage string, v float64) {
		if v < 1 && time.Since(last) < 150*time.Millisecond {
			return
		}
		last = time.Now()
		events.Default.Emit("setup", SetupState{Stage: stage, Progress: v})
	})
	st := SetupState{Done: true}
	if err != nil {
		st.Error = err.Error()
	}
	events.Default.Emit("setup", st)
	return err
}

func (a *App) ProbeLink(ctx context.Context, link string) (fetch.Info, error) {
	if err := a.setupTools(ctx); err != nil {
		return fetch.Info{}, err
	}
	return a.Tools.Probe(ctx, link)
}

func (a *App) Download(r fetch.Request, title string) *Job {
	kind := "video"
	if r.Audio {
		kind = "audio"
	}
	j := &Job{Source: r.URL, Name: title, Kind: "download", Note: kind}
	j.run = func(j *Job) (Item, error) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			for ctx.Err() == nil {
				if j.canceled() {
					cancel()
					return
				}
				time.Sleep(200 * time.Millisecond)
			}
		}()
		j.report(a, "setup", 0)
		if err := a.setupTools(ctx); err != nil {
			return Item{}, cancelErr(ctx, err)
		}
		dir, err := a.outputDir()
		if err != nil {
			return Item{}, err
		}
		tmp := filepath.Join(a.TempDir(), "download-"+j.ID)
		if err := os.MkdirAll(tmp, 0o755); err != nil {
			return Item{}, err
		}
		defer os.RemoveAll(tmp)
		j.report(a, "probe", 0)
		files, err := a.Tools.Download(ctx, r, tmp, func(stage string, v float64) { j.report(a, stage, v) })
		if err != nil {
			return Item{}, cancelErr(ctx, err)
		}
		var first Item
		for i, f := range files {
			dst := uniquePath(dir, filepath.Base(f))
			if err := moveFile(f, dst); err != nil {
				return Item{}, err
			}
			it := Item{Kind: "download", Path: dst, Source: r.URL, Type: TypeOf(dst)}
			if info, err := media.Probe(dst); err == nil {
				it.Width, it.Height, it.Duration = info.Width, info.Height, int(info.Ms)
			}
			it = a.addItem(it)
			if i == 0 {
				first = it
			}
		}
		j.Fits, j.Note = true, ""
		return first, nil
	}
	return a.enqueueOn(a.fetches, j)
}

func cancelErr(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return errors.New("cancelado")
	}
	return err
}

func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dst)
		return err
	}
	in.Close()
	return os.Remove(src)
}
