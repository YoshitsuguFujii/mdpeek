package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func readAsset(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("assets", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func recordedField(t *testing.T, name string) string {
	t.Helper()
	match := regexp.MustCompile(`(?m)^` + name + `: (.+)$`).FindStringSubmatch(readAsset(t, "MERMAID_VERSION"))
	if match == nil {
		t.Fatalf("MERMAID_VERSION has no %s", name)
	}
	return match[1]
}

func TestBundledMermaidMatchesTheRecordedSHA256(t *testing.T) {
	digest := sha256.Sum256([]byte(readAsset(t, "mermaid.min.js")))
	if got, want := hex.EncodeToString(digest[:]), recordedField(t, "sha256"); got != want {
		t.Errorf("SHA-256 of assets/mermaid.min.js = %s, MERMAID_VERSION records %s", got, want)
	}
}

func TestBundledMermaidShipsItsLicenseAndANoticeForTheRecordedVersion(t *testing.T) {
	if license := readAsset(t, "mermaid.LICENSE"); !strings.Contains(license, "MIT License") {
		t.Errorf("assets/mermaid.LICENSE is not the MIT license of mermaid:\n%s", license)
	}
	if want := "@mermaid-js/tiny@" + recordedField(t, "version") + " "; !strings.Contains(readAsset(t, "mermaid.NOTICE.txt"), want) {
		t.Errorf("assets/mermaid.NOTICE.txt does not name %q", want)
	}
}

func TestEmbeddedMermaidLibraryCannotEndTheInlineScriptEarly(t *testing.T) {
	lower := strings.ToLower(mermaidLibrary)
	if strings.Contains(lower, "</script") {
		t.Error("the embedded mermaid library contains </script")
	}
	if open := strings.Index(lower, "<!--"); open >= 0 && strings.Contains(lower[open:], "<script") {
		t.Error("the embedded mermaid library contains <!-- followed by <script")
	}
	if end, want := strings.Index(mermaidLibrary, "*/"), len("/*!\n"+mermaidNotice); end != want {
		t.Errorf("the license comment ends at %d, before the end of assets/mermaid.NOTICE.txt at %d", end, want)
	}
}

func TestBundledPackageListNamesTheBundleAndMermaidAtTheRecordedVersion(t *testing.T) {
	listed := strings.Split(readAsset(t, "mermaid.bundled.txt"), "\n")
	version := recordedField(t, "version")
	for _, want := range []string{"@mermaid-js/tiny@" + version, "mermaid@" + version} {
		if !slices.Contains(listed, want) {
			t.Errorf("assets/mermaid.bundled.txt lacks %s, so the audit of the list does not cover it", want)
		}
	}
}

func TestBundledPackageListNamesEveryPackagePathLeftInTheBundle(t *testing.T) {
	listed := map[string]bool{}
	for _, line := range strings.Split(readAsset(t, "mermaid.bundled.txt"), "\n") {
		listed[line] = true
	}
	missing := map[string]bool{}
	path := regexp.MustCompile(`node_modules/\.pnpm/([^/"\s]+)/node_modules/((?:@[^/"\s]+/)?[^/"\s]+)/`)
	for _, match := range path.FindAllStringSubmatch(readAsset(t, "mermaid.min.js"), -1) {
		id, err := pnpmPackageID(match[1], match[2])
		if err != nil {
			t.Error(err)
			continue
		}
		if !listed[id] && !missing[id] {
			missing[id] = true
			t.Errorf("assets/mermaid.min.js contains the path of %s, which assets/mermaid.bundled.txt lacks", id)
		}
	}
}

// pnpmPackageID reads name@version from the directory pnpm installs a package in, such as d3-transition@3.0.1_d3-selection@3.0.0.
func pnpmPackageID(dir, name string) (string, error) {
	prefix := strings.ReplaceAll(name, "/", "+") + "@"
	rest, ok := strings.CutPrefix(dir, prefix)
	if !ok {
		return "", fmt.Errorf("the pnpm directory %s of %s does not start with %s; update the extraction before trusting the package list", dir, name, prefix)
	}
	version, _, _ := strings.Cut(rest, "_")
	if version == "" {
		return "", fmt.Errorf("the pnpm directory %s of %s has no version after %s; update the extraction before trusting the package list", dir, name, prefix)
	}
	return name + "@" + version, nil
}

func TestPnpmPackageIDReadsTheNameAndVersionFromThePnpmDirectory(t *testing.T) {
	for _, c := range []struct{ dir, name, want string }{
		{"dompurify@3.4.17", "dompurify", "dompurify@3.4.17"},
		{"@braintree+sanitize-url@7.1.2", "@braintree/sanitize-url", "@braintree/sanitize-url@7.1.2"},
		{"d3-transition@3.0.1_d3-selection@3.0.0", "d3-transition", "d3-transition@3.0.1"},
	} {
		if got, err := pnpmPackageID(c.dir, c.name); err != nil || got != c.want {
			t.Errorf("pnpmPackageID(%q, %q) = %q, %v; want %q", c.dir, c.name, got, err, c.want)
		}
	}
}

func TestPnpmPackageIDRejectsADirectoryThatDoesNotStartWithTheNameAndAnAt(t *testing.T) {
	for _, c := range []struct{ dir, name string }{
		{"d3", "dompurify"},
		{"other@1.0.0", "dompurify"},
		{"dompurify", "dompurify"},
		{"@braintree/sanitize-url@7.1.2", "@braintree/sanitize-url"},
	} {
		if got, err := pnpmPackageID(c.dir, c.name); err == nil {
			t.Errorf("pnpmPackageID(%q, %q) = %q, want an error for a directory of another layout", c.dir, c.name, got)
		}
	}
}

func TestPnpmPackageIDRejectsADirectoryWithoutAVersion(t *testing.T) {
	for _, c := range []struct{ dir, name string }{
		{"dompurify@", "dompurify"},
		{"dompurify@_d3-selection@3.0.0", "dompurify"},
	} {
		if got, err := pnpmPackageID(c.dir, c.name); err == nil {
			t.Errorf("pnpmPackageID(%q, %q) = %q, want an error for a directory without a version", c.dir, c.name, got)
		}
	}
}
