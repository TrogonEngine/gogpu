package platform

import (
	"testing"

	"github.com/gogpu/gpucontext"
)

func TestBrowserKeyText(t *testing.T) {
	cases := []struct {
		key  string
		mods gpucontext.Modifiers
		want rune
		ok   bool
	}{
		{"a", 0, 'a', true},
		{"é", 0, 'é', true},
		{"ж", gpucontext.ModShift, 'ж', true},
		{"😀", 0, '😀', true},
		{"Enter", 0, 0, false},
		{"ArrowLeft", 0, 0, false},
		{"c", gpucontext.ModControl, 0, false},
		{"v", gpucontext.ModSuper, 0, false},
		{"@", gpucontext.ModControl | gpucontext.ModAlt, '@', true}, // AltGr
		{"\x7f", 0, 0, false},
	}
	for _, c := range cases {
		got, ok := browserKeyText(c.key, c.mods)
		if got != c.want || ok != c.ok {
			t.Errorf("browserKeyText(%q, %v) = %q, %v; want %q, %v", c.key, c.mods, got, ok, c.want, c.ok)
		}
	}
}

func TestJSPointerButton(t *testing.T) {
	if b := jsPointerButton(0, gpucontext.PointerMove); b != gpucontext.ButtonNone {
		t.Errorf("move with button 0 = %v, want None", b)
	}
	if b := jsPointerButton(-1, gpucontext.PointerMove); b != gpucontext.ButtonNone {
		t.Errorf("move = %v, want None", b)
	}
	want := map[int]gpucontext.Button{
		0: gpucontext.ButtonLeft, 1: gpucontext.ButtonMiddle, 2: gpucontext.ButtonRight,
		3: gpucontext.ButtonX1, 4: gpucontext.ButtonX2, 5: gpucontext.ButtonEraser, 9: gpucontext.ButtonNone,
	}
	for js, b := range want {
		if got := jsPointerButton(js, gpucontext.PointerDown); got != b {
			t.Errorf("down button %d = %v, want %v", js, got, b)
		}
		if got := jsPointerButton(js, gpucontext.PointerUp); got != b {
			t.Errorf("up button %d = %v, want %v", js, got, b)
		}
	}
}

func TestJSPointerButtons(t *testing.T) {
	if got := jsPointerButtons(1 | 2 | 4); got != gpucontext.ButtonsLeft|gpucontext.ButtonsRight|gpucontext.ButtonsMiddle {
		t.Errorf("buttons 7 = %v", got)
	}
	if got := jsPointerButtons(8 | 16 | 32 | 64); got != gpucontext.ButtonsX1|gpucontext.ButtonsX2|gpucontext.ButtonsEraser {
		t.Errorf("buttons 120 = %v", got)
	}
}
