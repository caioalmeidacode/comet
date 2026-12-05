package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"lookingglass/internal/app"
	"lookingglass/internal/events"
	"lookingglass/internal/server"
	"lookingglass/internal/studio"
)

type StateView struct {
	Version  string              `json:"version"`
	Settings studio.Settings     `json:"settings"`
	Library  []studio.Item       `json:"library"`
	Capture  studio.CaptureState `json:"capture"`
	Jobs     []*studio.Job       `json:"jobs"`
	Hotkey   string              `json:"hotkey"`
}

type handler = func(w http.ResponseWriter, r *http.Request)

func state() StateView {
	d := studio.Default
	return StateView{Version: app.Version, Settings: d.Store.Get(), Library: d.Lib.List(), Capture: d.Capture(), Jobs: d.Jobs(), Hotkey: studio.HotkeyLabel}
}

func ok(w http.ResponseWriter) { server.WriteJSON(w, map[string]bool{"ok": true}) }

func Register(mux *http.ServeMux, token string) {
	auth := func(h handler) handler {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Looking-Glass") != token && r.URL.Query().Get("t") != token {
				server.WriteError(w, 403, "não autorizado")
				return
			}
			h(w, r)
		}
	}
	handle := func(pattern string, h handler) { mux.HandleFunc(pattern, auth(h)) }
	item := func(w http.ResponseWriter, r *http.Request) (studio.Item, bool) {
		it, ok := studio.Default.Lib.Get(r.PathValue("id"))
		if !ok {
			server.WriteError(w, 404, "Arquivo não encontrado.")
		}
		return it, ok
	}

	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		server.WriteJSON(w, map[string]string{"app": "looking-glass", "version": app.Version})
	})

	handle("GET /api/state", func(w http.ResponseWriter, r *http.Request) { server.WriteJSON(w, state()) })

	handle("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		s := studio.Default.Store.Get()
		if !server.ReadBody(w, r, &s) {
			return
		}
		s = studio.Default.Store.Set(s)
		studio.ApplySettings(s)
		server.WriteJSON(w, state())
	})

	handle("POST /api/folder/choose", func(w http.ResponseWriter, r *http.Request) {
		s := studio.Default.Store.Get()
		if dir, ok := studio.ChooseFolder(s.OutputDir); ok {
			s.OutputDir = dir
			studio.Default.Store.Set(s)
		}
		server.WriteJSON(w, state())
	})

	handle("POST /api/folder/open", func(w http.ResponseWriter, r *http.Request) {
		dir := studio.Default.Store.Get().OutputDir
		os.MkdirAll(dir, 0o755)
		studio.OpenFolder(dir)
		ok(w)
	})

	handle("POST /api/capture", func(w http.ResponseWriter, r *http.Request) {
		if err := studio.StartCapture(true); err != nil {
			server.WriteError(w, 409, err.Error())
			return
		}
		ok(w)
	})

	handle("POST /api/shot", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Mode string `json:"mode"`
		}
		if !server.ReadBody(w, r, &req) {
			return
		}
		if err := studio.StartShot(true, req.Mode); err != nil {
			server.WriteError(w, 409, err.Error())
			return
		}
		ok(w)
	})

	handle("POST /api/system/printscreen", func(w http.ResponseWriter, r *http.Request) {
		studio.OpenPrintScreenSettings()
		ok(w)
	})

	handle("GET /media/{id}", func(w http.ResponseWriter, r *http.Request) {
		f, found := resolve(r.PathValue("id"))
		if !found {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=3600")
		http.ServeFile(w, r, f.Path)
	})

	handle("POST /api/items/{id}/reveal", func(w http.ResponseWriter, r *http.Request) {
		if it, found := item(w, r); found {
			studio.RevealFile(it.Path)
			ok(w)
		}
	})

	handle("POST /api/items/{id}/copy", func(w http.ResponseWriter, r *http.Request) {
		if it, found := item(w, r); found {
			if err := studio.CopyFileToClipboard(it.Path); err != nil {
				server.WriteError(w, 500, "Não foi possível copiar: "+err.Error())
				return
			}
			ok(w)
		}
	})

	handle("DELETE /api/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		if it, found := studio.Default.Lib.Remove(r.PathValue("id")); found {
			os.Remove(it.Path)
		}
		studio.Default.Changed()
		server.WriteJSON(w, state())
	})

	handle("GET /api/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		f, found := resolve(r.PathValue("id"))
		if !found {
			server.WriteError(w, 404, "Arquivo não encontrado.")
			return
		}
		u, err := inspect(f.Path)
		if err != nil {
			server.WriteError(w, 400, err.Error())
			return
		}
		u.Token, u.Name = f.Token, f.Name
		server.WriteJSON(w, u)
	})

	handle("POST /api/upload", func(w http.ResponseWriter, r *http.Request) {
		name := r.Header.Get("X-Name")
		if n, err := url.PathUnescape(name); err == nil {
			name = n
		}
		name = filepath.Base(name)
		tok := studio.RandomID()
		path := filepath.Join(studio.Default.TempDir(), "upload-"+tok+safeExt(name))
		f, err := os.Create(path)
		if err != nil {
			server.WriteError(w, 500, err.Error())
			return
		}
		_, err = io.Copy(f, http.MaxBytesReader(w, r.Body, 4<<30))
		f.Close()
		if err != nil {
			os.Remove(path)
			server.WriteError(w, 400, "Falha ao receber o arquivo.")
			return
		}
		u, err := inspect(path)
		if err != nil {
			os.Remove(path)
			server.WriteError(w, 400, name+": "+err.Error())
			return
		}
		u.Token, u.Name = tok, name
		server.WriteJSON(w, register(u))
	})

	handle("POST /api/optimize", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Sources []string `json:"sources"`
			studio.OptimizeRequest
		}
		if !server.ReadBody(w, r, &req) {
			return
		}
		var jobs []*studio.Job
		for _, id := range req.Sources {
			f, found := resolve(id)
			if !found {
				continue
			}
			kind := f.Type
			if kind != "gif" && kind != "image" {
				if isGIF(f.Path) {
					kind = "gif"
				} else {
					continue
				}
			}
			jobs = append(jobs, studio.Default.Optimize(f.Path, id, f.Name, kind, req.OptimizeRequest))
		}
		if len(jobs) == 0 {
			server.WriteError(w, 400, "Escolha GIFs ou imagens primeiro.")
			return
		}
		server.WriteJSON(w, jobs)
	})

	handle("POST /api/video/export", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Source string `json:"source"`
			studio.VideoRequest
		}
		if !server.ReadBody(w, r, &req) {
			return
		}
		f, found := resolve(req.Source)
		if !found {
			server.WriteError(w, 404, "Escolha um vídeo primeiro.")
			return
		}
		server.WriteJSON(w, studio.Default.ExportVideo(f.Path, req.Source, f.Name, req.VideoRequest))
	})

	handle("POST /api/jobs/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		studio.Default.CancelJob(r.PathValue("id"))
		ok(w)
	})

	handle("POST /api/jobs/clear", func(w http.ResponseWriter, r *http.Request) {
		studio.Default.ClearJobs()
		server.WriteJSON(w, studio.Default.Jobs())
	})

	registerTracks(handle)

	handle("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		fl, isFlusher := w.(http.Flusher)
		if !isFlusher {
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
	})
}
