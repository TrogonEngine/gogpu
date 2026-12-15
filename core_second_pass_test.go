package gogpu

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/gogpu/gpucontext"
	"github.com/trogonengine/platform/input"
	"github.com/trogonengine/platform/internal/platform"
)

// queuedManager delivers a fixed list of events from PollEvents.
type queuedManager struct {
	mockManager
	events  []platform.Event
	waits   int
	wakeups int
	mu      sync.Mutex
	// wake, when set, makes WaitEvents block until WakeUp.
	wake chan struct{}
}

func (m *queuedManager) PollEvents() platform.Event {
	if len(m.events) == 0 {
		return platform.Event{}
	}
	ev := m.events[0]
	m.events = m.events[1:]
	return ev
}

func (m *queuedManager) WaitEvents() {
	m.waits++
	if m.wake != nil {
		<-m.wake
	}
}

func (m *queuedManager) WakeUp() {
	m.mu.Lock()
	m.wakeups++
	m.mu.Unlock()
	if m.wake != nil {
		select {
		case m.wake <- struct{}{}:
		default:
		}
	}
}

// A closed *Window must not reach its platform window again: on X11 a
// destroyed secondary window's methods act on the primary window.
func TestClosedWindowDropsItsPlatformWindow(t *testing.T) {
	app := newTestApp()
	app.renderLoop = &mockRenderLoop{}
	mw := &mockWindow{visible: true, width: 100, height: 100}
	w := &Window{id: app.windowManager.allocate(), platformID: platform.NewWindowID(), platWindow: mw}
	app.windowManager.add(w)

	app.closeSecondaryWindow(w.id)

	if w.platWindow != nil {
		t.Fatal("closed window still holds its platform window")
	}
	if mw.visible {
		t.Error("closed window was not hidden")
	}
	w.Close()
	w.Show()
	w.SetSize(10, 10)
	if mw.closed || mw.visible || mw.width != 100 {
		t.Error("a method of the closed window reached the platform window")
	}
}

// A button with no input.MouseButton (Wayland BTN_TASK, macOS button 6) is
// not a left click.
func TestUnknownMouseButtonIsNotLeft(t *testing.T) {
	app := newTestApp()
	var legacy []gpucontext.MouseButton
	app.eventSource.OnMousePress(func(b gpucontext.MouseButton, _, _ float64) { legacy = append(legacy, b) })

	app.dispatchPointerEvent(&platform.Event{
		Type: platform.EventPointerDown,
		Pointer: gpucontext.PointerEvent{
			Type: gpucontext.PointerDown, PointerType: gpucontext.PointerTypeMouse, Button: gpucontext.ButtonNone,
		},
	})

	if app.inputState.Mouse().Pressed(input.MouseButtonLeft) {
		t.Error("unknown button pressed the left button")
	}
	if len(legacy) != 0 {
		t.Errorf("legacy OnMousePress got %v for an unknown button", legacy)
	}
}

// PrimaryWindow().SetOnResize must fire on primary-window resizes.
func TestPrimaryWindowSetOnResizeFires(t *testing.T) {
	app := newTestApp()
	pid := platform.NewWindowID()
	pw := &mockWindow{windowID: pid, width: 100, height: 100}
	app.platWindow = pw
	app.renderLoop = &mockRenderLoop{}
	app.primaryPlatformID = pid
	app.primaryWindow = &Window{id: app.windowManager.allocate(), platformID: pid, platWindow: pw}
	app.windowManager.add(app.primaryWindow)

	var got [2]int
	app.primaryWindow.SetOnResize(func(w, h int) { got = [2]int{w, h} })
	app.manager = &queuedManager{events: []platform.Event{{
		Type: platform.EventResize, WindowID: pid, Width: 300, Height: 200, PhysicalWidth: 300, PhysicalHeight: 200,
	}}}

	app.processEventsMultiThread()

	if got != [2]int{300, 200} {
		t.Fatalf("primary window resize callback got %v, want [300 200]", got)
	}
}

// RequestRedraw is safe from any goroutine, including while Run starts.
func TestRequestRedrawConcurrentWithRunStart(t *testing.T) {
	app := NewApp(DefaultConfig())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 1000 {
			app.RequestRedraw()
		}
	}()
	app.invalidator.setWakeup(func() {})
	<-done
	if !app.invalidator.Consume() {
		t.Error("redraw request lost")
	}
}

// With an animation running and nothing to draw, the loop waits for the next
// frame tick instead of spinning.
func TestAnimatingLoopWaitsForFrameTick(t *testing.T) {
	app := newTestApp()
	m := &queuedManager{wake: make(chan struct{}, 1)}
	app.manager = m
	app.renderLoop = &mockRenderLoop{}
	app.animations.StartAnimation()
	_ = app.invalidator.Consume()
	app.lastFrame = time.Now()

	start := time.Now()
	app.runFrame()

	if m.waits != 1 {
		t.Fatalf("WaitEvents calls = %d, want 1 (a paced wait)", m.waits)
	}
	if d := time.Since(start); d < frameTickInterval/2 {
		t.Errorf("frame took %v, want about one tick (%v)", d, frameTickInterval)
	}
}

// Every open window minimized: nothing paces continuous rendering, so the
// loop must wait instead of spinning.
func TestMinimizedContinuousLoopWaits(t *testing.T) {
	app := newTestApp()
	app.config.ContinuousRender = true
	m := &queuedManager{}
	app.manager = m
	app.renderLoop = &mockRenderLoop{}
	w := addTestWindow(app, platform.NewWindowID())
	w.platWindow = &mockWindow{} // 0×0
	app.lastFrame = time.Now()

	if !app.noWindowHasArea() {
		t.Fatal("a 0×0 window counts as having area")
	}
	app.runFrame()
	if m.waits != 1 {
		t.Fatalf("WaitEvents calls = %d, want 1", m.waits)
	}
	w.platWindow = &mockWindow{width: 10, height: 10}
	if app.noWindowHasArea() {
		t.Error("a 10×10 window counts as minimized")
	}
}

func TestPlatformWindowConfigForwardsLimits(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MinWidth, cfg.MinHeight, cfg.MaxWidth, cfg.MaxHeight = 1, 2, 3, 4
	cfg.AppID = "io.example.App"
	pc := platformWindowConfig(cfg, cfg.GraphicsAPI)
	if pc.AppID != cfg.AppID {
		t.Errorf("AppID = %q, want %q", pc.AppID, cfg.AppID)
	}
	if pc.MinWidth != 1 || pc.MinHeight != 2 || pc.MaxWidth != 3 || pc.MaxHeight != 4 {
		t.Fatalf("limits not forwarded: %+v", pc)
	}
}

// Focus loss resets the gesture recognizer: touch-ups after it never come.
func TestFocusLossResetsGestures(t *testing.T) {
	app := newTestApp()
	es := app.eventSource
	es.OnGesture(func(gpucontext.GestureEvent) {})
	for _, id := range []int{2, 3} {
		app.dispatchPointerEvent(&platform.Event{Type: platform.EventPointerDown, Pointer: gpucontext.PointerEvent{
			Type: gpucontext.PointerDown, PointerID: id, PointerType: gpucontext.PointerTypeTouch,
		}})
	}
	active := func() int {
		es.gestureRecognizer.mu.Lock()
		defer es.gestureRecognizer.mu.Unlock()
		return len(es.gestureRecognizer.activePointers)
	}
	if es.gestureRecognizer == nil || active() != 2 {
		t.Skip("gesture recognizer not tracking pointers in this configuration")
	}
	app.handleFocusEvent(&platform.Event{Type: platform.EventFocus, Focused: false})
	if n := active(); n != 0 {
		t.Fatalf("active pointers after focus loss = %d, want 0", n)
	}
}

// A lost surface is rebuilt; when that keeps failing, the loss escalates to
// device loss instead of the loop spinning on it forever.
func TestLostSurfaceIsRecreatedAndEscalates(t *testing.T) {
	r := &Renderer{}
	ws := &RenderTarget{renderer: r, platWindow: &mockWindow{width: 10, height: 10}, state: SurfaceLost, lostFails: 1}

	old := recreateSurfaceFn
	defer func() { recreateSurfaceFn = old }()
	attempts := 0
	recreateSurfaceFn = func(*RenderTarget) error { attempts++; return errTestRecreate }

	for range maxSurfaceRecoverAttempts {
		if ws.ensureFrameStarted() {
			t.Fatal("frame started on a surface that could not be rebuilt")
		}
		ws.resetLazyState()
	}
	if attempts == 0 {
		t.Fatal("the lost surface was never rebuilt")
	}
	if r.loss.deviceErr.Load() == nil {
		t.Fatalf("after %d failed rebuilds (lostFails %d) no device loss was recorded", attempts, ws.lostFails)
	}
}

var errTestRecreate = errors.New("test: surface rebuild failed")

// failingWindowManager initializes but cannot create a window.
type failingWindowManager struct {
	mockManager
	destroyed bool
}

func (m *failingWindowManager) CreateWindow(platform.Config) (platform.PlatformWindow, error) {
	return nil, errTestRecreate
}
func (m *failingWindowManager) Destroy() { m.destroyed = true }

// A window that cannot be created must not leak the initialized platform
// (its display connection and process state).
func TestInitPlatformReleasesManagerWhenWindowFails(t *testing.T) {
	m := &failingWindowManager{}
	old := newPlatformManagerFn
	newPlatformManagerFn = func() platform.PlatformManager { return m }
	defer func() { newPlatformManagerFn = old }()

	if _, err := NewApp(DefaultConfig()).initPlatform(); err == nil {
		t.Fatal("initPlatform succeeded without a window")
	}
	if !m.destroyed {
		t.Error("platform manager leaked after CreateWindow failed")
	}
}
