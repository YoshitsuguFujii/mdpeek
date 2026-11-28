package main

import (
	"crypto/sha256"
	"encoding/hex"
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
		if id := pnpmPackageID(match[1], match[2]); !listed[id] && !missing[id] {
			missing[id] = true
			t.Errorf("assets/mermaid.min.js contains the path of %s, which assets/mermaid.bundled.txt lacks", id)
		}
	}
}

// pnpmPackageID reads name@version from the directory pnpm installs a package in, such as d3-transition@3.0.1_d3-selection@3.0.0.
func pnpmPackageID(dir, name string) string {
	version, _, _ := strings.Cut(dir[len(strings.ReplaceAll(name, "/", "+"))+1:], "_")
	return name + "@" + version
}
