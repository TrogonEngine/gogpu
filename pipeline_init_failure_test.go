package gogpu

import (
	"testing"

	"github.com/gogpu/gpucontext"
	"github.com/gogpu/gputypes"
	"github.com/trogonengine/platform/internal/compositor"
)

// newPipelineFailureRenderer returns a software renderer whose surface
// format has no color aspect, so render pipeline creation fails after the
// shader and layouts were created.
func newPipelineFailureRenderer(t *testing.T) *Renderer {
	t.Helper()
	r, err := NewHeadlessRenderer()
	if err != nil {
		t.Skipf("headless renderer unavailable: %v", err)
	}
	t.Cleanup(func() {
		r.Destroy()
		r.ReleaseInstance()
	})
	r.surfaceFormat = gputypes.TextureFormatDepth32Float
	return r
}

func TestTrianglePipelineInitFailureReleasesAndIsRemembered(t *testing.T) {
	r := newPipelineFailureRenderer(t)

	err := r.initTrianglePipeline()
	if err == nil {
		t.Fatal("initTrianglePipeline succeeded with a depth color target")
	}
	if r.triangleShader != nil || r.trianglePipelineLayout != nil || r.trianglePipeline != nil {
		t.Fatal("failed init kept the resources it had created")
	}

	r.surfaceFormat = gputypes.TextureFormatBGRA8Unorm
	if err2 := r.initTrianglePipeline(); err2 != err { //nolint:errorlint // same value
		t.Fatalf("second init = %v, want the remembered %v", err2, err)
	}
	if r.triangleShader != nil {
		t.Fatal("second init retried a remembered failure")
	}
}

func TestTexturedQuadPipelineInitFailureReleasesAndIsRemembered(t *testing.T) {
	r := newPipelineFailureRenderer(t)

	err := r.initTexturedQuadPipeline()
	if err == nil {
		t.Fatal("initTexturedQuadPipeline succeeded with a depth color target")
	}
	if r.texQuadShader != nil || r.texQuadUniformLayout != nil || r.texQuadTextureLayout != nil ||
		r.texQuadPipelineLayout != nil || r.texQuadPipeline != nil || r.texQuadPipelineInited {
		t.Fatal("failed init kept the resources it had created")
	}

	r.surfaceFormat = gputypes.TextureFormatBGRA8Unorm
	if err2 := r.initTexturedQuadPipeline(); err2 != err { //nolint:errorlint // same value
		t.Fatalf("second init = %v, want the remembered %v", err2, err)
	}
	if r.texQuadShader != nil || r.texQuadPipelineInited {
		t.Fatal("second init retried a remembered failure")
	}
}

// Built-in debug overlays release their pipelines when their surface is
// torn down (window close and Renderer.Destroy).
func TestRenderTargetDestroyReleasesDebugOverlays(t *testing.T) {
	r, err := NewHeadlessRenderer()
	if err != nil {
		t.Skipf("headless renderer unavailable: %v", err)
	}
	t.Cleanup(func() {
		r.Destroy()
		r.ReleaseInstance()
	})

	ws := &RenderTarget{renderer: r}
	damage := &compositor.DamageDebugOverlay{}
	fps := &compositor.FPSDebugOverlay{}
	for _, slot := range []**compositor.OverlayPipeline{&damage.OverlayPipeline, &fps.OverlayPipeline} {
		p, err := compositor.InitOverlayPipeline(r.device, r.surfaceFormat, "Test", compositor.OverlayShaderSource)
		if err != nil {
			t.Fatalf("InitOverlayPipeline: %v", err)
		}
		*slot = p
	}
	ws.debugOverlays = []gpucontext.DebugOverlay{damage, fps}

	ws.destroy()
	if damage.OverlayPipeline != nil || fps.OverlayPipeline != nil {
		t.Fatal("RenderTarget.destroy kept debug overlay pipelines")
	}
	if ws.debugOverlays != nil {
		t.Fatal("RenderTarget.destroy kept the debug overlays")
	}
}
