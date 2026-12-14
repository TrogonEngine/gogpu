package gogpu

import (
	"image"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Clear followed by DrawTriangle must show the triangle: the deferred clear is
// superseded by the triangle pass, not applied over it at the end of the frame.
func TestRenderer_ClearThenDrawTriangleKeepsTriangle(t *testing.T) {
	r, err := NewHeadlessRenderer()
	if err != nil {
		t.Skipf("headless renderer unavailable: %v", err)
	}
	defer func() { r.Destroy(); r.ReleaseInstance() }()

	img, err := r.RenderToImage(64, 64, func(dc *Context) {
		dc.Clear(1, 0, 0, 1)
		if err := dc.DrawTriangle(0, 0, 1, 1); err != nil {
			t.Errorf("DrawTriangle: %v", err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	// The built-in triangle is red; the background is DrawTriangle's colour.
	if e := img.RGBAAt(0, 0); e.B != 255 || e.R != 0 {
		t.Fatalf("corner pixel = %v, want DrawTriangle's background (blue), not the earlier Clear (red)", e)
	}
}

// Shutdown releases every window's GPU surface before the renderer goes away,
// not only the primary's.
func TestApp_ShutdownDestroysSecondarySurfaces(t *testing.T) {
	r, err := NewHeadlessRenderer()
	if err != nil {
		t.Skipf("headless renderer unavailable: %v", err)
	}
	app := &App{
		windowManager: newWindowManager(),
		renderLoop:    &mockRenderLoop{},
		renderer:      r,
		manager:       &mockManager{},
	}
	primary := &Window{id: app.windowManager.allocate(), platformID: 1, platWindow: &mockWindow{}}
	app.primaryWindow = primary
	app.windowManager.add(primary)
	secondary := &Window{
		id:         app.windowManager.allocate(),
		platformID: 2,
		platWindow: &mockWindow{},
		surface:    &RenderTarget{renderer: r, state: SurfaceConfigured},
	}
	app.windowManager.add(secondary)

	app.shutdown(primary.platWindow)

	if secondary.surface.state != SurfaceNone {
		t.Fatalf("secondary surface state = %v after shutdown, want SurfaceNone", secondary.surface.state)
	}
}

// An animation can be started before Run, and it survives into the run loop.
func TestApp_StartAnimationBeforeRun(t *testing.T) {
	app := NewApp(DefaultConfig())
	token := app.StartAnimation()
	if !app.animations.IsAnimating() {
		t.Fatal("animation started before Run is not active")
	}
	prev := app.animations
	app.manager = &mockManager{}
	app.startRunLoop()
	if app.animations != prev || !app.animations.IsAnimating() {
		t.Fatal("startRunLoop dropped an animation started before Run")
	}
	token.Stop()
}

// A texture collected without Destroy also drops its cached bind group.
func TestTexture_GCCleanupEvictsBindGroup(t *testing.T) {
	r, err := NewHeadlessRenderer()
	if err != nil {
		t.Skipf("headless renderer unavailable: %v", err)
	}
	defer func() { r.Destroy(); r.ReleaseInstance() }()

	func() {
		tex, err := r.NewTextureFromRGBA(2, 2, make([]byte, 16))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.RenderToImage(8, 8, func(dc *Context) {
			if err := dc.DrawTexture(tex, 0, 0); err != nil {
				t.Error(err)
			}
		}); err != nil {
			t.Fatal(err)
		}
	}()
	if len(r.texBindGroupCache) != 1 {
		t.Fatalf("bind group cache has %d entries after drawing, want 1", len(r.texBindGroupCache))
	}

	deadline := time.Now().Add(5 * time.Second)
	for len(r.texBindGroupCache) != 0 && time.Now().Before(deadline) {
		runtime.GC()
		time.Sleep(10 * time.Millisecond)
		r.DrainDeferredDestroys()
	}
	if n := len(r.texBindGroupCache); n != 0 {
		t.Fatalf("bind group cache has %d entries after the texture was collected, want 0", n)
	}
}

type countingCloser struct{ n *atomic.Int32 }

func (c countingCloser) Close() error { c.n.Add(1); return nil }

// TrackResource may be called from several goroutines before the tracker
// exists; every resource lands in the one tracker.
func TestApp_TrackResourceConcurrentFirstUse(t *testing.T) {
	app := NewApp(DefaultConfig())
	var closed atomic.Int32
	const n = 16
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			app.TrackResource(&countingCloser{n: &closed})
		}()
	}
	wg.Wait()
	if err := app.resourceTracker().CloseAll(); err != nil {
		t.Fatal(err)
	}
	if got := closed.Load(); got != n {
		t.Fatalf("closed %d resources, want %d", got, n)
	}
}

// A sub-image of an *image.RGBA uploads its own pixels, not its parent's rows.
func TestNewTextureFromImage_RGBASubImage(t *testing.T) {
	r, err := NewHeadlessRenderer()
	if err != nil {
		t.Skipf("headless renderer unavailable: %v", err)
	}
	defer func() { r.Destroy(); r.ReleaseInstance() }()

	parent := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range parent.Pix {
		parent.Pix[i] = 255
	}
	sub := parent.SubImage(image.Rect(1, 1, 3, 3))
	tex, err := r.NewTextureFromImage(sub)
	if err != nil {
		t.Fatalf("NewTextureFromImage(sub-image): %v", err)
	}
	defer tex.Destroy()
	if w, h := tex.Size(); w != 2 || h != 2 {
		t.Fatalf("texture size = %dx%d, want 2x2", w, h)
	}
}

// With debug overlays enabled, RenderToImage still returns what was drawn.
// The overlay setting is read once per process, so the check runs in a child.
func TestRenderToImage_WithDebugOverlayEnv(t *testing.T) {
	if os.Getenv("GOGPU_TEST_OVERLAY_CHILD") == "1" {
		r, err := NewHeadlessRenderer()
		if err != nil {
			t.Skipf("headless renderer unavailable: %v", err)
		}
		defer func() { r.Destroy(); r.ReleaseInstance() }()
		img, err := r.RenderToImage(8, 8, func(dc *Context) { dc.Clear(0, 1, 0, 1) })
		if err != nil {
			t.Fatal(err)
		}
		if c := img.RGBAAt(4, 4); c.G != 255 || c.A != 255 {
			t.Fatalf("pixel = %v, want opaque green", c)
		}
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestRenderToImage_WithDebugOverlayEnv$", "-test.count=1")
	cmd.Env = append(os.Environ(), "GOGPU_TEST_OVERLAY_CHILD=1", "GOGPU_DEBUG_DAMAGE=log")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child failed: %v\n%s", err, out)
	}
}

// After the primary window closes while the app keeps running, renderer
// entry points used outside a window's draw must not dereference it.
func TestRenderer_NoPrimarySurface(t *testing.T) {
	r, err := NewHeadlessRenderer()
	if err != nil {
		t.Skipf("headless renderer unavailable: %v", err)
	}
	defer func() { r.Destroy(); r.ReleaseInstance() }()
	r.primary, r.currentSurface = nil, nil

	adapter := &gpuContextAdapter{renderer: r}
	if got := adapter.SurfaceFormat(); got != allowedSurfaceFormat(r.surfaceFormat) {
		t.Errorf("SurfaceFormat = %v, want %v", got, allowedSurfaceFormat(r.surfaceFormat))
	}
	if w, h := r.Size(); w != 0 || h != 0 {
		t.Errorf("Size = %dx%d, want 0x0", w, h)
	}
	r.Clear(0, 0, 0, 1)
	if err := r.DrawTriangle(0, 0, 0, 1); err != nil {
		t.Errorf("DrawTriangle: %v", err)
	}
	r.Resize(10, 10)
	if r.BeginFrame() {
		t.Error("BeginFrame reported a frame with no surface")
	}
	r.EndFrame()
}
