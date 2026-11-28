package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"html/template"
	"path/filepath"
)

const stylesheet = `
:root { color-scheme: light dark; font-family: -apple-system, BlinkMacSystemFont, "Hiragino Kaku Gothic ProN", sans-serif; }
body { max-width: 860px; margin: 0 auto; padding: 32px 24px 96px; line-height: 1.75; overflow-wrap: anywhere; }
header { border-bottom: 1px solid #8886; padding-bottom: 18px; margin-bottom: 38px; }
header strong { display: block; font-size: 1.25rem; }
header small { display: block; color: #777; font-size: .78rem; overflow-wrap: anywhere; }
h1, h2, h3 { line-height: 1.35; margin-top: 1.7em; }
h1 { margin-top: 0; }
a { color: #2876bd; }
img { max-width: 100%; height: auto; }
pre { overflow-x: auto; padding: 16px; border-radius: 8px; background: #8882; line-height: 1.5; }
code { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
:not(pre) > code { background: #8882; padding: .1em .3em; border-radius: 3px; }
table { border-collapse: collapse; display: block; overflow-x: auto; max-width: 100%; }
th, td { border: 1px solid #8888; padding: .45em .7em; }
th { background: #8882; }
blockquote { border-left: 3px solid #8888; padding-left: 1em; margin-left: 0; color: #777; }
ul:has(input[type=checkbox]) { list-style: none; padding-left: 1.5em; }
input[type=checkbox] { margin-left: -1.4em; margin-right: .45em; }
.back-to-top { position: fixed; right: 24px; bottom: 24px; z-index: 1; display: grid; place-items: center; width: 44px; height: 44px; border-radius: 50%; background: #2876bd; color: white; box-shadow: 0 3px 12px #0003; text-decoration: none; font-size: 1.3rem; }
.back-to-top:hover, .back-to-top:focus-visible { background: #185a97; color: white; }
.back-to-top[hidden] { display: none; }
@media (prefers-color-scheme: dark) { a { color: #79b8ef; } header small, blockquote { color: #aaa; } }
`

const backToTopScript = `const backToTop = document.querySelector(".back-to-top");
function updateBackToTop() {
  backToTop.hidden = document.documentElement.scrollHeight <= window.innerHeight || window.scrollY < 120;
}
window.addEventListener("scroll", updateBackToTop, { passive: true });
window.addEventListener("resize", updateBackToTop);
updateBackToTop();`

const pageSource = `<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src file: data:; style-src 'unsafe-inline'; script-src{{range .ScriptHashes}} 'sha256-{{.}}'{{end}}">
<title>{{.Title}}</title>
<style>{{.CSS}}</style>
</head>
<body id="mdpeek-top">
<header><strong>{{.Filename}}</strong><small>{{.Path}}</small></header>
<main>{{.Body}}</main>
<a class="back-to-top" href="#mdpeek-top" hidden aria-label="先頭へ戻る">↑</a>
{{range .Scripts}}<script>{{.}}</script>
{{end}}</body>
</html>
`

var pageTemplate = template.Must(template.New("preview").Parse(pageSource))

func render(path string, source []byte, title string) ([]byte, error) {
	doc, err := convertMarkdown(path, source)
	if err != nil {
		return nil, err
	}
	scripts := pageScripts(doc)
	data := struct {
		Title        string
		Filename     string
		Path         string
		Body         template.HTML
		CSS          template.CSS
		Scripts      []template.JS
		ScriptHashes []string
	}{
		Title:        title,
		Filename:     filepath.Base(path),
		Path:         path,
		Body:         doc.Body,
		CSS:          pageStyles(doc),
		Scripts:      scripts,
		ScriptHashes: scriptHashes(scripts),
	}
	var page bytes.Buffer
	if err := pageTemplate.Execute(&page, data); err != nil {
		return nil, err
	}
	return page.Bytes(), nil
}

func pageScripts(doc markdownDocument) []template.JS {
	if !doc.HasMermaid {
		return []template.JS{template.JS(backToTopScript)}
	}
	return []template.JS{template.JS(mermaidLibrary), template.JS(mermaidInitScript), template.JS(backToTopScript)}
}

func pageStyles(doc markdownDocument) template.CSS {
	if !doc.HasMermaid {
		return template.CSS(stylesheet)
	}
	return template.CSS(stylesheet + mermaidStylesheet)
}

func scriptHashes(scripts []template.JS) []string {
	hashes := make([]string, len(scripts))
	for i, script := range scripts {
		digest := sha256.Sum256([]byte(script))
		hashes[i] = base64.StdEncoding.EncodeToString(digest[:])
	}
	return hashes
}
