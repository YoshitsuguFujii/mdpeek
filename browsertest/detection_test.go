package browsertest

import (
	"slices"
	"strings"
	"testing"
)

// The tests in this file make each detector see what it looks for, so that a check that finds nothing means something.

func TestAnInlineEventHandlerThatRunsSetsTheMarkerThatTheSecurityTestsRead(t *testing.T) {
	p := openPreview(t, writePage(t, `<!doctype html><img src="missing.png" onerror="window.__pwned = true">`), light)
	if err := p.poll(`window.__pwned === true`); err != nil {
		t.Errorf("window.__pwned is not set after the handler ran: %v", err)
	}
}

func TestAScriptThatTheCSPRefusesIsReportedAsACSPViolation(t *testing.T) {
	p := openPreview(t, writePage(t, `<!doctype html><meta http-equiv="Content-Security-Policy" content="script-src 'sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA='"><script>document.title = "ran";</script>`), light)
	if err := p.poll(`document.readyState === "complete"`); err != nil {
		t.Fatal(err)
	}
	if violations := p.cspViolations(); len(violations) == 0 {
		t.Errorf("no CSP violation reported; console: %q", p.consoleMessages())
	}
}

func TestAnImageFromAnotherHostWithoutCSPIsCountedAsARequestOfThePage(t *testing.T) {
	const external = "http://192.0.2.1/pixel.png"
	p := openPreview(t, writePage(t, `<!doctype html><img src="`+external+`">`), light)
	if err := p.poll(`document.readyState === "complete"`); err != nil {
		t.Fatal(err)
	}
	if requests := p.pageRequests(); !slices.ContainsFunc(requests, func(r string) bool { return strings.HasPrefix(r, external) }) {
		t.Errorf("requests of the page %q do not include %s", requests, external)
	}
}

func TestAFixedElementOverThePageIsReportedAsCoveringIt(t *testing.T) {
	p := openPreview(t, writePage(t, `<!doctype html><header>Header</header><main><h1>Title</h1><p>Text</p></main>
<div style="position: fixed; inset: 0; background: red"></div>`), light)
	covered := p.coveredElements("header", "h1", "p")
	if !slices.Equal(covered, []string{"header", "h1", "p"}) {
		t.Errorf("covered elements %q, want header, h1 and p", covered)
	}
}
