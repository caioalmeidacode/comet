package api

import (
	"encoding/binary"
	"math"
	"net/http"
	"strconv"

	"lookingglass/internal/server"
	"lookingglass/internal/sound"
	"lookingglass/internal/studio"
)

func registerTracks(handle func(string, handler)) {
	track := func(w http.ResponseWriter, r *http.Request) (*studio.Track, bool) {
		t, found := studio.Default.Track(r.PathValue("id"))
		if !found {
			server.WriteError(w, 404, "Esse áudio foi fechado. Abra de novo.")
		}
		return t, found
	}
	reply := func(w http.ResponseWriter, t *studio.Track, ch sound.Change, err error) {
		if err != nil {
			server.WriteError(w, 400, err.Error())
			return
		}
		t.Frames, t.Version = ch.Frames, ch.Version
		server.WriteJSON(w, ch)
	}

	handle("POST /api/audio/open", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Source string `json:"source"`
		}
		if !server.ReadBody(w, r, &req) {
			return
		}
		f, found := resolve(req.Source)
		if !found {
			server.WriteError(w, 404, "Escolha um áudio primeiro.")
			return
		}
		t, err := studio.Default.OpenTrack(f.Path, f.Name, req.Source)
		if err != nil {
			server.WriteError(w, 400, err.Error())
			return
		}
		server.WriteJSON(w, t)
	})

	handle("GET /api/audio/{id}/pcm", func(w http.ResponseWriter, r *http.Request) {
		t, found := track(w, r)
		if !found {
			return
		}
		from, _ := strconv.Atoi(r.URL.Query().Get("from"))
		to, err := strconv.Atoi(r.URL.Query().Get("to"))
		if err != nil {
			to = math.MaxInt32
		}
		data := t.Project.Read(from, to)
		n := len(data) / 2
		out := make([]byte, n*8)
		for i := 0; i < n; i++ {
			binary.LittleEndian.PutUint32(out[i*4:], math.Float32bits(data[i*2]))
			binary.LittleEndian.PutUint32(out[(n+i)*4:], math.Float32bits(data[i*2+1]))
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("X-Frames", strconv.Itoa(n))
		w.Header().Set("X-Version", strconv.Itoa(t.Project.Version()))
		w.Write(out)
	})

	handle("POST /api/audio/{id}/censor", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			A    int    `json:"a"`
			B    int    `json:"b"`
			Mode string `json:"mode"`
		}
		if t, found := track(w, r); found && server.ReadBody(w, r, &req) {
			ch, err := t.Project.Censor(req.A, req.B, req.Mode)
			reply(w, t, ch, err)
		}
	})

	handle("POST /api/audio/{id}/next", func(w http.ResponseWriter, r *http.Request) {
		if t, found := track(w, r); found {
			ch, err := t.Project.NextOption()
			reply(w, t, ch, err)
		}
	})

	handle("POST /api/audio/{id}/edit", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Op    string  `json:"op"`
			A     int     `json:"a"`
			B     int     `json:"b"`
			Value float64 `json:"value"`
		}
		if t, found := track(w, r); found && server.ReadBody(w, r, &req) {
			ch, err := t.Project.Edit(req.Op, req.A, req.B, req.Value)
			reply(w, t, ch, err)
		}
	})

	handle("POST /api/audio/{id}/undo", func(w http.ResponseWriter, r *http.Request) {
		if t, found := track(w, r); found {
			ch, _ := t.Project.Undo()
			reply(w, t, ch, nil)
		}
	})

	handle("POST /api/audio/{id}/redo", func(w http.ResponseWriter, r *http.Request) {
		if t, found := track(w, r); found {
			ch, _ := t.Project.Redo()
			reply(w, t, ch, nil)
		}
	})

	handle("POST /api/audio/{id}/export", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Format string `json:"format"`
		}
		if !server.ReadBody(w, r, &req) {
			return
		}
		j, err := studio.Default.ExportTrack(r.PathValue("id"), req.Format)
		if err != nil {
			server.WriteError(w, 404, err.Error())
			return
		}
		server.WriteJSON(w, j)
	})

	handle("DELETE /api/audio/{id}", func(w http.ResponseWriter, r *http.Request) {
		studio.Default.CloseTrack(r.PathValue("id"))
		server.WriteJSON(w, map[string]bool{"ok": true})
	})
}
