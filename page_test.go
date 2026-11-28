package main

import (
	"crypto/sha256"
	"encoding/base64"
	"html"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	documentWithMermaid          = "# 図\n\n```mermaid\ngraph TD\n  A-->B\n```\n"
	documentNamingMermaid        = "# 図\n\n`mermaid` の図は\n\n```mermaidx\ngraph TD\n```\n"
	documentNotMentioningMermaid = "# 図\n\n本文\n"
)

var (
	scriptElement = regexp.MustCompile(`(?s)<script([^>]*)>(.*?)</script>`)
	cspContent    = regexp.MustCompile(`<meta http-equiv="Content-Security-Policy" content="([^"]*)">`)
	scriptSource  = regexp.MustCompile(`script-src([^;]*)`)
	styleElement  = regexp.MustCompile(`(?s)<style>(.*?)</style>`)
	titleElement  = regexp.MustCompile(`<title>.*?</title>`)
	backToTopLink = regexp.MustCompile(`<a class="back-to-top"[^>]*>.*?</a>`)
	idAttribute   = regexp.MustCompile(` id="([^"]*)"`)
	diagramID     = regexp.MustCompile(`mermaid\.render\("([^"]*)" \+ n\+\+`)
)

func renderPage(t *testing.T, source, title string) string {
	t.Helper()
	page, err := render("/home/user/notes/diagram.md", []byte(source), title)
	if err != nil {
		t.Fatal(err)
	}
	return string(page)
}

func inlineScripts(t *testing.T, page string) []string {
	t.Helper()
	var scripts []string
	for _, match := range scriptElement.FindAllStringSubmatch(page, -1) {
		if match[1] != "" {
			t.Errorf("script element has attributes %q", match[1])
		}
		scripts = append(scripts, match[2])
	}
	return scripts
}

func TestEveryInlineScriptIsAllowedByExactlyOneCSPHashAndNothingElseIs(t *testing.T) {
	for name, source := range map[string]string{"with mermaid": documentWithMermaid, "without mermaid": documentNamingMermaid} {
		t.Run(name, func(t *testing.T) {
			page := renderPage(t, source, "diagram.md")
			var hashes []string
			for _, script := range inlineScripts(t, page) {
				digest := sha256.Sum256([]byte(script))
				hashes = append(hashes, "'sha256-"+base64.StdEncoding.EncodeToString(digest[:])+"'")
			}
			policy := html.UnescapeString(cspContent.FindStringSubmatch(page)[1])
			allowed := strings.Fields(scriptSource.FindStringSubmatch(policy)[1])
			slices.Sort(hashes)
			slices.Sort(allowed)
			if !slices.Equal(allowed, hashes) {
				t.Errorf("script-src allows %q, inline scripts hash to %q", allowed, hashes)
			}
		})
	}
}

// The browser turns CR into LF and NUL into U+FFFD before it hashes an inline script, so either would make its CSP hash miss.
func TestNoInlineScriptHasACarriageReturnOrNUL(t *testing.T) {
	for name, source := range map[string]string{"with mermaid": documentWithMermaid, "without mermaid": documentNamingMermaid} {
		t.Run(name, func(t *testing.T) {
			for i, script := range inlineScripts(t, renderPage(t, source, "diagram.md")) {
				if n := strings.Count(script, "\r") + strings.Count(script, "\x00"); n > 0 {
					t.Errorf("script %d has %d carriage returns or NULs", i, n)
				}
			}
		})
	}
}

func TestPageWithMermaidRunsTheLibraryThenTheInitializerThenTheBackToTopScript(t *testing.T) {
	scripts := inlineScripts(t, renderPage(t, documentWithMermaid, "diagram.md"))
	backToTop := inlineScripts(t, renderPage(t, documentNotMentioningMermaid, "diagram.md"))

	if len(scripts) != 3 {
		t.Fatalf("page has %d scripts, want 3", len(scripts))
	}
	if !strings.HasPrefix(scripts[0], "/*!") || !strings.HasSuffix(scripts[0], readAsset(t, "mermaid.min.js")) {
		t.Error("first script is not the bundled mermaid with its license comment")
	}
	if scripts[1] != mermaidInitScript {
		t.Error("second script is not the initializer")
	}
	if scripts[2] != backToTop[0] {
		t.Error("last script is not the back-to-top script")
	}
}

func TestBundledMermaidCarriesTheNoticeOfEveryBundledPackage(t *testing.T) {
	library := inlineScripts(t, renderPage(t, documentWithMermaid, "diagram.md"))[0]
	comment, _, closed := strings.Cut(strings.TrimPrefix(library, "/*!"), "*/")
	if !closed {
		t.Fatal("license comment is not closed")
	}
	for _, pkg := range strings.Fields(readAsset(t, "mermaid.bundled.txt")) {
		if !strings.Contains(comment, pkg+" ") {
			t.Errorf("license comment does not name %s", pkg)
		}
	}
}

func TestPageWithoutAMermaidBlockCarriesNoMermaidScriptStyleOrNotice(t *testing.T) {
	page := renderPage(t, documentNamingMermaid, "diagram.md")
	plain := renderPage(t, documentNotMentioningMermaid, "diagram.md")

	if scripts := inlineScripts(t, page); len(scripts) != 1 {
		t.Errorf("page has %d scripts, want only the back-to-top script", len(scripts))
	}
	if got, want := styleElement.FindStringSubmatch(page)[1], styleElement.FindStringSubmatch(plain)[1]; got != want {
		t.Errorf("style differs from a page that does not mention mermaid:\n%s", got)
	}
	if strings.Contains(page, "@mermaid-js/tiny@") {
		t.Error("page carries the mermaid notice")
	}
}

func TestPageWithMermaidAddsItsStyleAfterTheCommonStyle(t *testing.T) {
	style := styleElement.FindStringSubmatch(renderPage(t, documentWithMermaid, "diagram.md"))[1]
	common := styleElement.FindStringSubmatch(renderPage(t, documentNotMentioningMermaid, "diagram.md"))[1]

	if !strings.HasPrefix(style, common) || len(style) == len(common) {
		t.Errorf("style of a page with mermaid does not extend the common style:\n%s", style)
	}
}

func TestTitleAndBackToTopButtonDoNotDependOnMermaid(t *testing.T) {
	with := renderPage(t, documentWithMermaid, "レビュー資料")
	without := renderPage(t, documentNotMentioningMermaid, "レビュー資料")

	if got := titleElement.FindString(with); got != "<title>レビュー資料</title>" || got != titleElement.FindString(without) {
		t.Errorf("title with mermaid = %q, without = %q", got, titleElement.FindString(without))
	}
	if got, want := backToTopLink.FindString(with), backToTopLink.FindString(without); got == "" || got != want {
		t.Errorf("back-to-top button with mermaid = %q, without = %q", got, want)
	}
}

// Before drawing, mermaid removes the elements whose id is the diagram id, "d" + it or "i" + it.
func TestNoHeadingIDCanBeRemovedAsADiagramID(t *testing.T) {
	page := renderPage(t, "# Mermaid 0\n\n## dmermaid 0\n\n## imermaid 0\n\n```mermaid\ngraph TD\n```\n", "diagram.md")
	prefix := diagramID.FindStringSubmatch(mermaidInitScript)
	if prefix == nil {
		t.Fatal("initializer does not call mermaid.render with an id prefix")
	}

	for _, id := range idAttribute.FindAllStringSubmatch(page, -1) {
		if strings.Contains(id[1], prefix[1]) {
			t.Errorf("heading id %q can be removed as a diagram id with the prefix %q", id[1], prefix[1])
		}
	}
}
