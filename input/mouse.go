package input

import (
	"math"
	"sync/atomic"
)

// MouseButton represents a mouse button.
type MouseButton uint8

const (
	MouseButtonLeft MouseButton = iota
	MouseButtonRight
	MouseButtonMiddle
	MouseButton4
	MouseButton5
	MouseButtonCount
)

// MouseState holds mouse input state.
// All methods are thread-safe and lock-free: the platform thread writes
// while the game loop polls, and neither ever waits for the other. Each
// (x, y) pair is stored as one 64-bit word, so it is always read whole.
type MouseState struct {
	pos      atomic.Uint64 // current position
	prevPos  atomic.Uint64 // position at the last UpdateFrame
	scroll   atomic.Uint64 // scroll accumulated since the last UpdateFrame
	current  atomic.Uint32 // pressed buttons, one bit per MouseButton
	previous atomic.Uint32 // pressed buttons at the last UpdateFrame
	pressed  atomic.Uint32 // buttons that went down since the last UpdateFrame
	released atomic.Uint32 // buttons that went up since the last UpdateFrame
}

func newMouseState() MouseState {
	return MouseState{}
}

func packXY(x, y float32) uint64 {
	return uint64(math.Float32bits(x))<<32 | uint64(math.Float32bits(y))
}

func unpackXY(v uint64) (x, y float32) {
	return math.Float32frombits(uint32(v >> 32)), math.Float32frombits(uint32(v)) //nolint:gosec // G115: low 32 bits hold y by design
}

// SetPosition sets mouse position (called by platform layer).
// Thread-safe.
func (m *MouseState) SetPosition(x, y float32) {
	m.pos.Store(packXY(x, y))
}

// SetButton sets button state (called by platform layer).
// Thread-safe.
func (m *MouseState) SetButton(button MouseButton, pressed bool) {
	if button >= MouseButtonCount {
		return
	}
	bit := uint32(1) << button
	if pressed {
		if m.current.Or(bit)&bit == 0 {
			m.pressed.Or(bit)
		}
	} else {
		if m.current.And(^bit)&bit != 0 {
			m.released.Or(bit)
		}
	}
}

// SetScroll adds a scroll delta (called by platform layer).
// Thread-safe.
func (m *MouseState) SetScroll(x, y float32) {
	for {
		old := m.scroll.Load()
		sx, sy := unpackXY(old)
		if m.scroll.CompareAndSwap(old, packXY(sx+x, sy+y)) {
			return
		}
	}
}

// Position returns current mouse position.
// Thread-safe.
func (m *MouseState) Position() (x, y float32) {
	return unpackXY(m.pos.Load())
}

// X returns current mouse X position.
// Thread-safe.
func (m *MouseState) X() float32 {
	x, _ := m.Position()
	return x
}

// Y returns current mouse Y position.
// Thread-safe.
func (m *MouseState) Y() float32 {
	_, y := m.Position()
	return y
}

// Delta returns mouse movement since last frame.
// Thread-safe.
func (m *MouseState) Delta() (dx, dy float32) {
	x, y := unpackXY(m.pos.Load())
	px, py := unpackXY(m.prevPos.Load())
	return x - px, y - py
}

// Scroll returns the scroll wheel delta accumulated since the last
// UpdateFrame. Like Delta and JustPressed, it covers the events delivered
// before the frame's update callback, so scroll is seen in the frame it
// arrives in.
// Thread-safe.
func (m *MouseState) Scroll() (x, y float32) {
	return unpackXY(m.scroll.Load())
}

// Pressed returns true if button is currently pressed.
// Thread-safe.
func (m *MouseState) Pressed(button MouseButton) bool {
	if button >= MouseButtonCount {
		return false
	}
	return m.current.Load()&(1<<button) != 0
}

// JustPressed returns true if button went down this frame, even if it was
// released again before the frame read it (a fast click).
// Thread-safe.
func (m *MouseState) JustPressed(button MouseButton) bool {
	if button >= MouseButtonCount {
		return false
	}
	return m.pressed.Load()&(1<<button) != 0
}

// JustReleased returns true if button went up this frame, even if it was
// pressed again before the frame read it.
// Thread-safe.
func (m *MouseState) JustReleased(button MouseButton) bool {
	if button >= MouseButtonCount {
		return false
	}
	return m.released.Load()&(1<<button) != 0
}

// Reset clears the pressed buttons and their frame history. The pointer
// position and scroll deltas stay: the pointer is still where it is, and only
// the button releases may have been lost. Call it when button input continuity
// ends — a window losing focus.
// Thread-safe.
func (m *MouseState) Reset() {
	m.current.Store(0)
	m.previous.Store(0)
	m.pressed.Store(0)
	m.released.Store(0)
}

// UpdateFrame advances the mouse state to the next frame.
// Call this once per frame, after the frame has read its input and before
// processing new events.
// Thread-safe.
func (m *MouseState) UpdateFrame() {
	m.previous.Store(m.current.Load())
	m.pressed.Store(0)
	m.released.Store(0)
	m.prevPos.Store(m.pos.Load())
	m.scroll.Store(0)
}
