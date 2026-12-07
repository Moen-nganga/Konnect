package capture

import (
	"fmt"
	"image"

	"github.com/kbinani/screenshot"
)

func displayCount() int {
	return screenshot.NumActiveDisplays()
}

func displayBounds(display int) (image.Rectangle, error) {
	if display < 0 || display >= screenshot.NumActiveDisplays() {
		return image.Rectangle{}, fmt.Errorf("capture: display %d not found", display)
	}
	return screenshot.GetDisplayBounds(display), nil
}

func grab(display int) (*image.RGBA, error) {
	if display < 0 || display >= screenshot.NumActiveDisplays() {
		return nil, fmt.Errorf("capture: display %d not found", display)
	}
	return screenshot.CaptureDisplay(display)
}