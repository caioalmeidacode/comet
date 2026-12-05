package fetch

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Tools struct {
	dir string
	mu  sync.Mutex
}

type Setup func(stage string, v float64)

type component struct {
	stage string
	url   string
	files []string
}

var components = []component{
	{"yt-dlp", "https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp.exe", []string{"yt-dlp"}},
	{"FFmpeg", "https://github.com/yt-dlp/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-win64-gpl.zip", []string{"ffmpeg", "ffprobe"}},
	{"Deno", "https://github.com/denoland/deno/releases/latest/download/deno-x86_64-pc-windows-msvc.zip", []string{"deno"}},
}

var ErrUnsupported = errors.New("o download de vídeos só funciona no Windows")

const updateEvery = 72 * time.Hour

func New(dir string) *Tools { return &Tools{dir: dir} }

func (t *Tools) path(name string) string { return filepath.Join(t.dir, name+exeSuffix) }

func (t *Tools) missing() []component {
	var out []component
	for _, c := range components {
		for _, f := range c.files {
			if _, err := os.Stat(t.path(f)); err != nil {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

func (t *Tools) Ready() bool { return supported && len(t.missing()) == 0 }

func (t *Tools) Ensure(ctx context.Context, setup Setup) error {
	if !supported {
		return ErrUnsupported
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := os.MkdirAll(t.dir, 0o755); err != nil {
		return err
	}
	for _, c := range t.missing() {
		if err := t.install(ctx, c, setup); err != nil {
			return fmt.Errorf("não foi possível baixar o %s: %w", c.stage, err)
		}
	}
	t.refresh(ctx)
	return nil
}

func (t *Tools) refresh(ctx context.Context) {
	ytdlp := t.path("yt-dlp")
	st, err := os.Stat(ytdlp)
	if err != nil || time.Since(st.ModTime()) < updateEvery {
		return
	}
	uctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(uctx, ytdlp, "-U")
	hide(cmd)
	cmd.Run()
	now := time.Now()
	os.Chtimes(ytdlp, now, now)
}

func (t *Tools) install(ctx context.Context, c component, setup Setup) error {
	tmp := filepath.Join(t.dir, c.stage+".download")
	defer os.Remove(tmp)
	err := get(ctx, c.url, tmp, func(v float64) {
		if setup != nil {
			setup(c.stage, v)
		}
	})
	if err != nil {
		return err
	}
	if !strings.HasSuffix(c.url, ".zip") {
		return os.Rename(tmp, t.path(c.files[0]))
	}
	return t.unzip(tmp, c.files)
}

func (t *Tools) unzip(archive string, names []string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	found := 0
	for _, f := range z.File {
		base := strings.TrimSuffix(strings.ToLower(filepath.Base(filepath.FromSlash(f.Name))), exeSuffix)
		for _, n := range names {
			if base != n || f.FileInfo().IsDir() {
				continue
			}
			if err := extract(f, t.path(n)); err != nil {
				return err
			}
			found++
		}
	}
	if found < len(names) {
		return errors.New("arquivo baixado incompleto")
	}
	return nil
}

func extract(f *zip.File, dst string) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	tmp := dst + ".part"
	w, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func get(ctx context.Context, url, dst string, progress func(float64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("resposta %d do servidor", resp.StatusCode)
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	buf := make([]byte, 256<<10)
	var done int64
	last := time.Time{}
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				return err
			}
			done += int64(n)
			if resp.ContentLength > 0 && time.Since(last) > 150*time.Millisecond {
				last = time.Now()
				progress(float64(done) / float64(resp.ContentLength))
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if resp.ContentLength > 0 && done != resp.ContentLength {
		return io.ErrUnexpectedEOF
	}
	progress(1)
	return nil
}
