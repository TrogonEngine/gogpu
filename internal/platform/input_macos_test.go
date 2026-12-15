package platform

import (
	"math"
	"testing"

	"github.com/gogpu/gpucontext"
)

func TestMacModifierKeyChangeUsesDeviceBits(t *testing.T) {
	cases := []struct {
		name        string
		keyCode     uint16
		flags       uint64
		wantKey     gpucontext.Key
		wantPressed bool
	}{
		{"left shift down", 0x38, macFlagShift | macDeviceLShift, gpucontext.KeyLeftShift, true},
		{"left shift up", 0x38, 0, gpucontext.KeyLeftShift, false},
		{"right shift down", 0x3C, macFlagShift | macDeviceRShift, gpucontext.KeyRightShift, true},
		// Releasing one Shift while the other is held: the combined flag
		// stays set, the device bit of the released key does not.
		{"left shift up, right held", 0x38, macFlagShift | macDeviceRShift, gpucontext.KeyLeftShift, false},
		{"right shift up, left held", 0x3C, macFlagShift | macDeviceLShift, gpucontext.KeyRightShift, false},
		{"left ctrl down", 0x3B, macFlagControl | macDeviceLCtrl, gpucontext.KeyLeftControl, true},
		{"right ctrl down", 0x3E, macFlagControl | macDeviceRCtrl, gpucontext.KeyRightControl, true},
		{"right ctrl up, left held", 0x3E, macFlagControl | macDeviceLCtrl, gpucontext.KeyRightControl, false},
		{"left alt down", 0x3A, macFlagOption | macDeviceLAlt, gpucontext.KeyLeftAlt, true},
		{"right alt down", 0x3D, macFlagOption | macDeviceRAlt, gpucontext.KeyRightAlt, true},
		{"left cmd up, right held", 0x37, macFlagCommand | macDeviceRCmd, gpucontext.KeyLeftSuper, false},
		{"right cmd down", 0x36, macFlagCommand | macDeviceRCmd, gpucontext.KeyRightSuper, true},
		// No device bits at all: fall back to the combined flag.
		{"shift down, no device bits", 0x3C, macFlagShift, gpucontext.KeyRightShift, true},
		{"shift up, no device bits", 0x3C, 0, gpucontext.KeyRightShift, false},
		{"not a modifier", 0x00, macFlagShift, gpucontext.KeyUnknown, false},
	}
	for _, c := range cases {
		key, pressed, toggle := macModifierKeyChange(c.keyCode, c.flags)
		if key != c.wantKey || pressed != c.wantPressed || toggle {
			t.Errorf("%s: got (%v, %v, toggle %v), want (%v, %v, toggle false)",
				c.name, key, pressed, toggle, c.wantKey, c.wantPressed)
		}
	}
}

func TestMacModifierKeyChangeCapsLockToggles(t *testing.T) {
	for _, flags := range []uint64{macFlagCapsLock, 0} {
		key, pressed, toggle := macModifierKeyChange(0x39, flags)
		if key != gpucontext.KeyCapsLock || !pressed || !toggle {
			t.Errorf("flags %#x: got (%v, %v, toggle %v), want (CapsLock, true, toggle true)",
				flags, key, pressed, toggle)
		}
	}
}

func TestMacScrollDeltaPositiveScrollsRightAndDown(t *testing.T) {
	// Fingers (or the wheel) moving the content left and up scroll the view
	// right and down: AppKit reports negative deltas for that.
	dx, dy := macScrollDelta(-3, -2)
	if dx != 3 || dy != 2 {
		t.Errorf("macScrollDelta(-3, -2) = (%v, %v), want (3, 2)", dx, dy)
	}
}

func TestMacFlipY(t *testing.T) {
	if got := macFlipY(600, 0); got != 600 {
		t.Errorf("macFlipY(600, 0) = %v, want 600", got)
	}
	if got := macFlipY(600, 450); got != 150 {
		t.Errorf("macFlipY(600, 450) = %v, want 150", got)
	}
}

func TestMacScaleChanged(t *testing.T) {
	cases := []struct {
		last, cur float64
		want      bool
	}{
		{0, 2, false}, // first observation
		{2, 2, false},
		{2, 1, true},
		{1, 2, true},
	}
	for _, c := range cases {
		if got := macScaleChanged(c.last, c.cur); got != c.want {
			t.Errorf("macScaleChanged(%v, %v) = %v, want %v", c.last, c.cur, got, c.want)
		}
	}
}

func TestMacContentSizeLimitPerAxis(t *testing.T) {
	const noMax = math.MaxFloat32
	cases := []struct {
		w, h         int
		isMax        bool
		wantW, wantH float64
	}{
		{800, 600, false, 800, 600},
		{800, 0, false, 800, 0},
		{0, 0, false, 0, 0},
		{800, 600, true, 800, 600},
		{800, 0, true, 800, noMax}, // no height limit, not a 0 maximum
		{0, 600, true, noMax, 600},
		{0, 0, true, noMax, noMax},
		{-1, 0, true, noMax, noMax},
	}
	for _, c := range cases {
		w, h := macContentSizeLimit(c.w, c.h, c.isMax)
		if w != c.wantW || h != c.wantH {
			t.Errorf("macContentSizeLimit(%d, %d, %v) = (%v, %v), want (%v, %v)",
				c.w, c.h, c.isMax, w, h, c.wantW, c.wantH)
		}
	}
}
