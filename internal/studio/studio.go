package studio

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"comet/internal/events"
	"comet/internal/fetch"
	"comet/internal/gifs"
)

type CaptureState struct {
	Phase    string  `json:"phase"`
	Format   string  `json:"format"`
	Elapsed  int     `json:"elapsed"`
	Frames   int     `json:"frames"`
	Progress float64 `json:"progress"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Audio    bool    `json:"audio"`
}

type Job struct {
	ID       string  `json:"id"`
	Source   string  `json:"source"`
	Name     string  `json:"name"`
	Kind     string  `json:"kind"`
	Stage    string  `json:"stage"`
	Progress float64 `json:"progress"`
	Done     bool    `json:"done"`
	Error    string  `json:"error,omitempty"`
	Item     *Item   `json:"item,omitempty"`
	Fits     bool    `json:"fits"`
	Note     string  `json:"note,omitempty"`
	Before   int64   `json:"before"`
	Created  int64   `json:"created"`
	stop     *atomic.Bool
	emitted  time.Time
	run      func(j *Job) (Item, error)
}

type App struct {
	root    string
	Store   *Store
	Lib     *Library
	mu      sync.Mutex
	capture CaptureState
	jobs    map[string]*Job
	queue   chan *Job
	fetches chan *Job
	tracks  map[string]*Track
	Tools   *fetch.Tools
}

var Default *App

func NewApp(root string) *App {
	a := &App{root: root, Store: openStore(root), Lib: openLibrary(root), capture: CaptureState{Phase: "idle"}, jobs: map[string]*Job{}, queue: make(chan *Job, 512), fetches: make(chan *Job, 4096), tracks: map[string]*Track{}, Tools: fetch.New(filepath.Join(root, "tools"))}
	go a.work(a.queue)
	go a.work(a.fetches)
	return a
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

func (a *App) outputDir() (string, error) {
	dir := a.Store.Get().OutputDir
	return dir, os.MkdirAll(dir, 0o755)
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

func editedName(name, ext string) string {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	if base == "" {
		base = "Comet"
	}
	return base + " editado." + ext
}

func fileSize(path string) int64 {
	if st, err := os.Stat(path); err == nil {
		return st.Size()
	}
	return 0
}

func (a *App) addItem(it Item) Item {
	it.ID = RandomID()
	it.Name = filepath.Base(it.Path)
	it.Bytes = fileSize(it.Path)
	it.Created = time.Now().Unix()
	a.Lib.Add(it)
	a.Changed()
	return it
}

func (a *App) saveRecording(fs *gifs.Frames, progress func(float64)) (Item, error) {
	s := a.Store.Get()
	dir, err := a.outputDir()
	if err != nil {
		return Item{}, err
	}
	w, _ := fs.Size()
	path := uniquePath(dir, timestampName("Comet", "gif"))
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
	return a.addItem(Item{Kind: "capture", Path: path, Width: res.Width, Height: res.Height, Frames: res.Frames, Duration: res.Duration, Colors: res.Colors}), nil
}

func (a *App) saveShot(img *image.RGBA) (Item, error) {
	dir, err := a.outputDir()
	if err != nil {
		return Item{}, err
	}
	path := uniquePath(dir, timestampName("Print", "png"))
	f, err := os.Create(path)
	if err != nil {
		return Item{}, err
	}
	err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(f, img)
	f.Close()
	if err != nil {
		os.Remove(path)
		return Item{}, err
	}
	return a.addItem(Item{Kind: "shot", Path: path, Width: img.Rect.Dx(), Height: img.Rect.Dy(), Frames: 1}), nil
}

func (a *App) Jobs() []*Job {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]*Job, 0, len(a.jobs))
	for _, j := range a.jobs {
		snap := *j
		out = append(out, &snap)
	}
	sort.Slice(out, func(i, k int) bool { return out[i].Created < out[k].Created })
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

func (a *App) enqueue(j *Job) *Job { return a.enqueueOn(a.queue, j) }

func (a *App) enqueueOn(q chan *Job, j *Job) *Job {
	j.ID, j.Stage, j.stop, j.Created = RandomID(), "queued", &atomic.Bool{}, time.Now().UnixNano()
	a.mu.Lock()
	a.jobs[j.ID] = j
	a.mu.Unlock()
	q <- j
	a.emitJob(j, true)
	snap := *j
	return &snap
}

func (j *Job) report(a *App, stage string, v float64) {
	a.mu.Lock()
	j.Stage, j.Progress = stage, v
	a.mu.Unlock()
	a.emitJob(j, false)
}

func (j *Job) canceled() bool { return j.stop.Load() }

func (a *App) work(q chan *Job) {
	for j := range q {
		if j.canceled() {
			a.finishJob(j, Item{}, fmt.Errorf("cancelado"))
			continue
		}
		j.report(a, "start", 0)
		var it Item
		err := func() (err error) {
			defer func() {
				if p := recover(); p != nil {
					err = fmt.Errorf("falha inesperada: %v", p)
				}
			}()
			it, err = j.run(j)
			return err
		}()
		a.finishJob(j, it, err)
	}
}

func (a *App) finishJob(j *Job, it Item, err error) {
	a.mu.Lock()
	j.Done, j.Progress = true, 1
	if err != nil {
		j.Error = err.Error()
	} else if it.Path != "" {
		j.Item = &it
	}
	a.mu.Unlock()
	a.emitJob(j, true)
	time.AfterFunc(30*time.Minute, func() {
		a.mu.Lock()
		delete(a.jobs, j.ID)
		a.mu.Unlock()
	})
}

func (a *App) CancelJob(id string) {
	a.mu.Lock()
	j := a.jobs[id]
	a.mu.Unlock()
	if j != nil {
		j.stop.Store(true)
	}
}

func (a *App) ClearJobs() {
	a.mu.Lock()
	for id, j := range a.jobs {
		if j.Done {
			delete(a.jobs, id)
		}
	}
	a.mu.Unlock()
	events.Default.Emit("jobs", a.Jobs())
}
