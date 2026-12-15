package gogpu

import (
	"image"
	"testing"

	"github.com/trogonengine/platform/internal/compositor"
)

// Debug overlays draw outside the content damage, so a frame they drew into
// is presented whole.
func TestPresentDamageWholeWhenOverlaysDrew(t *testing.T) {
	src := &compositor.DamageSource{Rects: []image.Rectangle{image.Rect(0, 0, 10, 10)}}
	sources := []*compositor.DamageSource{src}
	if got := presentDamage(sources, false); len(got) != 1 {
		t.Fatalf("damage without overlays = %v, want the source rect", got)
	}
	if got := presentDamage(sources, true); got != nil {
		t.Fatalf("damage with overlays = %v, want nil (whole surface)", got)
	}
}
