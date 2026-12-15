//go:build windows

package platform

import (
	"testing"

	"github.com/trogonengine/platform/internal/platform/eventqueue"
)

func TestTextPercent(t *testing.T) {
	for _, tt := range []struct {
		percent uint32
		ok      bool
		want    uint32
	}{{0, false, 100}, {100, true, 100}, {125, true, 125}, {225, true, 225}, {0, true, 100}, {900, true, 225}} {
		if got := textPercent(tt.percent, tt.ok); got != tt.want {
			t.Errorf("textPercent(%d, %v) = %d, want %d", tt.percent, tt.ok, got, tt.want)
		}
	}
}

// The text size has nothing of the display's scale, and a change is an event.
func TestFontScaleChange(t *testing.T) {
	p := &windowsPlatform{events: eventqueue.New[Event](eventqueue.DefaultCapacity)}
	if got := p.FontScale(); got != 1 {
		t.Errorf("FontScale() = %v before it is known", got)
	}
	p.updateTextSize()
	if got := p.FontScale(); got < 1 || got > 2.25 {
		t.Errorf("FontScale() = %v", got)
	}
	if e := p.dequeueEvent(); e.Type != EventNone {
		t.Errorf("event %v for the first one", e.Type)
	}
	p.textPercent.Store(99)
	p.updateTextSize()
	if e := p.dequeueEvent(); e.Type != EventFontScaleChanged {
		t.Errorf("event %v, want EventFontScaleChanged", e.Type)
	}
}
