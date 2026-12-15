package compositor

import (
	"testing"
	"time"

	"github.com/gogpu/gpucontext"
)

// An application that redraws on every frame the overlay requests must not
// keep the synthetic flash alive forever: the fade finishes and the overlay
// stops asking for frames.
func TestSyntheticFlashFadesWhileOverlayDrivesFrames(t *testing.T) {
	gpuWork := true
	o := &DamageDebugOverlay{HasGPUWork: &gpuWork, Mode: DamageDebugMode{Log: false}}

	if !o.Draw(gpucontext.DebugOverlayContext{}) {
		t.Fatal("first frame with GPU work did not flash")
	}
	deadline := time.Now().Add(DamageFlashDuration + time.Second)
	for o.Draw(gpucontext.DebugOverlayContext{}) { // the app draws again each time
		if time.Now().After(deadline) {
			t.Fatal("overlay kept requesting frames after the flash should have faded")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// A later frame the application drew by itself flashes again.
	if !o.Draw(gpucontext.DebugOverlayContext{}) {
		t.Error("new GPU work after the fade did not flash")
	}
}
