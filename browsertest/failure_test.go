package browsertest

import (
	"strings"
	"testing"

	"github.com/chromedp/cdproto/page"
)

func assertFailed(t *testing.T, index int, b block, source string) {
	t.Helper()
	if b.State != "error" {
		t.Errorf("block %d: state %q, want error", index, b.State)
	}
	if strings.TrimSpace(b.Error) == "" || !b.ErrorShown {
		t.Errorf("block %d: reason %q, shown %v; want a reason that is shown", index, b.Error, b.ErrorShown)
	}
	if strings.TrimSpace(b.Source) != source || !b.SourceShown {
		t.Errorf("block %d: source %q, shown %v; want %q shown", index, b.Source, b.SourceShown, source)
	}
	if b.HasDiagram || b.ErrorIcon {
		t.Errorf("block %d: shows a diagram (%v) or mermaid's error diagram (%v)", index, b.HasDiagram, b.ErrorIcon)
	}
}

func assertTextShown(t *testing.T, p *preview, text string) {
	t.Helper()
	if shown := evaluate[string](p, `document.querySelector("main").innerText`); !strings.Contains(shown, text) {
		t.Errorf("the page does not show %q", text)
	}
}

func TestABrokenDiagramFailsAloneAndTheDiagramsAroundItRender(t *testing.T) {
	p := openPreview(t, generatePreview(t, "failures.md"), light)
	p.waitForDiagrams()
	blocks := p.blocks()
	if len(blocks) != 4 {
		t.Fatalf("got %d blocks, want 4", len(blocks))
	}
	assertRendered(t, []block{blocks[0], blocks[2]}, [][]string{{"Before the broken one"}, {"After the broken one"}})
	assertFailed(t, 1, blocks[1], "flowchart TD\n  Broken -->")
	if stray := p.strayBodyElements(); len(stray) != 0 {
		t.Errorf("elements left in <body>: %q", stray)
	}
}

func TestAnEmptyDiagramFailsWithoutBreakingThePage(t *testing.T) {
	p := openPreview(t, generatePreview(t, "failures.md"), light)
	p.waitForDiagrams()
	blocks := p.blocks()
	if len(blocks) != 4 {
		t.Fatalf("got %d blocks, want 4", len(blocks))
	}
	assertFailed(t, 3, blocks[3], "")
	assertTextShown(t, p, "The text after the diagrams.")
}

func TestEveryDiagramFailsAndTheTextStaysWhenMermaidCannotBeLoaded(t *testing.T) {
	p := openPreview(t, withoutMermaidLibrary(t, generatePreview(t, "diagrams.md")), light)
	p.waitForDiagrams()
	blocks := p.blocks()
	if len(blocks) != 5 {
		t.Fatalf("got %d blocks, want 5", len(blocks))
	}
	for i, b := range blocks {
		if b.State != "error" || strings.TrimSpace(b.Error) == "" || !b.ErrorShown || !b.SourceShown || b.HasDiagram {
			t.Errorf("block %d: state %q, reason %q shown %v, source shown %v, diagram %v; want an error with its reason and source shown and no diagram", i, b.State, b.Error, b.ErrorShown, b.SourceShown, b.HasDiagram)
		}
	}
	assertTextShown(t, p, "Diagrams")
}

func TestOnlyTheDiagramTypesThatTheBundledMermaidLacksFail(t *testing.T) {
	p := openPreview(t, generatePreview(t, "unsupported.md"), light)
	p.waitForDiagrams()
	blocks := p.blocks()
	if len(blocks) != 4 {
		t.Fatalf("got %d blocks, want 4", len(blocks))
	}
	assertRendered(t, []block{blocks[0], blocks[3]}, [][]string{{"Before the unsupported ones"}, {"After the unsupported ones"}})
	assertFailed(t, 1, blocks[1], "mindmap\n  root((Plans))\n    Idea")
	assertFailed(t, 2, blocks[2], "architecture-beta\n  service api(server)[API]")
	for _, i := range []int{1, 2} {
		if !strings.HasPrefix(blocks[i].Error, "No diagram type detected") {
			t.Errorf("block %d: reason %q, want mermaid's message that it does not know the diagram type", i, blocks[i].Error)
		}
	}
	assertTextShown(t, p, "The text after the diagrams.")
	if stray := p.strayBodyElements(); len(stray) != 0 {
		t.Errorf("elements left in <body>: %q", stray)
	}
}

// The page script is not changed: a script that Chrome adds to the document makes inserting the second diagram throw after it is inserted.
// It replaces Element.prototype.prepend, which the page script inserts a diagram with; if the page stops using prepend, nothing throws and the reason check fails.
const insertionFailsForTheSecondBlock = `const prepend = Element.prototype.prepend;
Element.prototype.prepend = function (...nodes) {
  prepend.apply(this, nodes);
  if (this === document.querySelectorAll(".mermaid-block")[1]) throw new Error("inserting the diagram failed");
};`

func TestADiagramThatFailsAfterItIsInsertedShowsOnlyTheErrorAndTheDiagramsAroundItStayRendered(t *testing.T) {
	p := openPreview(t, generatePreview(t, "diagrams.md"), light,
		call(page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: insertionFailsForTheSecondBlock}))
	p.waitForDiagrams()
	blocks := p.blocks()
	if len(blocks) != 5 {
		t.Fatalf("got %d blocks, want 5", len(blocks))
	}
	assertFailed(t, 1, blocks[1], "sequenceDiagram\n  Alice->>Bob: Hello Bob\n  Bob-->>Alice: Hi Alice")
	if !strings.Contains(blocks[1].Error, "inserting the diagram failed") {
		t.Errorf("block 1: reason %q does not tell what failed", blocks[1].Error)
	}
	assertRendered(t, []block{blocks[0], blocks[2], blocks[3], blocks[4]}, [][]string{{"Request arrives"}, {"受付", "承認待ち"}, {`1 < 2 & 3 > 2 "double" 'single'`}, {"Indented first", "Indented second"}})
}
