package main

import (
	"html"
	"regexp"
	"strings"
	"testing"
)

var mermaidBlockElement = regexp.MustCompile(`(?s)<div class="mermaid-block" data-mermaid-state="pending"><pre class="mermaid-source">(.*?)</pre></div>`)

func convert(t *testing.T, source string) markdownDocument {
	t.Helper()
	doc, err := convertMarkdown("/home/user/notes/diagram.md", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// mermaidSources returns the diagram sources of the mermaid blocks in body, in document order, as the reader of the page sees them.
func mermaidSources(body string) []string {
	var sources []string
	for _, match := range mermaidBlockElement.FindAllStringSubmatch(body, -1) {
		sources = append(sources, html.UnescapeString(match[1]))
	}
	return sources
}

func assertMermaidSources(t *testing.T, doc markdownDocument, want ...string) {
	t.Helper()
	if !doc.HasMermaid {
		t.Errorf("HasMermaid = false, want true\n%s", doc.Body)
	}
	got := mermaidSources(string(doc.Body))
	if len(got) != len(want) {
		t.Fatalf("mermaid blocks = %q, want %q\n%s", got, want, doc.Body)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("mermaid block %d source = %q, want %q", i, got[i], want[i])
		}
	}
	if strings.Contains(string(doc.Body), "<code") {
		t.Errorf("mermaid source is also rendered as a code block\n%s", doc.Body)
	}
}

func TestMermaidFenceBecomesAPendingDiagramBlockHoldingItsSource(t *testing.T) {
	doc := convert(t, "本文\n\n```mermaid\ngraph TD\n  A-->B\n```\n")

	want := "<p>本文</p>\n" +
		"<div class=\"mermaid-block\" data-mermaid-state=\"pending\"><pre class=\"mermaid-source\">graph TD\n  A--&gt;B\n</pre></div>\n"
	if string(doc.Body) != want {
		t.Errorf("body = %q, want %q", doc.Body, want)
	}
	if !doc.HasMermaid {
		t.Error("HasMermaid = false, want true")
	}
}

func TestMermaidFenceIsRecognizedRegardlessOfFenceStyleCaseAndInfoStringRest(t *testing.T) {
	fences := map[string]string{
		"tilde fence":         "~~~mermaid\ngraph TD; A-->B\n~~~\n",
		"capitalized name":    "```Mermaid\ngraph TD; A-->B\n```\n",
		"words after name":    "```mermaid title=\"flow\"\ngraph TD; A-->B\n```\n",
		"longer backtick run": "````mermaid\ngraph TD; A-->B\n````\n",
	}
	for name, source := range fences {
		t.Run(name, func(t *testing.T) {
			assertMermaidSources(t, convert(t, source), "graph TD; A-->B\n")
		})
	}
}

func TestMermaidFenceInsideListOrBlockquoteBecomesADiagramBlock(t *testing.T) {
	containers := map[string]string{
		"list item":  "- 手順\n\n  ```mermaid\n  graph TD\n    A-->B\n  ```\n",
		"blockquote": "> 引用\n>\n> ```mermaid\n> graph TD\n>   A-->B\n> ```\n",
	}
	for name, source := range containers {
		t.Run(name, func(t *testing.T) {
			assertMermaidSources(t, convert(t, source), "graph TD\n  A-->B\n")
		})
	}
}

func TestMermaidSourceIsEscapedSoItCannotBreakOutOfTheSourceElement(t *testing.T) {
	source := "flowchart LR\n" +
		"  A[\"日本語のラベル\"] --> B[\"a < b & c > d 'e' \\\"f\\\"\"]\n" +
		"\n" +
		"    B --> C[\"</pre></div><script>alert(1)</script>\"]\n"
	doc := convert(t, "```mermaid\n"+source+"```\n")

	assertMermaidSources(t, doc, source)
	if strings.Contains(string(doc.Body), "<script>") {
		t.Errorf("source markup reached the page unescaped\n%s", doc.Body)
	}
}

func TestEveryMermaidFenceBecomesADiagramBlockInDocumentOrder(t *testing.T) {
	doc := convert(t, "```mermaid\ngraph TD; first\n```\n\n本文\n\n```mermaid\nsequenceDiagram\n  A->>B: second\n```\n\n```mermaid\ngraph LR; third\n```\n")

	assertMermaidSources(t, doc, "graph TD; first\n", "sequenceDiagram\n  A->>B: second\n", "graph LR; third\n")
	if !strings.Contains(string(doc.Body), "<p>本文</p>") {
		t.Errorf("text between diagrams is lost\n%s", doc.Body)
	}
}

func TestEmptyMermaidFenceStillBecomesADiagramBlock(t *testing.T) {
	assertMermaidSources(t, convert(t, "```mermaid\n```\n"), "")
}

func TestDocumentWithoutAMermaidFenceKeepsCodeBlocksAndReportsNoMermaid(t *testing.T) {
	documents := map[string]struct {
		source string
		code   string
	}{
		"word in text":         {"mermaid の図を描く\n", ""},
		"inline code":          {"`mermaid` を使う\n", "<code>mermaid</code>"},
		"other language":       {"```go\n// mermaid\n```\n", "<pre><code class=\"language-go\">// mermaid\n</code></pre>"},
		"longer language name": {"```mermaidx\ngraph TD; A-->B\n```\n", "<pre><code class=\"language-mermaidx\">graph TD; A--&gt;B\n</code></pre>"},
	}
	for name, d := range documents {
		t.Run(name, func(t *testing.T) {
			doc := convert(t, d.source)
			if doc.HasMermaid {
				t.Error("HasMermaid = true, want false")
			}
			if got := mermaidSources(string(doc.Body)); len(got) != 0 {
				t.Errorf("mermaid blocks = %q, want none", got)
			}
			if !strings.Contains(string(doc.Body), d.code) {
				t.Errorf("body = %q, want it to contain %q", doc.Body, d.code)
			}
		})
	}
}
