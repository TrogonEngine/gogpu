package compositor

import (
	"testing"

	"github.com/gogpu/gputypes"
	wgpu "github.com/trogonengine/gpu"
	"github.com/trogonengine/gpu/wgputest"
)

// badColorFormat has no color aspect, so render pipeline creation fails
// after the shader and layouts were already created.
const badColorFormat = gputypes.TextureFormatDepth32Float

func newTestDevice(t *testing.T) *wgpu.Device {
	t.Helper()
	device, _, cleanup, err := wgputest.NewNoopDevice()
	if err != nil {
		t.Fatalf("NewNoopDevice: %v", err)
	}
	t.Cleanup(cleanup)
	return device
}

func TestBlitPipelineInitFailureReleasesAndIsRemembered(t *testing.T) {
	device := newTestDevice(t)
	var bp BlitPipeline

	err := bp.Init(device, badColorFormat, OverlayShaderSource)
	if err == nil {
		t.Fatal("Init succeeded with a depth color target")
	}
	if bp.shader != nil || bp.uniformLayout != nil || bp.textureLayout != nil || bp.pipelineLayout != nil {
		t.Fatal("failed Init kept the resources it had created")
	}
	if bp.Inited {
		t.Fatal("failed Init marked the pipeline initialized")
	}

	// A later call must not retry (and re-create the shader and layouts).
	if err2 := bp.Init(device, gputypes.TextureFormatBGRA8Unorm, OverlayShaderSource); err2 != err { //nolint:errorlint // same value
		t.Fatalf("second Init = %v, want the remembered %v", err2, err)
	}
	if bp.shader != nil || bp.Inited {
		t.Fatal("second Init retried a remembered failure")
	}

	// Destroy forgets the failure.
	bp.Destroy()
	if err := bp.Init(device, gputypes.TextureFormatBGRA8Unorm, OverlayShaderSource); err != nil {
		t.Fatalf("Init after Destroy: %v", err)
	}
	bp.Destroy()
}

func TestInitOverlayPipelineFailureReleases(t *testing.T) {
	device := newTestDevice(t)
	p := &OverlayPipeline{}
	if err := p.init(device, badColorFormat, "Test", OverlayShaderSource); err == nil {
		t.Fatal("init succeeded with a depth color target")
	}
	if p.shader == nil || p.pipelineLayout == nil {
		t.Fatal("test precondition: init should fail after creating the shader and layouts")
	}
	p.Destroy()
	if p.shader != nil || p.uniformLayout != nil || p.pipelineLayout != nil {
		t.Fatal("Destroy kept partially created resources")
	}

	if got, err := InitOverlayPipeline(device, badColorFormat, "Test", OverlayShaderSource); err == nil || got != nil {
		t.Fatalf("InitOverlayPipeline = %v, %v; want nil and an error", got, err)
	}
}

func TestOverlayPipelineInitFailureIsRemembered(t *testing.T) {
	device := newTestDevice(t)
	var p *OverlayPipeline
	var failed error

	var ok bool
	if ok, failed = ensureOverlayPipeline(&p, failed, device, badColorFormat, "Test"); ok {
		t.Fatal("ensureOverlayPipeline succeeded with a depth color target")
	}
	if failed == nil || p != nil {
		t.Fatalf("failure not remembered: failed=%v p=%v", failed, p)
	}
	// Even with a usable format the remembered failure stops a retry.
	if ok, failed = ensureOverlayPipeline(&p, failed, device, gputypes.TextureFormatBGRA8Unorm, "Test"); ok || p != nil || failed == nil {
		t.Fatal("ensureOverlayPipeline retried a remembered failure")
	}

	failed = nil
	if ok, failed = ensureOverlayPipeline(&p, failed, device, gputypes.TextureFormatBGRA8Unorm, "Test"); !ok || p == nil {
		t.Fatalf("ensureOverlayPipeline failed with a usable format: %v", failed)
	}
	p.Destroy()
	if p.pipeline != nil || p.Inited {
		t.Fatal("Destroy kept the pipeline")
	}
	p.Destroy() // idempotent
}

func TestDebugOverlaysDestroyReleasePipeline(t *testing.T) {
	device := newTestDevice(t)
	for _, tc := range []struct {
		name    string
		overlay interface {
			Destroy()
			pipeline() *OverlayPipeline
		}
	}{
		{name: "damage", overlay: &DamageDebugOverlay{}},
		{name: "fps", overlay: &FPSDebugOverlay{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := InitOverlayPipeline(device, gputypes.TextureFormatBGRA8Unorm, tc.name, OverlayShaderSource)
			if err != nil {
				t.Fatalf("InitOverlayPipeline: %v", err)
			}
			switch o := tc.overlay.(type) {
			case *DamageDebugOverlay:
				o.OverlayPipeline = p
			case *FPSDebugOverlay:
				o.OverlayPipeline = p
			}
			tc.overlay.Destroy()
			if tc.overlay.pipeline() != nil {
				t.Fatal("Destroy kept the overlay pipeline")
			}
			if p.pipeline != nil || p.shader != nil || p.uniformBuffer != nil || p.Inited {
				t.Fatal("Destroy did not release the pipeline resources")
			}
			tc.overlay.Destroy() // idempotent, nil pipeline
		})
	}
}

func (o *DamageDebugOverlay) pipeline() *OverlayPipeline { return o.OverlayPipeline }
func (o *FPSDebugOverlay) pipeline() *OverlayPipeline    { return o.OverlayPipeline }
