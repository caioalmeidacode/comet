package studio

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"persephone/internal/events"
	"persephone/internal/gifs"
)

type CaptureState struct {
	Phase    string  `json:"phase"`
	Elapsed  int     `json:"elapsed"`
	Frames   int     `json:"frames"`
	Progress float64 `json:"progress"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
}

type Job struct {
	ID       string               `json:"id"`
	Source   string               `json:"source"`
	Stage    string               `json:"stage"`
	Progress float64              `json:"progress"`
	Done     bool                 `json:"done"`
	Error    string               `json:"error,omitempty"`
	Item     *Item                `json:"item,omitempty"`
	Result   *gifs.OptimizeResult `json:"result,omitempty"`
	stop     *atomic.Bool
	emitted  time.Time
}

type App struct {
	root    string
	Store   *Store
	Lib     *Library
	mu      sync.Mutex
	capture CaptureState
	jobs    map[string]*Job
}

var Default *App

func NewApp(root string) *App {
	return &App{root: root, Store: openStore(root), Lib: openLibrary(root), capture: CaptureState{Phase: "idle"}, jobs: map[string]*Job{}}
}

func (a *App) TempDir() string {
	d := filepath.Join(a.root, "temp")
	os.MkdirAll(d, 0o755)
	return d
}

func (a *App) ClearTemp() {
	os.RemoveAll(filepath.Join(a.root, "temp"))
}

func (a *App) Capture() CaptureState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.capture
}

func (a *App) setCapture(c CaptureState) {
	a.mu.Lock()
	a.capture = c
	a.mu.Unlock()
	events.Default.Emit("capture", c)
}

func (a *App) Changed() {
	events.Default.Emit("library", a.Lib.List())
}

func timestampName(prefix, ext string) string {
	return fmt.Sprintf("%s %s.%s", prefix, time.Now().Format("2006-01-02 15.04.05"), ext)
}

func uniquePath(dir, name string) string {
	p := filepath.Join(dir, name)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return p
		}
		p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
	}
}

func (a *App) saveRecording(fs *gifs.Frames, progress func(float64)) (Item, error) {
	s := a.Store.Get()
	if err := os.MkdirAll(s.OutputDir, 0o755); err != nil {
		return Item{}, err
	}
	w, _ := fs.Size()
	path := uniquePath(s.OutputDir, timestampName("Persephone", "gif"))
	tmp := path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return Item{}, err
	}
	res, err := gifs.Encode(fs, f, gifs.EncodeOptions{Width: max(1, w*s.Scale/100), Colors: 255, Dither: s.Dither, Progress: progress})
	f.Close()
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
		return Item{}, err
	}
	it := Item{ID: RandomID(), Kind: "capture", Name: filepath.Base(path), Path: path, Width: res.Width, Height: res.Height,
		Frames: res.Frames, Duration: res.Duration, Bytes: res.Bytes, Colors: res.Colors, Created: time.Now().Unix()}
	a.Lib.Add(it)
	a.Changed()
	return it, nil
}

func (a *App) savePNG(img *image.RGBA) (Item, error) {
	s := a.Store.Get()
	if err := os.MkdirAll(s.OutputDir, 0o755); err != nil {
		return Item{}, err
	}
	path := uniquePath(s.OutputDir, timestampName("Persephone", "png"))
	f, err := os.Create(path)
	if err != nil {
		return Item{}, err
	}
	err = png.Encode(f, img)
	f.Close()
	if err != nil {
		os.Remove(path)
		return Item{}, err
	}
	st, _ := os.Stat(path)
	it := Item{ID: RandomID(), Kind: "png", Name: filepath.Base(path), Path: path, Width: img.Rect.Dx(), Height: img.Rect.Dy(), Frames: 1, Created: time.Now().Unix()}
	if st != nil {
		it.Bytes = st.Size()
	}
	a.Lib.Add(it)
	a.Changed()
	return it, nil
}

func (a *App) Jobs() []*Job {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]*Job, 0, len(a.jobs))
	for _, j := range a.jobs {
		out = append(out, j)
	}
	return out
}

func (a *App) emitJob(j *Job, force bool) {
	a.mu.Lock()
	if !force && time.Since(j.emitted) < 120*time.Millisecond {
		a.mu.Unlock()
		return
	}
	j.emitted = time.Now()
	snap := *j
	a.mu.Unlock()
	events.Default.Emit("job", &snap)
}

func (a *App) Optimize(srcPath, sourceID string, o gifs.OptimizeOptions) (*Job, error) {
	src, err := gifs.Open(srcPath)
	if err != nil {
		return nil, fmt.Errorf("não foi possível ler o GIF: %w", err)
	}
	j := &Job{ID: RandomID(), Source: sourceID, Stage: "load", stop: &atomic.Bool{}}
	a.mu.Lock()
	a.jobs[j.ID] = j
	a.mu.Unlock()
	go func() {
		o.Progress = func(stage string, v float64) {
			a.mu.Lock()
			j.Stage, j.Progress = stage, v
			a.mu.Unlock()
			a.emitJob(j, false)
		}
		o.Stop = j.stop.Load
		dir := a.Store.Get().OutputDir
		id := RandomID()
		dst := filepath.Join(dir, id+".gif")
		res, err := gifs.Optimize(src, dst, o)
		a.mu.Lock()
		j.Done = true
		if err != nil {
			j.Error = err.Error()
		} else {
			it := Item{ID: id, Kind: "optimized", Name: id + ".gif", Path: dst, Width: res.Width, Height: res.Height, Frames: res.Frames,
				Duration: res.Duration, Bytes: res.Bytes, Colors: res.Colors, Created: time.Now().Unix(), Source: sourceID}
			j.Item, j.Result = &it, &res
		}
		a.mu.Unlock()
		if j.Item != nil {
			a.Lib.Add(*j.Item)
			a.Changed()
		}
		a.emitJob(j, true)
		time.AfterFunc(10*time.Minute, func() {
			a.mu.Lock()
			delete(a.jobs, j.ID)
			a.mu.Unlock()
		})
	}()
	return j, nil
}

func (a *App) CancelJob(id string) {
	a.mu.Lock()
	j := a.jobs[id]
	a.mu.Unlock()
	if j != nil {
		j.stop.Store(true)
	}
}
