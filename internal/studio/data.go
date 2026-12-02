package studio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

type Session struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

func DataRoot() string {
	if d := os.Getenv("CYCLICUS_DATA"); d != "" {
		return d
	}
	if runtime.GOOS == "windows" {
		if ad := os.Getenv("LOCALAPPDATA"); ad != "" {
			return filepath.Join(ad, "Cyclicus")
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".cyclicus")
	}
	return "cyclicus-data"
}

func ReadSession(path string, s *Session) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return json.Unmarshal(b, s) == nil && s.Port > 0
}
