package main

import (
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"lookingglass/internal/api"
	"lookingglass/internal/server"
	"lookingglass/internal/studio"
	"lookingglass/web"
)

func main() {
	background := flag.Bool("background", false, "start in the tray without opening the window")
	flag.Parse()

	root := studio.DataRoot()
	studio.AdoptLegacyData(root)
	os.MkdirAll(root, 0o755)
	sessionPath := filepath.Join(root, "session.json")

	if !studio.AcquireSingleInstance() {
		var prev studio.Session
		if studio.ReadSession(sessionPath, &prev) {
			studio.OpenWindow(root, fmt.Sprintf("http://127.0.0.1:%d/?t=%s", prev.Port, prev.Token))
		}
		return
	}

	studio.Default = studio.NewApp(root)
	studio.Default.ClearTemp()

	tb := make([]byte, 16)
	rand.Read(tb)
	token := hex.EncodeToString(tb)

	mux := http.NewServeMux()
	api.Register(mux, token)
	files := http.FileServer(http.FS(web.Files))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".woff2") {
			w.Header().Set("Cache-Control", "public, max-age=31536000")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})

	ln, err := server.Listen()
	if err != nil {
		studio.Fatal("Não foi possível iniciar o servidor local:\n" + err.Error())
	}
	port := ln.Addr().(*net.TCPAddr).Port
	studio.WriteJSON(sessionPath, studio.Session{Port: port, Token: token})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)

	url := fmt.Sprintf("http://127.0.0.1:%d/?t=%s", port, token)
	if !*background {
		studio.OpenWindow(root, url)
	}
	studio.RunPlatform(func() { studio.OpenWindow(root, url) }, func() {
		os.Remove(sessionPath)
		studio.Default.ClearTemp()
	})
}
