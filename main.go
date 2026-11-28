package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const appVersion = "1.0.0-alpha.1"

//go:embed web
var webFS embed.FS

type session struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

func dataRoot() string {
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

func main() {
	background := flag.Bool("background", false, "start in the tray without opening the window")
	flag.Parse()

	root := dataRoot()
	os.MkdirAll(root, 0o755)
	sessionPath := filepath.Join(root, "session.json")

	if !acquireSingleInstance() {
		var prev session
		if readSession(sessionPath, &prev) {
			openWindow(root, fmt.Sprintf("http://127.0.0.1:%d/?t=%s", prev.Port, prev.Token))
		}
		return
	}

	app = newApp(root)
	app.clearTemp()

	tb := make([]byte, 16)
	rand.Read(tb)
	token := hex.EncodeToString(tb)

	mux := http.NewServeMux()
	registerAPI(mux, token)
	sub, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(sub))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".woff2") {
			w.Header().Set("Cache-Control", "public, max-age=31536000")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})

	ln, err := listenLocal()
	if err != nil {
		fatal("Não foi possível iniciar o servidor local:\n" + err.Error())
	}
	port := ln.Addr().(*net.TCPAddr).Port
	writeJSON(sessionPath, session{Port: port, Token: token})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)

	url := fmt.Sprintf("http://127.0.0.1:%d/?t=%s", port, token)
	if !*background {
		openWindow(root, url)
	}
	runPlatform(func() { openWindow(root, url) }, func() {
		os.Remove(sessionPath)
		app.clearTemp()
	})
}

func readSession(path string, s *session) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return json.Unmarshal(b, s) == nil && s.Port > 0
}

func listenLocal() (net.Listener, error) {
	for _, p := range []int{47660, 47661, 47662} {
		if ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
			return ln, nil
		}
	}
	return net.Listen("tcp", "127.0.0.1:0")
}
