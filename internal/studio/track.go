package studio

import (
	"errors"
	"io"
	"os"
	"time"

	"lookingglass/internal/media"
	"lookingglass/internal/sound"
)

type Track struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Source  string         `json:"source"`
	Path    string         `json:"-"`
	Rate    int            `json:"rate"`
	Frames  int            `json:"frames"`
	Version int            `json:"version"`
	Project *sound.Project `json:"-"`
}

const maxTrackMinutes = 20

func decodeClip(path string) (sound.Clip, error) {
	var clip sound.Clip
	err := media.Run(func() error {
		r, err := media.Open(path, false, true)
		if err != nil {
			return err
		}
		defer r.Close()
		info := r.Info()
		if !info.Audio {
			return errors.New("esse arquivo não tem uma faixa de áudio que o Windows consiga ler")
		}
		if info.Duration > maxTrackMinutes*time.Minute {
			return errors.New("o editor aceita áudios de até 20 minutos")
		}
		clip.Rate = info.Rate
		limit := maxTrackMinutes * 60 * info.Rate * 2
		for {
			p, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			chunk := sound.Stereo(p.PCM, info.Channels)
			at := int(p.At.Seconds()*float64(info.Rate)) * 2
			if at < len(clip.Data)-info.Rate/25 || at < 0 {
				at = len(clip.Data)
			}
			if at > len(clip.Data) {
				clip.Data = append(clip.Data, make([]float32, at-len(clip.Data))...)
			}
			clip.Data = append(clip.Data[:at], chunk...)
			if len(clip.Data) > limit {
				return errors.New("o editor aceita áudios de até 20 minutos")
			}
		}
		if clip.Frames() < info.Rate/10 {
			return errors.New("o áudio é curto demais")
		}
		return nil
	})
	return clip, err
}

func encodeClip(clip sound.Clip, dst, format string, progress func(float64)) error {
	if format == "wav" {
		f, err := os.Create(dst)
		if err != nil {
			return err
		}
		if err := sound.WriteWAV(f, &clip); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	}
	data, rate := clip.Data, clip.Rate
	if rate != 44100 && rate != 48000 {
		data, rate = sound.Resample(data, rate, 48000), 48000
	}
	pcm := sound.PCM16(data)
	return media.Run(func() error {
		w, err := media.Create(dst, media.Options{Audio: &media.AudioSpec{Rate: rate, Channels: 2}})
		if err != nil {
			if format == "mp3" {
				return errors.New("o codificador de MP3 do Windows não está disponível; exporte em M4A ou WAV")
			}
			return err
		}
		const chunk = 8192 * 2
		for at := 0; at < len(pcm); at += chunk {
			end := min(len(pcm), at+chunk)
			ts := time.Duration(int64(at/2) * int64(time.Second) / int64(rate))
			if err := w.Audio(pcm[at:end], ts); err != nil {
				w.Abort()
				return err
			}
			if progress != nil {
				progress(float64(end) / float64(len(pcm)))
			}
		}
		return w.Close()
	})
}

func (a *App) OpenTrack(path, name, source string) (*Track, error) {
	clip, err := decodeClip(path)
	if err != nil {
		return nil, err
	}
	t := &Track{ID: RandomID(), Name: name, Source: source, Path: path, Rate: clip.Rate, Frames: clip.Frames(), Version: 1, Project: sound.NewProject(clip)}
	a.mu.Lock()
	for id := range a.tracks {
		delete(a.tracks, id)
	}
	a.tracks[t.ID] = t
	a.mu.Unlock()
	return t, nil
}

func (a *App) Track(id string) (*Track, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t, ok := a.tracks[id]
	return t, ok
}

func (a *App) CloseTrack(id string) {
	a.mu.Lock()
	delete(a.tracks, id)
	a.mu.Unlock()
}
