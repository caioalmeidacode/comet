package fetch

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

type Entry struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	URL      string  `json:"url"`
	Duration float64 `json:"duration"`
	Index    int     `json:"index"`
}

type Info struct {
	URL      string  `json:"url"`
	Title    string  `json:"title"`
	Site     string  `json:"site"`
	Playlist bool    `json:"playlist"`
	Current  string  `json:"current"`
	Entries  []Entry `json:"entries"`
}

type Request struct {
	URL     string `json:"url"`
	Index   int    `json:"index"`
	Audio   bool   `json:"audio"`
	Height  int    `json:"height"`
	Bitrate int    `json:"bitrate"`
}

type Progress func(stage string, v float64)

func (t *Tools) command(ctx context.Context, args ...string) *exec.Cmd {
	base := []string{
		"--ignore-config",
		"--color", "never",
		"--ffmpeg-location", t.dir,
		"--js-runtimes", "deno:" + t.path("deno"),
	}
	cmd := exec.CommandContext(ctx, t.path("yt-dlp"), append(base, args...)...)
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")
	cmd.Dir = t.dir
	hide(cmd)
	return cmd
}

func failure(stderr string, err error) error {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); strings.HasPrefix(l, "ERROR:") {
			return errors.New(friendly(strings.TrimSpace(strings.TrimPrefix(l, "ERROR:"))))
		}
	}
	if err != nil {
		return err
	}
	return errors.New("o yt-dlp não conseguiu ler esse link")
}

func friendly(msg string) string {
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "unsupported url"):
		return "esse site ou link não é suportado"
	case strings.Contains(low, "private video"):
		return "o vídeo é privado"
	case strings.Contains(low, "video unavailable"), strings.Contains(low, "not available"):
		return "o vídeo não está disponível"
	case strings.Contains(low, "sign in to confirm your age"):
		return "o vídeo tem restrição de idade e pede login"
	case strings.Contains(low, "unable to download webpage"), strings.Contains(low, "getaddrinfo"):
		return "sem conexão com o site"
	}
	if i := strings.Index(msg, "] "); strings.HasPrefix(msg, "[") && i > 0 {
		msg = msg[i+2:]
	}
	return msg
}

func currentID(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	if v := u.Query().Get("v"); v != "" {
		return v
	}
	if strings.Contains(u.Host, "youtu.be") {
		return strings.Trim(u.Path, "/")
	}
	return ""
}

func (t *Tools) Probe(ctx context.Context, link string) (Info, error) {
	link = strings.TrimSpace(link)
	if link == "" {
		return Info{}, errors.New("cole um link")
	}
	var out, errb bytes.Buffer
	cmd := t.command(ctx, "-J", "--flat-playlist", "--no-warnings", "--", link)
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Info{}, ctx.Err()
		}
		return Info{}, failure(errb.String(), err)
	}
	var raw struct {
		Type       string  `json:"_type"`
		ID         string  `json:"id"`
		Title      string  `json:"title"`
		Duration   float64 `json:"duration"`
		WebpageURL string  `json:"webpage_url"`
		Extractor  string  `json:"extractor_key"`
		Entries    []struct {
			ID       string  `json:"id"`
			Title    string  `json:"title"`
			URL      string  `json:"url"`
			Duration float64 `json:"duration"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(out.Bytes(), &raw); err != nil {
		return Info{}, errors.New("resposta inesperada do yt-dlp")
	}
	info := Info{URL: link, Title: raw.Title, Site: raw.Extractor, Current: currentID(link)}
	if raw.Type != "playlist" {
		u := raw.WebpageURL
		if u == "" {
			u = link
		}
		info.Entries = []Entry{{ID: raw.ID, Title: raw.Title, URL: u, Duration: raw.Duration}}
		info.Current = raw.ID
		return info, nil
	}
	info.Playlist = true
	for i, e := range raw.Entries {
		title := e.Title
		if title == "" {
			title = fmt.Sprintf("Item %d", i+1)
		}
		u := e.URL
		if u != "" && !strings.Contains(u, "://") {
			u = ""
		}
		info.Entries = append(info.Entries, Entry{ID: e.ID, Title: title, URL: u, Duration: e.Duration, Index: i + 1})
	}
	if len(info.Entries) == 0 {
		return Info{}, errors.New("a playlist está vazia ou é privada")
	}
	return info, nil
}

func formatArgs(r Request) []string {
	if r.Audio {
		br := r.Bitrate
		if br <= 0 {
			br = 192
		}
		return []string{
			"-f", "bestaudio/best",
			"-x", "--audio-format", "mp3", "--audio-quality", strconv.Itoa(min(br, 320)) + "K",
			"--postprocessor-args", "ExtractAudio:-ar 44100",
		}
	}
	res := "res"
	if r.Height > 0 {
		res = "res:" + strconv.Itoa(r.Height)
	}
	return []string{
		"-f", "bv*+ba/b",
		"-S", res + ",vcodec:h264,acodec:m4a",
		"--merge-output-format", "mp4",
	}
}

func (t *Tools) Download(ctx context.Context, r Request, dir string, progress Progress) ([]string, error) {
	args := []string{
		"--newline", "--progress", "--no-mtime", "--embed-metadata", "--no-part",
		"-P", dir,
		"-o", "%(title).180B.%(ext)s",
		"--progress-template", "download:COMET %(progress.downloaded_bytes)s %(progress.total_bytes)s %(progress.total_bytes_estimate)s",
	}
	args = append(args, formatArgs(r)...)
	if r.Index > 0 {
		args = append(args, "--yes-playlist", "--playlist-items", strconv.Itoa(r.Index))
	} else {
		args = append(args, "--no-playlist")
	}
	args = append(args, "--", r.URL)
	cmd := t.command(ctx, args...)
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	var tail []string
	var mu sync.Mutex
	done := make(chan struct{})
	go func() {
		defer close(done)
		parts, expect := 0, 2
		if r.Audio {
			expect = 1
		}
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			switch {
			case strings.HasPrefix(line, "COMET "):
				if v, ok := fraction(line); ok {
					progress("download", min(1, (float64(max(parts-1, 0))+v)/float64(max(expect, parts)))*0.92)
				}
			case strings.HasPrefix(line, "[download] Destination:"):
				parts++
			case strings.HasPrefix(line, "[Merger]"), strings.HasPrefix(line, "[ExtractAudio]"), strings.HasPrefix(line, "[VideoConvertor]"), strings.HasPrefix(line, "[Metadata]"):
				progress("convert", 0.95)
			default:
				mu.Lock()
				tail = append(tail, line)
				if len(tail) > 40 {
					tail = tail[1:]
				}
				mu.Unlock()
			}
		}
		io.Copy(io.Discard, pr)
	}()
	err := cmd.Start()
	if err == nil {
		err = cmd.Wait()
	}
	pw.Close()
	<-done
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		mu.Lock()
		defer mu.Unlock()
		return nil, failure(strings.Join(tail, "\n"), err)
	}
	return results(dir)
}

func fraction(line string) (float64, bool) {
	f := strings.Fields(line)
	if len(f) < 4 {
		return 0, false
	}
	done, err := strconv.ParseFloat(f[1], 64)
	if err != nil {
		return 0, false
	}
	for _, s := range f[2:4] {
		if total, err := strconv.ParseFloat(s, 64); err == nil && total > 0 {
			return min(1, done/total), true
		}
	}
	return 0, false
}

func results(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		n := strings.ToLower(e.Name())
		if e.IsDir() || strings.HasSuffix(n, ".part") || strings.HasSuffix(n, ".ytdl") || strings.Contains(n, ".temp.") || isFragment(n) {
			continue
		}
		out = append(out, filepath.Join(dir, e.Name()))
	}
	if len(out) == 0 {
		return nil, errors.New("o download terminou sem gerar arquivo")
	}
	return out, nil
}

func isFragment(name string) bool {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	i := strings.LastIndex(stem, ".f")
	if i < 0 {
		return false
	}
	_, err := strconv.Atoi(strings.TrimSuffix(stem[i+2:], "-drc"))
	return err == nil
}
