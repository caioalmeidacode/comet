package studio

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type Settings struct {
	OutputDir      string  `json:"outputDir"`
	FPS            int     `json:"fps"`
	MaxSeconds     int     `json:"maxSeconds"`
	Cursor         bool    `json:"cursor"`
	Scale          int     `json:"scale"`
	Dither         float64 `json:"dither"`
	Delay          int     `json:"delay"`
	OptimizeMB     float64 `json:"optimizeMB"`
	OptimizePx     int     `json:"optimizePx"`
	OptimizeDither float64 `json:"optimizeDither"`
}

func defaultSettings() Settings {
	return Settings{
		OutputDir: defaultOutputDir(), FPS: 30, MaxSeconds: 120, Cursor: true, Scale: 100, Dither: 0.55,
		OptimizeMB: 2, OptimizePx: 850, OptimizeDither: 0.55,
	}
}

func (s *Settings) sanitize() {
	d := defaultSettings()
	if s.OutputDir == "" {
		s.OutputDir = d.OutputDir
	}
	s.FPS = min(max(s.FPS, 5), 50)
	s.MaxSeconds = min(max(s.MaxSeconds, 5), 600)
	s.Scale = min(max(s.Scale, 20), 100)
	s.Dither = min(max(s.Dither, 0), 1)
	s.Delay = min(max(s.Delay, 0), 10)
	if s.OptimizeMB < 0 {
		s.OptimizeMB = 0
	}
	s.OptimizePx = min(max(s.OptimizePx, 0), 8192)
	s.OptimizeDither = min(max(s.OptimizeDither, 0), 1)
}

type Store struct {
	mu   sync.Mutex
	path string
	s    Settings
}

func openStore(root string) *Store {
	st := &Store{path: filepath.Join(root, "settings.json"), s: defaultSettings()}
	if b, err := os.ReadFile(st.path); err == nil {
		json.Unmarshal(b, &st.s)
	}
	st.s.sanitize()
	WriteJSON(st.path, st.s)
	return st
}

func (st *Store) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.s
}

func (st *Store) Set(s Settings) Settings {
	s.sanitize()
	st.mu.Lock()
	st.s = s
	st.mu.Unlock()
	WriteJSON(st.path, s)
	return s
}

func WriteJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

const idAlphabet = "abcdefghijkmnpqrstuvwxyz23456789"

func RandomID() string {
	b := make([]byte, 10)
	rand.Read(b)
	for i := range b {
		b[i] = idAlphabet[int(b[i])%len(idAlphabet)]
	}
	return string(b)
}
