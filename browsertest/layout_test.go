package browsertest

import (
	"testing"

	"github.com/chromedp/chromedp"
)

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

func TestTheBackToTopButtonAppearsOnScrollAfterATallDiagramLengthensAShortDocument(t *testing.T) {
	p := openPreview(t, generatePreview(t, "tall.md"), light)
	p.waitForDiagrams()
	assertRendered(t, p.blocks(), [][]string{{"Step 1", "Step 30"}})
	p.do(chromedp.Evaluate[chromedp.Void](`window.scrollTo(0, 400)`))
	if err := p.poll(`!document.querySelector(".back-to-top").hidden`); err != nil {
		t.Errorf("the back-to-top button stays hidden after scrolling: %v", err)
	}
}

func TestALocalImageLoadsInADocumentWithADiagram(t *testing.T) {
	p := openPreview(t, generatePreview(t, "images.md"), light)
	p.waitForDiagrams()
	assertRendered(t, p.blocks(), [][]string{{"Next to an image"}})
	if err := p.poll(`document.querySelector("main img").complete`); err != nil {
		t.Fatal(err)
	}
	if width := evaluate[int](p, `document.querySelector("main img").naturalWidth`); width != 40 {
		t.Errorf("image natural width %d, want the 40 of the file", width)
	}
}

func TestTheTitleOptionNamesTheTabOfADocumentWithDiagrams(t *testing.T) {
	p := openPreview(t, generatePreview(t, "diagrams.md", "--title", "Review notes"), light)
	p.waitForDiagrams()
	if title := evaluate[string](p, `document.title`); title != "Review notes" {
		t.Errorf("title %q, want Review notes", title)
	}
}
