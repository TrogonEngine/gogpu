package gogpu

import (
	"testing"

	"github.com/gogpu/gogpu/gmath"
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
