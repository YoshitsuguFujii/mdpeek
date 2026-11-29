package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func readReadme(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// lineAfterTitle returns the first non-empty line after the "# " title, where a reader looks for the other language.
func lineAfterTitle(t *testing.T, name string) string {
	t.Helper()
	lines := strings.Split(readReadme(t, name), "\n")
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "# ") {
		t.Fatalf("%s does not start with a title", name)
	}
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) != "" {
			return line
		}
	}
	t.Fatalf("%s has nothing after its title", name)
	return ""
}

func TestEachReadmeLinksToTheOtherLanguageRightAfterItsTitle(t *testing.T) {
	for name, link := range map[string]string{
		"README.md":    "[日本語はこちら](README_jp.md)",
		"README_jp.md": "[English](README.md)",
	} {
		if line := lineAfterTitle(t, name); !strings.Contains(line, link) {
			t.Errorf("%s: the line after the title is %q, want a link %s", name, line, link)
		}
	}
}

func TestEachReadmeNamesTheBundledMermaidVersion(t *testing.T) {
	want := recordedField(t, "version")
	for _, mention := range []struct {
		name    string
		pattern *regexp.Regexp
	}{
		{"@mermaid-js/tiny@<version>", regexp.MustCompile("@mermaid-js/tiny@([0-9][^\\s`)]*)")},
		{"mermaid <version>", regexp.MustCompile(`\bmermaid ([0-9][^\s)）]*)`)},
	} {
		for _, name := range []string{"README.md", "README_jp.md"} {
			versions := mention.pattern.FindAllStringSubmatch(readReadme(t, name), -1)
			if len(versions) == 0 {
				t.Errorf("%s does not name %s", name, mention.name)
			}
			for _, version := range versions {
				if version[1] != want {
					t.Errorf("%s names %s as %s, MERMAID_VERSION records %s", name, mention.name, version[1], want)
				}
			}
		}
	}
}
