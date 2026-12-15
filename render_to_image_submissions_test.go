package gogpu

import (
	"testing"

	"github.com/trogonengine/platform/gmath"
)

// Headless renderers have no EndFrame to free completed command buffers,
// so RenderToImage must triage its own submissions.
func TestRenderToImageFreesSubmissions(t *testing.T) {
	r, err := NewHeadlessRenderer()
	if err != nil {
		t.Skipf("headless renderer unavailable: %v", err)
	}
	t.Cleanup(func() {
		r.Destroy()
		r.ReleaseInstance()
	})

	draw := func(dc *Context) {
		dc.ClearColor(gmath.Hex(0x3366CC))
	}
	const calls = 50
	for i := range calls {
		if _, err := r.RenderToImage(4, 4, draw); err != nil {
			t.Fatalf("RenderToImage #%d: %v", i, err)
		}
	}
	if n := r.tracker.activeCount(); n > 2 {
		t.Fatalf("tracked submissions after %d RenderToImage calls = %d, want <= 2", calls, n)
	}
}

// A frame whose shared encoder fails to finish must make RenderToImage fail
// rather than return an image missing that work.
func TestRenderToImageReportsEncodeFailure(t *testing.T) {
	r, err := NewHeadlessRenderer()
	if err != nil {
		t.Skipf("headless renderer unavailable: %v", err)
	}
	t.Cleanup(func() {
		r.Destroy()
		r.ReleaseInstance()
	})

	img, err := r.RenderToImage(4, 4, func(dc *Context) {
		enc := dc.CommandEncoder()
		if enc == nil {
			t.Fatal("CommandEncoder returned nil")
		}
		enc.CopyBufferToBuffer(nil, 0, nil, 0, 1)
	})
	if err == nil {
		t.Fatal("RenderToImage succeeded although the frame encoder failed")
	}
	if img != nil {
		t.Error("RenderToImage returned an image with an error")
	}
	if r.tracker.activeCount() != 0 {
		t.Errorf("tracked submissions = %d, want 0", r.tracker.activeCount())
	}
}
