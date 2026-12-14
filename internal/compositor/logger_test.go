package compositor

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

// Compositor messages go to the logger set through SetLogger, never to the
// global slog default.
func TestLoggerIsPackageScoped(t *testing.T) {
	if logger().Enabled(context.Background(), slog.LevelError) {
		t.Fatal("default compositor logger is not silent")
	}
	var buf bytes.Buffer
	SetLogger(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { SetLogger(nil) })

	logger().Error("compositor test message")
	if !strings.Contains(buf.String(), "compositor test message") {
		t.Fatalf("message missing from the configured logger: %q", buf.String())
	}
	SetLogger(nil)
	if logger().Enabled(context.Background(), slog.LevelError) {
		t.Fatal("SetLogger(nil) did not restore the silent logger")
	}
}
