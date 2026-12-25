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
	Format         string  `json:"format"`
	FPS            int     `json:"fps"`
	GifFPS         int     `json:"gifFps"`
	MaxSeconds     int     `json:"maxSeconds"`
	Cursor         bool    `json:"cursor"`
	Scale          int     `json:"scale"`
	Dither         float64 `json:"dither"`
	Delay          int     `json:"delay"`
	SystemAudio    bool    `json:"systemAudio"`
	Microphone     bool    `json:"microphone"`
	VideoQuality   float64 `json:"videoQuality"`
	VideoMinutes   int     `json:"videoMinutes"`
	PrintKey       bool    `json:"printKey"`
	ShotClipboard  bool    `json:"shotClipboard"`
	ShotSave       bool    `json:"shotSave"`
	OptimizeMB     float64 `json:"optimizeMB"`
	OptimizePx     int     `json:"optimizePx"`
	OptimizeDither float64 `json:"optimizeDither"`
	ImageMB        float64 `json:"imageMB"`
	ImagePx        int     `json:"imagePx"`
	ImageFormat    string  `json:"imageFormat"`
	AudioFormat    string  `json:"audioFormat"`
}

func defaultSettings() Settings {
	return Settings{
		OutputDir: defaultOutputDir(), Format: "mp4", FPS: 30, GifFPS: 30, MaxSeconds: 120, Cursor: true, Scale: 100, Dither: 0.55,
		SystemAudio: true, VideoQuality: 0.12, VideoMinutes: 60, PrintKey: true, ShotClipboard: true, ShotSave: true,
		OptimizeMB: 2, OptimizePx: 850, OptimizeDither: 0.55, ImageMB: 1, AudioFormat: "mp3",
	}
}

func (s *Settings) sanitize() {
	d := defaultSettings()
	if s.OutputDir == "" {
		s.OutputDir = d.OutputDir
	}
	if s.Format != "gif" {
		s.Format = "mp4"
	}
	s.FPS = min(max(s.FPS, 5), 60)
	s.GifFPS = min(max(s.GifFPS, 5), 50)
	if s.VideoQuality <= 0 {
		s.VideoQuality = d.VideoQuality
	}
	s.VideoQuality = min(max(s.VideoQuality, 0.04), 0.4)
	s.VideoMinutes = min(max(s.VideoMinutes, 1), 240)
	if s.ImageMB < 0 {
		s.ImageMB = 0
	}
	s.ImagePx = min(max(s.ImagePx, 0), 16384)
	if s.ImageFormat != "png" && s.ImageFormat != "jpeg" {
		s.ImageFormat = ""
	}
	if s.AudioFormat != "wav" && s.AudioFormat != "m4a" {
		s.AudioFormat = "mp3"
	}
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
