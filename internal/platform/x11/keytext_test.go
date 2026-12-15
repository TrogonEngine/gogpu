//go:build linux

package x11

import (
	"testing"

	"github.com/gogpu/gpucontext"
	"github.com/trogonengine/platform/internal/platform/eventqueue"
)

func drainEvents(w *x11Window) []PlatformEvent {
	var out []PlatformEvent
	for {
		ev, ok := w.events.Pop()
		if !ok {
			return out
		}
		out = append(out, ev)
	}
}

// A key without a Key value (evdev 89, ABNT2 /?) still types its text.
func TestUnknownKeyStillTypesText(t *testing.T) {
	p, _ := newRecordedPlatform()
	p.keymap = &KeyboardMapping{MinKeycode: 8, MaxKeycode: 255, KeysymsPerCode: 2, Keysyms: make([]Keysym, 248*2)}
	p.keymap.Keysyms[(97-8)*2] = '/'
	w := p.primary

	p.handleKeyEvent(w, 97, 0, true)
	evs := drainEvents(w)
	if len(evs) != 1 || evs[0].Type != EventTypeChar || evs[0].Char != '/' {
		t.Fatalf("events = %+v, want only Char '/'", evs)
	}
}

func TestISOKeysHaveKeyValues(t *testing.T) {
	for evdev, want := range map[uint8]gpucontext.Key{
		86: gpucontext.KeyIntlBackslash, 124: gpucontext.KeyIntlYen, 121: gpucontext.KeyNumpadComma,
		99: gpucontext.KeyPrintScreen, 127: gpucontext.KeyContextMenu,
	} {
		if got := x11KeycodeToKey(evdev + 8); got != want {
			t.Errorf("evdev %d = %v, want %v", evdev, got, want)
		}
	}
}

// Ctrl+A is a shortcut: the server-keymap path must not type "a".
func TestServerKeymapCtrlTypesNothing(t *testing.T) {
	p, _ := newRecordedPlatform()
	p.keymap = &KeyboardMapping{MinKeycode: 8, MaxKeycode: 255, KeysymsPerCode: 2, Keysyms: make([]Keysym, 248*2)}
	p.keymap.Keysyms[(38-8)*2] = 'a'
	w := p.primary

	p.handleKeyEvent(w, 38, x11ModControl, true)
	for _, ev := range drainEvents(w) {
		if ev.Type == EventTypeChar {
			t.Fatalf("Ctrl+A typed %q", ev.Char)
		}
	}
}

// AltGr (Mod5) picks the first group's third level, core column 4.
func TestServerKeymapAltGrLevel3(t *testing.T) {
	km := &KeyboardMapping{MinKeycode: 24, MaxKeycode: 24, KeysymsPerCode: 6,
		Keysyms: []Keysym{'q', 'Q', 0, 0, '@', 0x7a9 /* Greek Omega */}}
	w := &x11Window{events: newTestQueue()}
	if !dispatchServerKeymapText(w, km, 24, 0, 0, true) {
		t.Fatal("AltGr+q typed nothing")
	}
	if evs := drainEvents(w); len(evs) != 1 || evs[0].Char != '@' {
		t.Fatalf("AltGr+q = %+v, want '@'", evs)
	}
	if got := km.KeycodeToKeysymLevel(24, false, false, 0, false); got != 'q' {
		t.Fatalf("plain q = %#x", got)
	}
}

func newTestQueue() *eventqueue.Queue[PlatformEvent] {
	return eventqueue.New[PlatformEvent](eventqueue.DefaultCapacity)
}
