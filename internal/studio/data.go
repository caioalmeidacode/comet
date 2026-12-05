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
	if d := os.Getenv("COMET_DATA"); d != "" {
		return d
	}
	if runtime.GOOS == "windows" {
		if ad := os.Getenv("LOCALAPPDATA"); ad != "" {
			return filepath.Join(ad, "Comet")
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".comet")
	}
	return "comet-data"
}

func AdoptLegacyData(root string) {
	if _, err := os.Stat(root); err == nil {
		return
	}
	names := []string{"Mercury", "Looking Glass", "Persephone", "Cyclicus"}
	if runtime.GOOS != "windows" {
		names = []string{".mercury", ".looking-glass", ".persephone", ".cyclicus"}
	}
	for _, n := range names {
		old := filepath.Join(filepath.Dir(root), n)
		if st, err := os.Stat(old); err == nil && st.IsDir() {
			os.Rename(old, root)
			return
		}
	}
}

func ReadSession(path string, s *Session) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return json.Unmarshal(b, s) == nil && s.Port > 0
}
