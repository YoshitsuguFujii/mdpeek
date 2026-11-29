package browsertest

import (
	"strings"
	"testing"
)

func assertRendered(t *testing.T, blocks []block, labels [][]string) {
	t.Helper()
	if len(blocks) != len(labels) {
		t.Fatalf("got %d blocks, want %d", len(blocks), len(labels))
	}
	for i, b := range blocks {
		if b.State != "rendered" || b.Error != "" {
			t.Errorf("block %d: state %q, error %q; want rendered without an error", i, b.State, b.Error)
		}
		if !b.DiagramShown || b.SourceShown {
			t.Errorf("block %d: diagram shown %v, source shown %v; want the diagram in place of its source", i, b.DiagramShown, b.SourceShown)
		}
		for _, label := range labels[i] {
			if !strings.Contains(b.Diagram, label) {
				t.Errorf("block %d: diagram text %q does not show %q", i, b.Diagram, label)
			}
		}
	}
}

func TestDiagramsShowTheLabelsOfTheirSourcesWithoutErrors(t *testing.T) {
	p := openPreview(t, generatePreview(t, "diagrams.md"), light)
	p.waitForDiagrams()
	assertRendered(t, p.blocks(), [][]string{
		{"Request arrives", "Valid?", "yes", "Response sent"},
		{"Alice", "Bob", "Hello Bob", "Hi Alice"},
		{"受付", "承認待ち"},
		{`1 < 2 & 3 > 2 "double" 'single'`},
		{"Indented first", "Indented second"},
	})
}

func TestDiagramsRenderWhateverTheFenceStyleAndInListsAndQuotes(t *testing.T) {
	p := openPreview(t, generatePreview(t, "fences.md"), light)
	p.waitForDiagrams()
	assertRendered(t, p.blocks(), [][]string{
		{"Tilde fence"},
		{"Capital language"},
		{"Info string with more words"},
		{"Inside a list"},
		{"Inside a quote"},
	})
}

func TestDiagramsRenderOfflineWithoutCSPViolationsOrRequestsOfThePage(t *testing.T) {
	p := openPreview(t, generatePreview(t, "diagrams.md"), light)
	p.waitForDiagrams()
	for i, b := range p.blocks() {
		if b.State != "rendered" {
			t.Errorf("block %d: state %q, want rendered", i, b.State)
		}
	}
	if violations := p.cspViolations(); len(violations) != 0 {
		t.Errorf("CSP violations: %q", violations)
	}
	if requests := p.pageRequests(); len(requests) != 0 {
		t.Errorf("requests of the page: %q", requests)
	}
}

func TestDiagramsUseTheDarkThemeOnlyWhenTheSystemIsDark(t *testing.T) {
	for _, c := range []struct {
		scheme colorScheme
		theme  string
		fill   string
	}{
		{light, "default", "rgb(236, 236, 255)"},
		{dark, "dark", "rgb(31, 32, 32)"},
	} {
		t.Run(string(c.scheme), func(t *testing.T) {
			p := openPreview(t, generatePreview(t, "diagrams.md"), c.scheme)
			p.waitForDiagrams()
			if theme := evaluate[string](p, `document.documentElement.dataset.mermaidTheme`); theme != c.theme {
				t.Errorf("theme %q, want %q", theme, c.theme)
			}
			if fill := evaluate[string](p, `getComputedStyle(document.querySelector(".mermaid-diagram .node rect")).fill`); fill != c.fill {
				t.Errorf("node fill %q, want %q", fill, c.fill)
			}
		})
	}
}
