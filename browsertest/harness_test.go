package browsertest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/log"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

const (
	defaultChromePath = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	viewportWidth     = 1024
	viewportHeight    = 768
)

var (
	mdpeekBinary  string
	browser       context.Context
	chromeMissing string
)

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "mdpeek-browsertest-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	mdpeekBinary = filepath.Join(dir, "mdpeek")
	build := exec.Command("go", "build", "-o", mdpeekBinary, ".")
	build.Dir = ".."
	if output, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build mdpeek: %v\n%s", err, output)
		return 1
	}

	chrome := os.Getenv("MDPEEK_TEST_CHROME")
	if chrome == "" {
		chrome = defaultChromePath
	}
	if _, err := os.Stat(chrome); err != nil {
		chromeMissing = fmt.Sprintf("Chrome is not available at %s (set MDPEEK_TEST_CHROME to its path): %v", chrome, err)
		return m.Run()
	}
	options := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(chrome),
		chromedp.Flag("host-resolver-rules", "MAP * ~NOTFOUND"),
	)
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), options...)
	defer cancelAllocator()
	ctx, cancel := chromedp.NewContext(allocator)
	defer cancel()
	if err := chromedp.Do(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "start Chrome at %s: %v\n", chrome, err)
		return 1
	}
	browser = ctx
	return m.Run()
}

func generatePreview(t *testing.T, document string, args ...string) string {
	t.Helper()
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	// mdpeek asks osascript whether Chrome is open; no output means a tab was added, so nothing opens.
	for name, script := range map[string]string{"osascript": "#!/bin/sh\ncat >/dev/null\n", "open": "#!/bin/sh\n"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	source, err := filepath.Abs(filepath.Join("testdata", document))
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(mdpeekBinary, append(args, source)...)
	command.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "MDPEEK_OUTPUT_DIR="+filepath.Join(root, "output"))
	var stderr strings.Builder
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		t.Fatalf("mdpeek %s: %v: %s", document, err, stderr.String())
	}
	return strings.TrimSpace(string(output))
}

var (
	cspMeta       = regexp.MustCompile(`<meta http-equiv="Content-Security-Policy"[^>]*>\n`)
	libraryScript = regexp.MustCompile(`(?s)<script>/\*!.*?</script>\n`)
)

// withoutCSP and withoutMermaidLibrary are the deliberate changes to the generated HTML; every other test opens it as is.
func withoutCSP(t *testing.T, path string) string {
	return transformed(t, path, cspMeta)
}

func withoutMermaidLibrary(t *testing.T, path string) string {
	return transformed(t, path, libraryScript)
}

func transformed(t *testing.T, path string, removed *regexp.Regexp) string {
	t.Helper()
	page, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if matches := len(removed.FindAll(page, -1)); matches != 1 {
		t.Fatalf("%s matches %d parts of %s, want 1", removed, matches, path)
	}
	output := filepath.Join(t.TempDir(), filepath.Base(path))
	if err := os.WriteFile(output, removed.ReplaceAll(page, nil), 0600); err != nil {
		t.Fatal(err)
	}
	return output
}

// writePage writes an HTML page that a test builds itself, to check that the detectors detect.
func writePage(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

type colorScheme string

const (
	light colorScheme = "light"
	dark  colorScheme = "dark"
)

// preview is one tab that shows one HTML file, with the console messages and the requests of the page.
type preview struct {
	t        *testing.T
	ctx      context.Context
	mu       sync.Mutex
	messages []string
	requests map[network.RequestID]string
	blocked  map[network.RequestID]bool
}

// beforeLoad runs after the recording starts and before the navigation, such as adding a script to every new document.
func openPreview(t *testing.T, path string, scheme colorScheme, beforeLoad ...chromedp.Action[chromedp.Void]) *preview {
	t.Helper()
	if chromeMissing != "" {
		t.Skip(chromeMissing)
	}
	ctx, cancel := chromedp.NewContext(browser)
	t.Cleanup(cancel)
	p := &preview{t: t, ctx: ctx, requests: map[network.RequestID]string{}, blocked: map[network.RequestID]bool{}}
	if err := chromedp.Listen(ctx, p.record); err != nil {
		t.Fatal(err)
	}
	steps := []chromedp.Action[chromedp.Void]{
		call(network.Enable, network.EnableParams{}),
		call(log.Enable, cdp.Empty{}),
		chromedp.EmulateViewport(viewportWidth, viewportHeight),
		call(emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{{Name: "prefers-color-scheme", Value: string(scheme)}}}),
	}
	steps = append(steps, beforeLoad...)
	steps = append(steps, chromedp.Navigate((&url.URL{Scheme: "file", Path: path}).String()))
	if err := chromedp.Do(ctx, steps...); err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	return p
}

func call[P, R any](command cdp.Command[P, R], params P) chromedp.Action[chromedp.Void] {
	return chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
		_, err := cdp.Call(ctx, t, command, params)
		return err
	})
}

func (p *preview) record(event any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch e := event.(type) {
	case *log.EventEntryAdded:
		p.messages = append(p.messages, e.Entry.Text)
	case *runtime.EventExceptionThrown:
		p.messages = append(p.messages, (&chromedp.ExceptionError{ExceptionDetails: e.ExceptionDetails}).Error())
	case *network.EventRequestWillBeSent:
		p.requests[e.RequestID] = e.Request.URL
	case *network.EventLoadingFailed:
		if e.BlockedReason == network.BlockedReasonCsp {
			p.blocked[e.RequestID] = true
		}
	}
}

func (p *preview) waitForDiagrams() {
	p.t.Helper()
	if err := p.poll(`document.documentElement.dataset.mermaidDone === "1"`); err != nil {
		p.t.Fatalf("diagrams did not finish: %v; console: %q", err, p.consoleMessages())
	}
}

func (p *preview) poll(expression string) error {
	_, err := chromedp.Run(p.ctx, chromedp.Poll[bool](expression, chromedp.WithPollingTimeout(30*time.Second)))
	return err
}

func evaluate[T any](p *preview, expression string, options ...chromedp.EvaluateOption) T {
	p.t.Helper()
	value, err := chromedp.Run(p.ctx, chromedp.Evaluate[T](expression, options...))
	if err != nil {
		p.t.Fatalf("evaluate %s: %v", expression, err)
	}
	return value
}

func (p *preview) do(steps ...chromedp.Action[chromedp.Void]) {
	p.t.Helper()
	if err := chromedp.Do(p.ctx, steps...); err != nil {
		p.t.Fatal(err)
	}
}

func (p *preview) consoleMessages() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.messages...)
}

func (p *preview) cspViolations() []string {
	var violations []string
	for _, message := range p.consoleMessages() {
		if strings.Contains(message, "Content Security Policy") {
			violations = append(violations, message)
		}
	}
	return violations
}

// pageRequests returns the URLs that the page requested outside file: and data:, except the requests that the CSP blocked.
func (p *preview) pageRequests() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var requests []string
	for id, address := range p.requests {
		if strings.HasPrefix(address, "file:") || strings.HasPrefix(address, "data:") || p.blocked[id] {
			continue
		}
		requests = append(requests, address)
	}
	return requests
}

// block is what a reader of the page sees of one mermaid block.
type block struct {
	State        string
	Diagram      string
	HasDiagram   bool
	DiagramShown bool
	Error        string
	ErrorShown   bool
	Source       string
	SourceShown  bool
	ErrorIcon    bool
}

// innerText is not used for the shown flags: it returns the textContent of an element that is not rendered.
func (p *preview) blocks() []block {
	p.t.Helper()
	return evaluate[[]block](p, `[...document.querySelectorAll(".mermaid-block")].map((b) => {
  const shown = (element) => element?.checkVisibility({ opacityProperty: true, visibilityProperty: true }) ?? false;
  return {
    State: b.dataset.mermaidState,
    Diagram: (() => {
      const svg = b.querySelector(".mermaid-diagram svg")?.cloneNode(true);
      svg?.querySelectorAll("style").forEach((style) => style.remove());
      return svg?.textContent ?? "";
    })(),
    HasDiagram: b.querySelector(".mermaid-diagram") !== null,
    DiagramShown: shown(b.querySelector(".mermaid-diagram svg")),
    Error: b.querySelector(".mermaid-error")?.textContent ?? "",
    ErrorShown: shown(b.querySelector(".mermaid-error")),
    Source: b.querySelector(".mermaid-source").textContent,
    SourceShown: shown(b.querySelector(".mermaid-source")),
    ErrorIcon: b.querySelector(".error-icon") !== null,
  };
})`)
}

// strayBodyElements returns the elements directly in <body> that the page does not put there, such as what mermaid leaves behind.
func (p *preview) strayBodyElements() []string {
	p.t.Helper()
	return evaluate[[]string](p, `[...document.body.children]
  .filter((e) => !["HEADER", "MAIN", "SCRIPT"].includes(e.tagName) && !e.matches("a.back-to-top"))
  .map((e) => e.outerHTML.slice(0, 120))`)
}

// coveredElements returns the selectors whose element is not what a click at its center reaches, such as an element under a fixed overlay.
func (p *preview) coveredElements(selectors ...string) []string {
	p.t.Helper()
	list, err := json.Marshal(selectors)
	if err != nil {
		p.t.Fatal(err)
	}
	return evaluate[[]string](p, `(`+string(list)+`).filter((selector) => {
  const element = document.querySelector(selector);
  if (!element) return true;
  const box = element.getBoundingClientRect();
  const hit = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2);
  return !element.contains(hit);
})`)
}
