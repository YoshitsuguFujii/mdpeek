package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRenderedPageIsByteIdenticalToTheRecordedPreview(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("testdata", "sample.md"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		title  string
		golden string
	}{
		{"title defaults to the file name", "sample.md", "sample.html"},
		{"title given by the title option", "レビュー資料", "sample-custom-title.html"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join("testdata", c.golden))
			if err != nil {
				t.Fatal(err)
			}
			got, err := render("/home/user/notes/sample.md", source, c.title)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("rendered page differs from testdata/%s\n--- got ---\n%s", c.golden, got)
			}
		})
	}
}
