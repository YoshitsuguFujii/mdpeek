package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

func TestAWideDiagramScrollsInsideItsBlockWithoutWideningThePage(t *testing.T) {
	p := openPreview(t, generatePreview(t, "wide.md"), light)
	p.waitForDiagrams()
	size := evaluate[struct {
		DiagramScroll, DiagramClient, PageScroll, Viewport int
		CenterX, CenterY                                   float64
	}](p, `(() => {
  const diagram = document.querySelector(".mermaid-diagram");
  const box = diagram.getBoundingClientRect();
  return { DiagramScroll: diagram.scrollWidth, DiagramClient: diagram.clientWidth, PageScroll: document.documentElement.scrollWidth, Viewport: window.innerWidth,
    CenterX: box.left + box.width / 2, CenterY: box.top + box.height / 2 };
})()`)
	if size.DiagramScroll <= size.DiagramClient {
		t.Errorf("diagram scroll width %d does not exceed its width %d; the diagram was shrunk to fit", size.DiagramScroll, size.DiagramClient)
	}
	if size.PageScroll > size.Viewport {
		t.Errorf("page scroll width %d exceeds the viewport %d", size.PageScroll, size.Viewport)
	}
	// A wheel, unlike setting scrollLeft, does not scroll a block whose overflow is hidden.
	// DispatchMouseEventParams omits a zero deltaY, which Chrome requires for a wheel.
	wheel := cdp.Command[map[string]any, cdp.Empty]{Method: input.CommandDispatchMouseEvent}
	p.do(call(wheel, map[string]any{"type": input.DispatchMouseEventTypeMouseWheel, "x": size.CenterX, "y": size.CenterY, "deltaX": 300, "deltaY": 0}))
	if err := p.poll(`document.querySelector(".mermaid-diagram").scrollLeft > 0`); err != nil {
		t.Errorf("a horizontal wheel over the diagram does not scroll it: %v", err)
	}
	if scrolled := evaluate[float64](p, `window.scrollX`); scrolled != 0 {
		t.Errorf("the page scrolled sideways by %v", scrolled)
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
