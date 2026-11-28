package main

import (
	"encoding/json"
	"fmt"
	"image/gif"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Upload struct {
	Token    string `json:"token"`
	Name     string `json:"name"`
	Path     string `json:"-"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Frames   int    `json:"frames"`
	Duration int    `json:"duration"`
	Bytes    int64  `json:"bytes"`
}

var uploads = struct {
	sync.Mutex
	m map[string]Upload
}{m: map[string]Upload{}}

type StateView struct {
	Version  string       `json:"version"`
	Settings Settings     `json:"settings"`
	Library  []Item       `json:"library"`
	Capture  CaptureState `json:"capture"`
	Jobs     []*Job       `json:"jobs"`
	Hotkey   string       `json:"hotkey"`
}

func inspect(path string) (Upload, error) {
	src, err := openGIF(path)
	if err != nil {
		return Upload{}, err
	}
	u := Upload{Path: path, Frames: src.Count()}
	u.Width, u.Height = src.Size()
	for _, d := range src.Delays() {
		u.Duration += d
	}
	if st, err := os.Stat(path); err == nil {
		u.Bytes = st.Size()
	}
	return u, nil
}

func registerAPI(mux *http.ServeMux, token string) {
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Cyclicus") != token && r.URL.Query().Get("t") != token {
				httpErr(w, 403, "não autorizado")
				return
			}
			h(w, r)
		}
	}
	state := func() StateView {
		return StateView{Version: appVersion, Settings: app.store.Get(), Library: app.lib.List(), Capture: app.Capture(), Jobs: app.Jobs(), Hotkey: hotkeyLabel}
	}
	item := func(w http.ResponseWriter, r *http.Request) (Item, bool) {
		it, ok := app.lib.Get(r.PathValue("id"))
		if !ok {
			httpErr(w, 404, "Arquivo não encontrado.")
		}
		return it, ok
	}

	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeOK(w, map[string]string{"app": "cyclicus", "version": appVersion})
	})

	mux.HandleFunc("GET /api/state", auth(func(w http.ResponseWriter, r *http.Request) { writeOK(w, state()) }))

	mux.HandleFunc("POST /api/settings", auth(func(w http.ResponseWriter, r *http.Request) {
		s := app.store.Get()
		if !readBody(w, r, &s) {
			return
		}
		app.store.Set(s)
		writeOK(w, state())
	}))

	mux.HandleFunc("POST /api/folder/choose", auth(func(w http.ResponseWriter, r *http.Request) {
		s := app.store.Get()
		if dir, ok := chooseFolder(s.OutputDir); ok {
			s.OutputDir = dir
			app.store.Set(s)
		}
		writeOK(w, state())
	}))

	mux.HandleFunc("POST /api/folder/open", auth(func(w http.ResponseWriter, r *http.Request) {
		dir := app.store.Get().OutputDir
		os.MkdirAll(dir, 0o755)
		openFolder(dir)
		writeOK(w, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("POST /api/capture", auth(func(w http.ResponseWriter, r *http.Request) {
		if err := startCapture(true); err != nil {
			httpErr(w, 409, err.Error())
			return
		}
		writeOK(w, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("GET /media/{id}", auth(func(w http.ResponseWriter, r *http.Request) {
		path := ""
		if it, ok := app.lib.Get(r.PathValue("id")); ok {
			path = it.Path
		} else {
			uploads.Lock()
			path = uploads.m[r.PathValue("id")].Path
			uploads.Unlock()
		}
		if path == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=3600")
		http.ServeFile(w, r, path)
	}))

	mux.HandleFunc("POST /api/items/{id}/reveal", auth(func(w http.ResponseWriter, r *http.Request) {
		if it, ok := item(w, r); ok {
			revealFile(it.Path)
			writeOK(w, map[string]bool{"ok": true})
		}
	}))

	mux.HandleFunc("POST /api/items/{id}/copy", auth(func(w http.ResponseWriter, r *http.Request) {
		if it, ok := item(w, r); ok {
			if err := copyFileToClipboard(it.Path); err != nil {
				httpErr(w, 500, "Não foi possível copiar: "+err.Error())
				return
			}
			writeOK(w, map[string]bool{"ok": true})
		}
	}))

	mux.HandleFunc("DELETE /api/items/{id}", auth(func(w http.ResponseWriter, r *http.Request) {
		if it, ok := app.lib.Remove(r.PathValue("id")); ok {
			os.Remove(it.Path)
		}
		app.changed()
		writeOK(w, state())
	}))

	mux.HandleFunc("GET /api/items/{id}/inspect", auth(func(w http.ResponseWriter, r *http.Request) {
		it, ok := item(w, r)
		if !ok {
			return
		}
		u, err := inspect(it.Path)
		if err != nil {
			httpErr(w, 400, "GIF ilegível: "+err.Error())
			return
		}
		u.Token, u.Name = it.ID, it.Name
		writeOK(w, u)
	}))

	mux.HandleFunc("POST /api/upload", auth(func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.Header.Get("X-Name"))
		tok := randomID()
		path := filepath.Join(app.tempDir(), "upload-"+tok+".gif")
		f, err := os.Create(path)
		if err != nil {
			httpErr(w, 500, err.Error())
			return
		}
		_, err = io.Copy(f, http.MaxBytesReader(w, r.Body, 1<<30))
		f.Close()
		if err != nil {
			os.Remove(path)
			httpErr(w, 400, "Falha ao receber o arquivo.")
			return
		}
		if cf, err := os.Open(path); err == nil {
			_, derr := gif.DecodeConfig(cf)
			cf.Close()
			if derr != nil {
				os.Remove(path)
				httpErr(w, 400, "Esse arquivo não é um GIF.")
				return
			}
		}
		u, err := inspect(path)
		if err != nil {
			os.Remove(path)
			httpErr(w, 400, "GIF ilegível: "+err.Error())
			return
		}
		u.Token, u.Name = tok, name
		uploads.Lock()
		uploads.m[tok] = u
		uploads.Unlock()
		writeOK(w, u)
	}))

	mux.HandleFunc("POST /api/optimize", auth(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Source  string          `json:"source"`
			Options OptimizeOptions `json:"options"`
		}
		if !readBody(w, r, &req) {
			return
		}
		path := ""
		if it, ok := app.lib.Get(req.Source); ok {
			path = it.Path
		} else {
			uploads.Lock()
			path = uploads.m[req.Source].Path
			uploads.Unlock()
		}
		if path == "" {
			httpErr(w, 404, "Escolha um GIF primeiro.")
			return
		}
		j, err := app.optimize(path, req.Source, req.Options)
		if err != nil {
			httpErr(w, 400, err.Error())
			return
		}
		writeOK(w, j)
	}))

	mux.HandleFunc("POST /api/jobs/{id}/cancel", auth(func(w http.ResponseWriter, r *http.Request) {
		app.cancelJob(r.PathValue("id"))
		writeOK(w, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("GET /api/events", auth(func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			httpErr(w, 500, "stream indisponível")
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		ch := hub.Subscribe()
		defer hub.Unsubscribe(ch)
		b, _ := json.Marshal(Event{Type: "state", Data: state()})
		fmt.Fprintf(w, "data: %s\n\n", b)
		fl.Flush()
		keep := time.NewTicker(15 * time.Second)
		defer keep.Stop()
		for {
			select {
			case b := <-ch:
				fmt.Fprintf(w, "data: %s\n\n", b)
				fl.Flush()
			case <-keep.C:
				fmt.Fprint(w, ": keep\n\n")
				fl.Flush()
			case <-r.Context().Done():
				return
			}
		}
	}))
}

func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		httpErr(w, 400, "requisição inválida")
		return false
	}
	return true
}

func writeOK(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func httpErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": strings.TrimSpace(msg)})
}
