//go:build darwin

package darwin

import "testing"

// CGBitmapContextCreate rejects unsupported pixel formats by returning NULL,
// which left software-rendered windows blank.
func TestCreateCGImageFromRGBA(t *testing.T) {
	pixels := make([]byte, 4*3*2)
	for i := range pixels {
		pixels[i] = byte(i * 9)
	}
	img, err := CreateCGImageFromRGBA(pixels, 3, 2)
	if err != nil {
		t.Fatalf("CreateCGImageFromRGBA: %v", err)
	}
	ReleaseCGImage(img)
}
