package platform

import (
	"math"

	"github.com/gogpu/gpucontext"
)

// Pure helpers for the macOS input and window code in platform_darwin.go,
// kept free of AppKit calls so that they are tested on every platform.

// NSEventModifierFlags bits. The device-independent bits (16-20) say that some
// key of a kind is down; the device-dependent bits in the low word
// (NX_DEVICE*KEYMASK in IOKit's IOLLEvent.h) tell left from right.
const (
	macFlagCapsLock uint64 = 1 << 16
	macFlagShift    uint64 = 1 << 17
	macFlagControl  uint64 = 1 << 18
	macFlagOption   uint64 = 1 << 19
	macFlagCommand  uint64 = 1 << 20

	macDeviceLCtrl  uint64 = 0x0001
	macDeviceLShift uint64 = 0x0002
	macDeviceRShift uint64 = 0x0004
	macDeviceLCmd   uint64 = 0x0008
	macDeviceRCmd   uint64 = 0x0010
	macDeviceLAlt   uint64 = 0x0020
	macDeviceRAlt   uint64 = 0x0040
	macDeviceRCtrl  uint64 = 0x2000
)

// macModifierKey describes one modifier key of a flagsChanged: event.
type macModifierKey struct {
	key    gpucontext.Key
	own    uint64 // device-dependent bit of this key
	other  uint64 // device-dependent bit of the same kind on the other side
	family uint64 // device-independent bit of the kind
}

// macModifierKeys maps the virtual key codes that send flagsChanged: to
// their key and flag bits.
var macModifierKeys = map[uint16]macModifierKey{
	0x38: {gpucontext.KeyLeftShift, macDeviceLShift, macDeviceRShift, macFlagShift},
	0x3C: {gpucontext.KeyRightShift, macDeviceRShift, macDeviceLShift, macFlagShift},
	0x3B: {gpucontext.KeyLeftControl, macDeviceLCtrl, macDeviceRCtrl, macFlagControl},
	0x3E: {gpucontext.KeyRightControl, macDeviceRCtrl, macDeviceLCtrl, macFlagControl},
	0x3A: {gpucontext.KeyLeftAlt, macDeviceLAlt, macDeviceRAlt, macFlagOption},
	0x3D: {gpucontext.KeyRightAlt, macDeviceRAlt, macDeviceLAlt, macFlagOption},
	0x37: {gpucontext.KeyLeftSuper, macDeviceLCmd, macDeviceRCmd, macFlagCommand},
	0x36: {gpucontext.KeyRightSuper, macDeviceRCmd, macDeviceLCmd, macFlagCommand},
}

// macModifierKeyChange reports which key a flagsChanged: event is for and
// whether it went down, from the event's key code and modifier flags.
//
// The device-dependent bit of the key decides, so releasing one Shift while
// the other is held reports the release. When an event carries no
// device-dependent bit for the kind at all (some virtual keyboards and
// remote-desktop clients), the device-independent bit is used.
//
// Caps Lock sends one flagsChanged: per press, with the flag giving the lock
// state rather than the key state: toggle is true, and the caller reports a
// press and a release together.
func macModifierKeyChange(keyCode uint16, flags uint64) (key gpucontext.Key, pressed, toggle bool) {
	if keyCode == 0x39 {
		return gpucontext.KeyCapsLock, true, true
	}
	m, ok := macModifierKeys[keyCode]
	if !ok {
		return gpucontext.KeyUnknown, false, false
	}
	if flags&(m.own|m.other) == 0 {
		return m.key, flags&m.family != 0, false
	}
	return m.key, flags&m.own != 0, false
}

// macScrollDelta converts NSEvent scrollingDeltaX/Y, where positive moves
// the content right and down (the finger direction), to gpucontext deltas,
// where positive scrolls the view right and down.
func macScrollDelta(dx, dy float64) (float64, float64) {
	return -dx, -dy
}

// macFlipY converts a Cocoa y (bottom-left origin) to a top-left one within
// a span of the given height.
func macFlipY(height, y float64) float64 {
	return height - y
}

// macScaleChanged reports whether the backing scale moved from last, the
// scale seen before (0 when none was), to cur.
func macScaleChanged(last, cur float64) bool {
	return last != 0 && last != cur
}

// macContentSizeLimit converts a min or max content size, where 0 on an axis
// means no limit, to the value for setContentMinSize: / setContentMaxSize:.
// No minimum is 0; no maximum is FLT_MAX, AppKit's default contentMaxSize.
func macContentSizeLimit(width, height int, isMax bool) (float64, float64) {
	limit := func(v int) float64 {
		switch {
		case v > 0:
			return float64(v)
		case isMax:
			return math.MaxFloat32
		default:
			return 0
		}
	}
	return limit(width), limit(height)
}
