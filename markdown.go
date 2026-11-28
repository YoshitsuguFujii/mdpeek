package main

import (
	"bytes"
	"html"
	"html/template"
	"net/url"
	"os"
	"path/filepath"
	"regexp"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
)

var localURLAttribute = regexp.MustCompile("(<a href|<img src)=\"([^\"]*)\"")

type markdownDocument struct {
	Body template.HTML
}

func convertMarkdown(path string, source []byte) (markdownDocument, error) {
	md := goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithParserOptions(parser.WithAutoHeadingID()))
	var body bytes.Buffer
	if err := md.Convert(source, &body); err != nil {
		return markdownDocument{}, err
	}
	// goldmark omits raw HTML and unsafe links by default.
	return markdownDocument{Body: template.HTML(resolveLocalURLs(path, body.String()))}, nil
}

func resolveLocalURLs(path, body string) string {
	base := &url.URL{Scheme: "file", Path: filepath.Dir(path) + string(os.PathSeparator)}
	return localURLAttribute.ReplaceAllStringFunc(body, func(attribute string) string {
		match := localURLAttribute.FindStringSubmatch(attribute)
		reference, err := url.Parse(html.UnescapeString(match[2]))
		if err != nil || reference.Scheme != "" || reference.Host != "" || reference.Path == "" {
			return attribute
		}
		return match[1] + "=\"" + html.EscapeString(base.ResolveReference(reference).String()) + "\""
	})
}
