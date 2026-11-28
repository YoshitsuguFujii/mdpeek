package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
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

func TestBundledMermaidAndNoticeCannotEndTheInlineScriptEarly(t *testing.T) {
	notice := readAsset(t, "mermaid.NOTICE.txt")
	if strings.Contains(notice, "*/") {
		t.Error("assets/mermaid.NOTICE.txt contains */, which would end the license comment")
	}
	for name, text := range map[string]string{"mermaid.NOTICE.txt": notice, "mermaid.min.js": readAsset(t, "mermaid.min.js")} {
		lower := strings.ToLower(text)
		if strings.Contains(lower, "</script") {
			t.Errorf("assets/%s contains </script", name)
		}
		if open := strings.Index(lower, "<!--"); open >= 0 && strings.Contains(lower[open:], "<script") {
			t.Errorf("assets/%s contains <!-- followed by <script", name)
		}
	}
}
