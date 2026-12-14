package gogpu

import (
	"testing"

	"github.com/gogpu/gputypes"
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
