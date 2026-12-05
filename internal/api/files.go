package api

import (
	"errors"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"lookingglass/internal/gifs"
	"lookingglass/internal/images"
	"lookingglass/internal/media"
	"lookingglass/internal/studio"
)

type File struct {
	Token    string  `json:"token"`
	Name     string  `json:"name"`
	Path     string  `json:"-"`
	Type     string  `json:"type"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Frames   int     `json:"frames"`
	Duration int     `json:"duration"`
	Bytes    int64   `json:"bytes"`
	Format   string  `json:"format,omitempty"`
	Audio    bool    `json:"audio"`
	Video    bool    `json:"video"`
	FPS      float64 `json:"fps,omitempty"`
}

var uploads = struct {
	sync.Mutex
	m map[string]File
}{m: map[string]File{}}

var errUnknownFile = errors.New("esse tipo de arquivo não é suportado")

func isGIF(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	_, err = gif.DecodeConfig(f)
	return err == nil
}

func inspect(path string) (File, error) {
	u := File{Path: path, Name: filepath.Base(path)}
	if st, err := os.Stat(path); err == nil {
		u.Bytes = st.Size()
	}
	if isGIF(path) {
		src, err := gifs.Open(path)
		if err != nil {
			return File{}, errors.New("GIF ilegível: " + err.Error())
		}
		u.Frames = src.Count()
		u.Width, u.Height = src.Size()
		for _, d := range src.Delays() {
			u.Duration += d
		}
		u.Type, u.Format = "gif", "gif"
		if u.Frames < 2 {
			u.Type = "image"
		}
		return u, nil
	}
	if info, err := images.Inspect(path); err == nil {
		u.Type, u.Width, u.Height, u.Frames, u.Format = "image", info.Width, info.Height, 1, info.Format
		return u, nil
	}
	info, err := media.Probe(path)
	if err != nil {
		if errors.Is(err, media.ErrUnsupported) {
			return File{}, err
		}
		return File{}, errUnknownFile
	}
	u.Audio, u.Video, u.Duration, u.FPS = info.Audio, info.Video, int(info.Ms), info.FPS
	u.Width, u.Height = info.Width, info.Height
	u.Type = "audio"
	if info.Video {
		u.Type = "video"
	}
	return u, nil
}

func register(u File) File {
	uploads.Lock()
	uploads.m[u.Token] = u
	uploads.Unlock()
	return u
}

func resolve(id string) (File, bool) {
	if it, ok := studio.Default.Lib.Get(id); ok {
		return File{Token: it.ID, Name: it.Name, Path: it.Path, Type: it.Type, Width: it.Width, Height: it.Height, Frames: it.Frames, Duration: it.Duration, Bytes: it.Bytes}, true
	}
	uploads.Lock()
	defer uploads.Unlock()
	u, ok := uploads.m[id]
	return u, ok
}

func safeExt(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if len(ext) > 6 || strings.ContainsAny(ext, `\/:*?"<>|`) {
		return ".bin"
	}
	return ext
}
