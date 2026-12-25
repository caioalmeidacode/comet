//go:build !windows

package wasapi

import (
	"errors"
	"time"
)

type Capture struct{}

func Now() int64 { return time.Now().UnixNano() / 100 }

func Start(bool, chan<- Chunk) (*Capture, error) {
	return nil, errors.New("sound capture only exists on Windows")
}

func (c *Capture) Stop() {}
