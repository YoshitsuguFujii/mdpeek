package browsertest

import "testing"

func TestAWideDiagramScrollsInsideItsBlockWithoutWideningThePage(t *testing.T) {
	p := openPreview(t, generatePreview(t, "wide.md"), light)
	p.waitForDiagrams()
	size := evaluate[struct{ DiagramScroll, DiagramClient, PageScroll, Viewport int }](p, `(() => {
  const diagram = document.querySelector(".mermaid-diagram");
  return { DiagramScroll: diagram.scrollWidth, DiagramClient: diagram.clientWidth, PageScroll: document.documentElement.scrollWidth, Viewport: window.innerWidth };
})()`)
	if size.DiagramScroll <= size.DiagramClient {
		t.Errorf("diagram scroll width %d does not exceed its width %d; the diagram was shrunk to fit", size.DiagramScroll, size.DiagramClient)
	}
	if size.PageScroll > size.Viewport {
		t.Errorf("page scroll width %d exceeds the viewport %d", size.PageScroll, size.Viewport)
	}
}
