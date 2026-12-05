package media

import (
	"errors"
	"time"
)

type VideoSpec struct {
	Width   int
	Height  int
	FPS     int
	Bitrate int
}

type AudioSpec struct {
	Rate     int
	Channels int
}

type Options struct {
	Video *VideoSpec
	Audio *AudioSpec
	Live  bool
}

type Info struct {
	Duration time.Duration `json:"-"`
	Ms       int64         `json:"duration"`
	Video    bool          `json:"video"`
	Width    int           `json:"width"`
	Height   int           `json:"height"`
	FPS      float64       `json:"fps"`
	Audio    bool          `json:"audio"`
	Rate     int           `json:"rate"`
	Channels int           `json:"channels"`
}

type Packet struct {
	Video  bool
	At     time.Duration
	Width  int
	Height int
	Pix    []byte
	PCM    []int16
}

var ErrUnsupported = errors.New("áudio e vídeo só funcionam no Windows")

func Bitrate(w, h, fps int, quality float64) int {
	b := float64(w*h*max(fps, 1)) * quality
	return int(min(max(b, 1_500_000), 60_000_000))
}
