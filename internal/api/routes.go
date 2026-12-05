package api

import (
	"encoding/json"
	"fmt"
	"image/gif"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"persephone/internal/app"
	"persephone/internal/events"
	"persephone/internal/gifs"
	"persephone/internal/server"
	"persephone/internal/studio"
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
	Version  string              `json:"version"`
	Settings studio.Settings     `json:"settings"`
	Library  []studio.Item       `json:"library"`
	Capture  studio.CaptureState `json:"capture"`
	Jobs     []*studio.Job       `json:"jobs"`
	Hotkey   string              `json:"hotkey"`
}

func inspect(path string) (Upload, error) {
	src, err := gifs.Open(path)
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

func Register(mux *http.ServeMux, token string) {
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Persephone") != token && r.URL.Query().Get("t") != token {
				server.WriteError(w, 403, "não autorizado")
				return
			}
			h(w, r)
		}
	}
	state := func() StateView {
		return StateView{Version: app.Version, Settings: studio.Default.Store.Get(), Library: studio.Default.Lib.List(), Capture: studio.Default.Capture(), Jobs: studio.Default.Jobs(), Hotkey: studio.HotkeyLabel}
	}
	item := func(w http.ResponseWriter, r *http.Request) (studio.Item, bool) {
		it, ok := studio.Default.Lib.Get(r.PathValue("id"))
		if !ok {
			server.WriteError(w, 404, "Arquivo não encontrado.")
		}
		return it, ok
	}

	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		server.WriteJSON(w, map[string]string{"app": "persephone", "version": app.Version})
	})

	mux.HandleFunc("GET /api/state", auth(func(w http.ResponseWriter, r *http.Request) { server.WriteJSON(w, state()) }))

	mux.HandleFunc("POST /api/settings", auth(func(w http.ResponseWriter, r *http.Request) {
		s := studio.Default.Store.Get()
		if !server.ReadBody(w, r, &s) {
			return
		}
		studio.Default.Store.Set(s)
		server.WriteJSON(w, state())
	}))

	mux.HandleFunc("POST /api/folder/choose", auth(func(w http.ResponseWriter, r *http.Request) {
		s := studio.Default.Store.Get()
		if dir, ok := studio.ChooseFolder(s.OutputDir); ok {
			s.OutputDir = dir
			studio.Default.Store.Set(s)
		}
		server.WriteJSON(w, state())
	}))

	mux.HandleFunc("POST /api/folder/open", auth(func(w http.ResponseWriter, r *http.Request) {
		dir := studio.Default.Store.Get().OutputDir
		os.MkdirAll(dir, 0o755)
		studio.OpenFolder(dir)
		server.WriteJSON(w, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("POST /api/capture", auth(func(w http.ResponseWriter, r *http.Request) {
		if err := studio.StartCapture(true); err != nil {
			server.WriteError(w, 409, err.Error())
			return
		}
		server.WriteJSON(w, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("GET /media/{id}", auth(func(w http.ResponseWriter, r *http.Request) {
		path := ""
		if it, ok := studio.Default.Lib.Get(r.PathValue("id")); ok {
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
			studio.RevealFile(it.Path)
			server.WriteJSON(w, map[string]bool{"ok": true})
		}
	}))

	mux.HandleFunc("POST /api/items/{id}/copy", auth(func(w http.ResponseWriter, r *http.Request) {
		if it, ok := item(w, r); ok {
			if err := studio.CopyFileToClipboard(it.Path); err != nil {
				server.WriteError(w, 500, "Não foi possível copiar: "+err.Error())
				return
			}
			server.WriteJSON(w, map[string]bool{"ok": true})
		}
	}))

	mux.HandleFunc("DELETE /api/items/{id}", auth(func(w http.ResponseWriter, r *http.Request) {
		if it, ok := studio.Default.Lib.Remove(r.PathValue("id")); ok {
			os.Remove(it.Path)
		}
		studio.Default.Changed()
		server.WriteJSON(w, state())
	}))

	mux.HandleFunc("GET /api/items/{id}/inspect", auth(func(w http.ResponseWriter, r *http.Request) {
		it, ok := item(w, r)
		if !ok {
			return
		}
		u, err := inspect(it.Path)
		if err != nil {
			server.WriteError(w, 400, "GIF ilegível: "+err.Error())
			return
		}
		u.Token, u.Name = it.ID, it.Name
		server.WriteJSON(w, u)
	}))

	mux.HandleFunc("POST /api/upload", auth(func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.Header.Get("X-Name"))
		tok := studio.RandomID()
		path := filepath.Join(studio.Default.TempDir(), "upload-"+tok+".gif")
		f, err := os.Create(path)
		if err != nil {
			server.WriteError(w, 500, err.Error())
			return
		}
		_, err = io.Copy(f, http.MaxBytesReader(w, r.Body, 1<<30))
		f.Close()
		if err != nil {
			os.Remove(path)
			server.WriteError(w, 400, "Falha ao receber o arquivo.")
			return
		}
		if cf, err := os.Open(path); err == nil {
			_, derr := gif.DecodeConfig(cf)
			cf.Close()
			if derr != nil {
				os.Remove(path)
				server.WriteError(w, 400, "Esse arquivo não é um GIF.")
				return
			}
		}
		u, err := inspect(path)
		if err != nil {
			os.Remove(path)
			server.WriteError(w, 400, "GIF ilegível: "+err.Error())
			return
		}
		u.Token, u.Name = tok, name
		uploads.Lock()
		uploads.m[tok] = u
		uploads.Unlock()
		server.WriteJSON(w, u)
	}))

	mux.HandleFunc("POST /api/optimize", auth(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Source  string               `json:"source"`
			Options gifs.OptimizeOptions `json:"options"`
		}
		if !server.ReadBody(w, r, &req) {
			return
		}
		path := ""
		if it, ok := studio.Default.Lib.Get(req.Source); ok {
			path = it.Path
		} else {
			uploads.Lock()
			path = uploads.m[req.Source].Path
			uploads.Unlock()
		}
		if path == "" {
			server.WriteError(w, 404, "Escolha um GIF primeiro.")
			return
		}
		j, err := studio.Default.Optimize(path, req.Source, req.Options)
		if err != nil {
			server.WriteError(w, 400, err.Error())
			return
		}
		server.WriteJSON(w, j)
	}))

	mux.HandleFunc("POST /api/jobs/{id}/cancel", auth(func(w http.ResponseWriter, r *http.Request) {
		studio.Default.CancelJob(r.PathValue("id"))
		server.WriteJSON(w, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("GET /api/events", auth(func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			server.WriteError(w, 500, "stream indisponível")
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		ch := events.Default.Subscribe()
		defer events.Default.Unsubscribe(ch)
		b, _ := json.Marshal(events.Event{Type: "state", Data: state()})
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
