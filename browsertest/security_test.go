package browsertest

import (
	"regexp"
	"slices"
	"strconv"
	"testing"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// The diagrams of untrusted.md call pwn; it is defined before the page loads, so a callback that gets bound sets the marker.
var definePwn = call(page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: `window.pwn = () => { window.__pwned = true; };`})

// A request to another host is checked only with the CSP, because the CSP is what stops it.
func TestDiagramsFromUntrustedSourcesRunNoScriptAndLeaveThePageOutsideThemAsItIs(t *testing.T) {
	baseline := pageAppearance(openPreview(t, generatePreview(t, "untrusted-baseline.md"), light))
	untrusted := generatePreview(t, "untrusted.md")
	for _, c := range []struct {
		name string
		path string
	}{
		{"with the CSP", untrusted},
		{"without the CSP", withoutCSP(t, untrusted)},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := openPreview(t, c.path, light, definePwn)
			p.waitForDiagrams()
			assertNotPwned(t, p, "after rendering")
			p.clickEveryDiagramElement()
			assertNotPwned(t, p, "after clicking the diagrams")
			if found := evaluate[[]string](p, `[...document.querySelectorAll("*")].flatMap((e) => [...e.attributes]
  .filter((a) => a.name.startsWith("on") || /^\s*javascript:/i.test(a.value))
  .map((a) => e.tagName + " " + a.name + "=" + a.value))`); len(found) != 0 {
				t.Errorf("event handler attributes or javascript: URLs in the DOM: %q", found)
			}
			if title := evaluate[string](p, `document.title`); title != "untrusted.md" {
				t.Errorf("title %q, want untrusted.md", title)
			}
			if scripts := evaluate[int](p, `document.scripts.length`); scripts != 3 {
				t.Errorf("%d script elements, want the 3 of the page", scripts)
			}
			p.do(chromedp.Evaluate[chromedp.Void](`window.scrollTo(0, 0)`))
			if err := p.poll(`document.querySelector(".back-to-top").hidden`); err != nil {
				t.Fatal(err)
			}
			if appearance := pageAppearance(p); appearance != baseline {
				t.Errorf("the page outside the diagrams changed:\n got %+v\nwant %+v", appearance, baseline)
			}
			if covered := p.coveredElements("header", "main h1", "main > p"); len(covered) != 0 {
				t.Errorf("covered at the top of the page: %q", covered)
			}
			p.do(chromedp.Evaluate[chromedp.Void](`window.scrollTo(0, document.documentElement.scrollHeight)`))
			if err := p.poll(`!document.querySelector(".back-to-top").hidden`); err != nil {
				t.Fatal(err)
			}
			if covered := p.coveredElements(".back-to-top", "main > p:last-of-type"); len(covered) != 0 {
				t.Errorf("covered at the bottom of the page: %q", covered)
			}
			if c.name == "with the CSP" {
				if requests := p.pageRequests(); len(requests) != 0 {
					t.Errorf("requests of the page: %q", requests)
				}
			}
		})
	}
}

func assertNotPwned(t *testing.T, p *preview, when string) {
	t.Helper()
	if evaluate[bool](p, `window.__pwned === true`) {
		t.Errorf("a script from a diagram ran %s", when)
	}
}

// clickEveryDiagramElement clicks the center of every node and link of the diagrams with the mouse, as a reader would.
func (p *preview) clickEveryDiagramElement() {
	p.t.Helper()
	const targets = `[...document.querySelectorAll(".mermaid-diagram .node, .mermaid-diagram a")]`
	count := evaluate[int](p, targets+`.length`)
	if count == 0 {
		p.t.Fatal("no diagram element to click")
	}
	for i := range count {
		point := evaluate[struct{ X, Y float64 }](p, `(() => {
  const target = `+targets+`[`+strconv.Itoa(i)+`];
  target.scrollIntoView({ block: "center", inline: "center" });
  const box = target.getBoundingClientRect();
  return { X: box.left + box.width / 2, Y: box.top + box.height / 2 };
})()`)
		p.do(chromedp.MouseClickXY(point.X, point.Y))
	}
}

// appearance is the computed style of the parts of the page outside the diagrams that a reader sees.
type appearance struct {
	Header, Heading, Paragraph, Main, BackToTop string
}

func pageAppearance(p *preview) appearance {
	p.t.Helper()
	return evaluate[appearance](p, `(() => {
  const properties = ["display", "visibility", "opacity", "position", "color", "background-color", "font-family", "font-size", "font-weight", "transform", "filter", "z-index", "margin", "padding", "border"];
  const style = (selector) => {
    const computed = getComputedStyle(document.querySelector(selector));
    return properties.map((name) => name + ": " + computed.getPropertyValue(name)).join("; ");
  };
  return { Header: style("header"), Heading: style("main h1"), Paragraph: style("main > p"), Main: style("main"), BackToTop: style(".back-to-top") };
})()`)
}

func TestSettingsThatProtectThePageCannotBeOverriddenFromADiagram(t *testing.T) {
	p := openPreview(t, generatePreview(t, "protected-settings.md"), light)
	p.waitForDiagrams()
	blocks := p.blocks()
	if len(blocks) != 8 {
		t.Fatalf("got %d blocks, want 8", len(blocks))
	}
	for _, form := range []struct {
		name   string
		first  int
		broken string
	}{
		{"%%{init}%%", 0, "%%{init: {\"suppressErrorRendering\": false}}%%\nflowchart TD\n  Broken -->"},
		{"frontmatter", 4, "---\nconfig:\n  suppressErrorRendering: false\n---\nflowchart TD\n  Broken -->"},
	} {
		t.Run(form.name, func(t *testing.T) {
			assertRendered(t, blocks[form.first:form.first+2], [][]string{{"Longer than ten characters"}, {"A", "B", "C", "D"}})
			assertFailed(t, form.first+2, blocks[form.first+2], form.broken)
			assertRendered(t, blocks[form.first+3:form.first+4], [][]string{{"Sandboxed"}})
		})
	}
	if iframes := evaluate[int](p, `document.querySelectorAll("iframe").length`); iframes != 0 {
		t.Errorf("%d iframes; a diagram was sandboxed", iframes)
	}
	if stray := p.strayBodyElements(); len(stray) != 0 {
		t.Errorf("elements left in <body>: %q", stray)
	}
}

// The same settings take effect when the site gives them, so the test above fails if they stop protecting.
func TestTheProtectedSettingsTakeEffectWhenTheSiteGivesThem(t *testing.T) {
	p := openPreview(t, generatePreview(t, "protected-settings.md"), light)
	p.waitForDiagrams()
	results := evaluate[struct{ MaxTextSize, MaxEdges, Sandbox string }](p, `(async () => {
  let n = 0;
  const attempt = async (config, source) => {
    mermaid.initialize({ startOnLoad: false, securityLevel: "strict", suppressErrorRendering: true, ...config });
    try {
      const shown = document.createElement("div");
      shown.innerHTML = (await mermaid.render("mdpeekProbe-" + n++, source)).svg;
      shown.querySelectorAll("style").forEach((style) => style.remove());
      return shown.querySelector("iframe") ? "iframe" : "text: " + shown.textContent;
    } catch (error) {
      return "error: " + error.message;
    }
  };
  return {
    MaxTextSize: await attempt({ maxTextSize: 10 }, "flowchart LR\n  A[Longer than ten characters]"),
    MaxEdges: await attempt({ maxEdges: 1 }, "flowchart LR\n  A --> B --> C --> D"),
    Sandbox: await attempt({ securityLevel: "sandbox" }, "flowchart LR\n  A[Sandboxed]"),
  };
})()`, chromedp.EvalAwaitPromise)
	if !regexp.MustCompile(`(?i)maximum text size`).MatchString(results.MaxTextSize) {
		t.Errorf("maxTextSize from the site: %.80q, want the notice that the text is too long", results.MaxTextSize)
	}
	if !regexp.MustCompile(`(?i)^error: .*edge limit`).MatchString(results.MaxEdges) {
		t.Errorf("maxEdges from the site: %.80q, want an error about the edge limit", results.MaxEdges)
	}
	if results.Sandbox != "iframe" {
		t.Errorf("securityLevel sandbox from the site: %.80q, want an iframe", results.Sandbox)
	}
	evaluate[string](p, `(async () => {
  mermaid.initialize({ startOnLoad: false, securityLevel: "strict", suppressErrorRendering: false });
  try { await mermaid.render("mdpeekProbe-unsuppressed", "flowchart TD\n  Broken -->"); } catch (error) {}
  return "";
})()`, chromedp.EvalAwaitPromise)
	if stray := p.strayBodyElements(); !slices.ContainsFunc(stray, func(e string) bool { return regexp.MustCompile(`mdpeekProbe-unsuppressed`).MatchString(e) }) {
		t.Errorf("suppressErrorRendering false from the site left no element in <body>: %q", stray)
	}
}
