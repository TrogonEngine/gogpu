//go:build linux

package xkb

import "testing"

func TestKeyWithoutModifiers(t *testing.T) {
	const evdevW = 17
	for layout, want := range map[string]uint32{"us": 'w', "fr": 'z'} {
		t.Run(layout, func(t *testing.T) {
			h, err := New()
			if err != nil {
				t.Skipf("libxkbcommon: %v", err)
			}
			defer h.Close()
			if err := h.SetKeymapFromRMLVO("evdev", "pc105", layout, "", ""); err != nil {
				t.Skipf("layout %s: %v", layout, err)
			}
			// Held Shift must not change the answer.
			const evdevLeftShift = 42
			h.UpdateKey(evdevLeftShift, true)
			if got := h.KeyWithoutModifiers(evdevW); got != want {
				t.Errorf("keysym %#x, want %#x", got, want)
			}
		})
	}
}
