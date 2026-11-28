package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRenderedPageIsByteIdenticalToTheRecordedPreview(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		title  string
		golden string
	}{
		{"sample.md titled sample.md", "sample.md", "sample.md", "sample.html"},
		{"sample.md titled レビュー資料", "sample.md", "レビュー資料", "sample-custom-title.html"},
		{"fences-and-links.md titled fences-and-links.md", "fences-and-links.md", "fences-and-links.md", "fences-and-links.html"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			source, err := os.ReadFile(filepath.Join("testdata", c.input))
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(filepath.Join("testdata", c.golden))
			if err != nil {
				t.Fatal(err)
			}
			got, err := render("/home/user/notes/"+c.input, source, c.title)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("rendered page differs from testdata/%s\n--- got ---\n%s", c.golden, got)
			}
		})
	}
}
