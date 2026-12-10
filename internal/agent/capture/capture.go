package capture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"sync"
	"time"

	"golang.org/x/image/draw"

	"github.com/Moen-nganga/konnect/internal/protocol"
)

const (
	DefaultDisplay  = 0
	DefaultMaxWidth = 1280
	DefaultQuality  = 60
	DefaultFPS      = 20
	minMaxWidth     = 160
	maxFPS          = 60
	maxFailures     = 30
)

var ErrInvalidConfig = errors.New("capture: invalid config")

type Config struct {
	Display  int
	MaxWidth int
	Quality  int
	FPS      int
}

func (c Config) withDefaults() Config {
	if c.MaxWidth == 0 {
		c.MaxWidth = DefaultMaxWidth
	}
	if c.Quality == 0 {
		c.Quality = DefaultQuality
	}
	if c.FPS == 0 {
		c.FPS = DefaultFPS
	}
	return c
}

func (c Config) validate() error {
	if c.Display < 0 {
		return fmt.Errorf("%w: display must not be negative", ErrInvalidConfig)
	}
	if c.MaxWidth < minMaxWidth {
		return fmt.Errorf("%w: max width must be at least %d", ErrInvalidConfig, minMaxWidth)
	}
	if c.Quality < 1 || c.Quality > 100 {
		return fmt.Errorf("%w: quality must be between 1 and 100", ErrInvalidConfig)
	}
	if c.FPS < 1 || c.FPS > maxFPS {
		return fmt.Errorf("%w: fps must be between 1 and %d", ErrInvalidConfig, maxFPS)
	}
	if c.Display >= displayCount() {
		return fmt.Errorf("%w: display %d not found", ErrInvalidConfig, c.Display)
	}
	return nil
}

type Capturer struct {
	cfg Config
	mu  sync.Mutex
	dst *image.RGBA
	buf bytes.Buffer
}

func New(cfg Config) (*Capturer, error) {
	cfg = cfg.withDefaults()
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &Capturer{cfg: cfg}, nil
}

func (c *Capturer) ScreenSize() (int, int, error) {
	bounds, err := displayBounds(c.cfg.Display)
	if err != nil {
		return 0, 0, err
	}
	return bounds.Dx(), bounds.Dy(), nil
}

func (c *Capturer) Capture() (protocol.Frame, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	src, err := grab(c.cfg.Display)
	if err != nil {
		return protocol.Frame{}, err
	}

	srcBounds := src.Bounds()
	w, h := targetSize(srcBounds.Dx(), srcBounds.Dy(), c.cfg.MaxWidth)

	var img image.Image = src
	if w != srcBounds.Dx() || h != srcBounds.Dy() {
		if c.dst == nil || c.dst.Bounds().Dx() != w || c.dst.Bounds().Dy() != h {
			c.dst = image.NewRGBA(image.Rect(0, 0, w, h))
		}
		draw.ApproxBiLinear.Scale(c.dst, c.dst.Bounds(), src, srcBounds, draw.Src, nil)
		img = c.dst
	}

	c.buf.Reset()
	if err := jpeg.Encode(&c.buf, img, &jpeg.Options{Quality: c.cfg.Quality}); err != nil {
		return protocol.Frame{}, err
	}

	data := make([]byte, c.buf.Len())
	copy(data, c.buf.Bytes())

	return protocol.Frame{
		Format:    protocol.FrameJPEG,
		Width:     w,
		Height:    h,
		Timestamp: time.Now().UnixMilli(),
		Data:      data,
	}, nil
}

func (c *Capturer) Run(ctx context.Context, out chan<- protocol.Frame) error {
	ticker := time.NewTicker(time.Second / time.Duration(c.cfg.FPS))
	defer ticker.Stop()

	failures := 0
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			frame, err := c.Capture()
			if err != nil {
				failures++
				if failures >= maxFailures {
					return fmt.Errorf("capture: giving up after %d consecutive failures: %w", failures, err)
				}
				continue
			}
			failures = 0
			select {
			case out <- frame:
			default:
			}
		}
	}
}

func targetSize(srcW, srcH, maxW int) (int, int) {
	if srcW <= maxW {
		return srcW, srcH
	}
	h := srcH * maxW / srcW
	if h < 1 {
		h = 1
	}
	return maxW, h
}