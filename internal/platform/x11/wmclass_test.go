//go:build linux

package x11

import "testing"

// TestWMClass: a window's WM_CLASS carries the application ID, so a
// desktop entry's StartupWMClass finds it; no ID keeps the old names.
func TestWMClass(t *testing.T) {
	for _, c := range []struct{ id, instance, class string }{
		{"", "gogpu", "GoGPU"},
		{"gogpu", "gogpu", "GoGPU"},
		{"io.github.example.Game", "io.github.example.Game", "io.github.example.Game"},
	} {
		if i, k := WMClass(c.id); i != c.instance || k != c.class {
			t.Errorf("WMClass(%q) = %q, %q; want %q, %q", c.id, i, k, c.instance, c.class)
		}
	}
}
