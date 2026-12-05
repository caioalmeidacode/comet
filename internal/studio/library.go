package studio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type Item struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Frames   int    `json:"frames"`
	Duration int    `json:"duration"`
	Bytes    int64  `json:"bytes"`
	Colors   int    `json:"colors"`
	Created  int64  `json:"created"`
	Source   string `json:"source,omitempty"`
	Type     string `json:"type"`
	Note     string `json:"note,omitempty"`
}

func TypeOf(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".gif":
		return "gif"
	case ".png", ".jpg", ".jpeg":
		return "image"
	case ".mp4", ".mov", ".m4v", ".mkv", ".avi", ".wmv", ".webm":
		return "video"
	case ".mp3", ".wav", ".m4a", ".aac", ".flac", ".ogg", ".wma", ".opus":
		return "audio"
	}
	return "file"
}

type Library struct {
	mu    sync.Mutex
	path  string
	items []Item
}

func openLibrary(root string) *Library {
	l := &Library{path: filepath.Join(root, "library.json")}
	if b, err := os.ReadFile(l.path); err == nil {
		json.Unmarshal(b, &l.items)
	}
	for i := range l.items {
		if l.items[i].Type == "" {
			l.items[i].Type = TypeOf(l.items[i].Path)
		}
	}
	return l
}

func (l *Library) List() []Item {
	l.mu.Lock()
	defer l.mu.Unlock()
	kept := l.items[:0]
	for _, it := range l.items {
		if _, err := os.Stat(it.Path); err == nil {
			kept = append(kept, it)
		}
	}
	l.items = kept
	out := append([]Item{}, kept...)
	sort.Slice(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	return out
}

func (l *Library) Get(id string) (Item, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, it := range l.items {
		if it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

func (l *Library) Add(it Item) {
	if it.Type == "" {
		it.Type = TypeOf(it.Path)
	}
	l.mu.Lock()
	l.items = append(l.items, it)
	WriteJSON(l.path, l.items)
	l.mu.Unlock()
}

func (l *Library) Remove(id string) (Item, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, it := range l.items {
		if it.ID == id {
			l.items = append(l.items[:i], l.items[i+1:]...)
			WriteJSON(l.path, l.items)
			return it, true
		}
	}
	return Item{}, false
}
