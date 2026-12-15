//go:build linux

package wayland

import (
	"slices"
	"syscall"
	"testing"
)

func TestWheelNotchesReachTheInputCallbacks(t *testing.T) {
	type notches struct {
		axis  uint32
		count float64
	}
	var reached []notches
	handle := &LibwaylandHandle{inputCallbacks: &InputCallbacks{
		OnPointerAxisNotches: func(axis uint32, count float64) {
			reached = append(reached, notches{axis, count})
		},
	}}
	previous := inputCallbackHandle
	inputCallbackHandle = handle
	t.Cleanup(func() { inputCallbackHandle = previous })

	minusOne := int32(-1)
	inputPointerAxisDiscreteCb(0, 0, uintptr(PointerAxisVerticalScroll), uintptr(uint32(minusOne)))
	inputPointerAxisValue120Cb(0, 0, uintptr(PointerAxisVerticalScroll), 120)
	inputPointerAxisValue120Cb(0, 0, uintptr(PointerAxisHorizontalScroll), 30)

	want := []notches{
		{PointerAxisVerticalScroll, -1},
		{PointerAxisVerticalScroll, 1},
		{PointerAxisHorizontalScroll, 0.25},
	}
	if !slices.Equal(reached, want) {
		t.Errorf("notches reached: %v, want %v", reached, want)
	}
}

func TestRelativeMotionReachesTheInputCallbacksWithUnacceleratedDeltas(t *testing.T) {
	type motion struct {
		timeUs                       uint64
		dx, dy, dxUnaccel, dyUnaccel float64
	}
	var reached []motion
	handle := &LibwaylandHandle{inputCallbacks: &InputCallbacks{
		OnRelativePointerMotion: func(timeUs uint64, dx, dy, dxUnaccel, dyUnaccel float64) {
			reached = append(reached, motion{timeUs, dx, dy, dxUnaccel, dyUnaccel})
		},
	}}
	previous := inputCallbackHandle
	inputCallbackHandle = handle
	t.Cleanup(func() { inputCallbackHandle = previous })

	// wl_fixed_t is 24.8: 12.5 = 3200, -6 = -1536, 5 = 1280, -2.25 = -576.
	fixed := func(v int32) uintptr { return uintptr(uint32(v)) }
	relativePointerMotionCb(0, 0, 1, 2, fixed(3200), fixed(-1536), fixed(1280), fixed(-576))

	want := []motion{{1<<32 | 2, 12.5, -6, 5, -2.25}}
	if !slices.Equal(reached, want) {
		t.Errorf("relative motion reached: %v, want %v", reached, want)
	}
}

// The compositor hands the client a keymap fd per keymap event; it must be
// closed whether or not anyone handles the event.
func TestKeymapFDIsClosed(t *testing.T) {
	previous := inputCallbackHandle
	t.Cleanup(func() { inputCallbackHandle = previous })

	for _, handle := range []*LibwaylandHandle{
		nil,
		{inputCallbacks: &InputCallbacks{}},
		{inputCallbacks: &InputCallbacks{OnKeyboardKeymap: func(uint32, int, uint32) {}}},
	} {
		inputCallbackHandle = handle
		var p [2]int
		if err := syscall.Pipe2(p[:], syscall.O_CLOEXEC); err != nil {
			t.Fatal(err)
		}
		inputKeyboardKeymapCb(0, 0, uintptr(KeyboardKeymapFormatXKBV1), uintptr(p[0]), 0)
		var buf [1]byte
		syscall.Close(p[1])
		if _, err := syscall.Read(p[0], buf[:]); err != syscall.EBADF {
			t.Errorf("keymap fd still open (read err %v)", err)
			syscall.Close(p[0])
		}
	}
}
