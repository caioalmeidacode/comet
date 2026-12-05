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
	if d := os.Getenv("PERSEPHONE_DATA"); d != "" {
		return d
	}
	if runtime.GOOS == "windows" {
		if ad := os.Getenv("LOCALAPPDATA"); ad != "" {
			return filepath.Join(ad, "Persephone")
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".persephone")
	}
	return "persephone-data"
}

func AdoptLegacyData(root string) {
	if _, err := os.Stat(root); err == nil {
		return
	}
	old := filepath.Join(filepath.Dir(root), "Cyclicus")
	if runtime.GOOS != "windows" {
		old = filepath.Join(filepath.Dir(root), ".cyclicus")
	}
	if st, err := os.Stat(old); err == nil && st.IsDir() {
		os.Rename(old, root)
	}
}

func ReadSession(path string, s *Session) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return json.Unmarshal(b, s) == nil && s.Port > 0
}
