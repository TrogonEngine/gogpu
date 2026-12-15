//go:build darwin

package darwin

import "testing"

func TestCocoaFrameOriginY(t *testing.T) {
	cases := []struct {
		screenH, y, frameH, want int
	}{
		{1080, 0, 600, 480},     // top of the primary display
		{1080, 480, 600, 0},     // bottom edge on the bottom of the display
		{1080, -300, 600, 780},  // a display above the primary one
		{1080, 1200, 600, -720}, // a display below the primary one
	}
	for _, c := range cases {
		if got := cocoaFrameOriginY(c.screenH, c.y, c.frameH); got != c.want {
			t.Errorf("cocoaFrameOriginY(%d, %d, %d) = %d, want %d",
				c.screenH, c.y, c.frameH, got, c.want)
		}
	}
}
