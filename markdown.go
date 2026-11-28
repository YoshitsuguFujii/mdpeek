package main

import (
	"bytes"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
)

var localURLAttribute = regexp.MustCompile("(<a href|<img src)=\"([^\"]*)\"")

func convertMarkdown(path string, source []byte) (string, error) {
	md := goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithParserOptions(parser.WithAutoHeadingID()))
	var body bytes.Buffer
	if err := md.Convert(source, &body); err != nil {
		return "", err
	}
	base := &url.URL{Scheme: "file", Path: filepath.Dir(path) + string(os.PathSeparator)}
	return localURLAttribute.ReplaceAllStringFunc(body.String(), func(attribute string) string {
		match := localURLAttribute.FindStringSubmatch(attribute)
		reference, err := url.Parse(html.UnescapeString(match[2]))
		if err != nil || reference.Scheme != "" || reference.Host != "" || reference.Path == "" {
			return attribute
		}
		return match[1] + "=\"" + html.EscapeString(base.ResolveReference(reference).String()) + "\""
	}), nil
}
