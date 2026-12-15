//go:build windows

package platform

import "testing"

func TestDlgBuildFilterSpec(t *testing.T) {
	tests := []struct {
		name string
		exts []string
		want string
	}{
		{
			name: "already glob-prefixed",
			exts: []string{"*.png", "*.jpg"},
			want: "*.png;*.jpg",
		},
		{
			name: "bare extensions",
			exts: []string{"png", "jpg"},
			want: "*.png;*.jpg",
		},
		{
			name: "dot-prefixed",
			exts: []string{".png", ".gif"},
			want: "*.png;*.gif",
		},
		{
			name: "mixed formats",
			exts: []string{"*.png", "jpg", ".gif"},
			want: "*.png;*.jpg;*.gif",
		},
		{
			name: "single extension",
			exts: []string{"pdf"},
			want: "*.pdf",
		},
		{
			name: "nil slice falls back to wildcard",
			exts: nil,
			want: defaultFilterPattern,
		},
		{
			name: "empty slice falls back to wildcard",
			exts: []string{},
			want: defaultFilterPattern,
		},
		{
			name: "blank entries are skipped",
			exts: []string{"", "*.", "."},
			want: defaultFilterPattern,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := dlgBuildFilterSpec(tt.exts)
			if got != tt.want {
				t.Errorf("dlgBuildFilterSpec(%v) = %q, want %q", tt.exts, got, tt.want)
			}
		})
	}
}

func TestDlgDefaultExtension(t *testing.T) {
	tests := []struct {
		name    string
		filters []FileTypeFilter
		want    string
	}{
		{"no filters", nil, ""},
		{"dotted", []FileTypeFilter{{Name: "PNG", Extensions: []string{".png", ".apng"}}}, "png"},
		{"glob", []FileTypeFilter{{Name: "JPEG", Extensions: []string{"*.jpg"}}}, "jpg"},
		{"bare", []FileTypeFilter{{Name: "Text", Extensions: []string{"txt"}}}, "txt"},
		{"first filter only", []FileTypeFilter{{Name: "A", Extensions: []string{"a"}}, {Name: "B", Extensions: []string{"b"}}}, "a"},
		{"skips empty", []FileTypeFilter{{Name: "Go", Extensions: []string{"", ".go"}}}, "go"},
		{"wildcard", []FileTypeFilter{{Name: "All", Extensions: []string{"*.*"}}}, ""},
		{"no extensions", []FileTypeFilter{{Name: "None"}}, ""},
	}
	for _, tt := range tests {
		if got := dlgDefaultExtension(tt.filters); got != tt.want {
			t.Errorf("%s: dlgDefaultExtension = %q, want %q", tt.name, got, tt.want)
		}
	}
}
