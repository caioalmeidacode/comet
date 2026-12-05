package api

import (
	"net/http"

	"comet/internal/fetch"
	"comet/internal/server"
	"comet/internal/studio"
)

func registerDownloads(handle func(string, handler)) {
	handle("POST /api/download/probe", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			URL string `json:"url"`
		}
		if !server.ReadBody(w, r, &req) {
			return
		}
		info, err := studio.Default.ProbeLink(r.Context(), req.URL)
		if err != nil {
			server.WriteError(w, 400, err.Error())
			return
		}
		server.WriteJSON(w, info)
	})

	handle("POST /api/download", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Items []struct {
				URL   string `json:"url"`
				Index int    `json:"index"`
				Title string `json:"title"`
			} `json:"items"`
			Audio   bool `json:"audio"`
			Height  int  `json:"height"`
			Bitrate int  `json:"bitrate"`
		}
		if !server.ReadBody(w, r, &req) {
			return
		}
		if len(req.Items) == 0 {
			server.WriteError(w, 400, "Escolha pelo menos um item.")
			return
		}
		jobs := make([]*studio.Job, 0, len(req.Items))
		for _, it := range req.Items {
			if it.URL == "" {
				continue
			}
			jobs = append(jobs, studio.Default.Download(fetch.Request{URL: it.URL, Index: it.Index, Audio: req.Audio, Height: req.Height, Bitrate: req.Bitrate}, it.Title))
		}
		server.WriteJSON(w, jobs)
	})
}
