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
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var localURLAttribute = regexp.MustCompile("(<a href|<img src)=\"([^\"]*)\"")

type markdownDocument struct {
	Body       template.HTML
	HasMermaid bool
}

func convertMarkdown(path string, source []byte) (markdownDocument, error) {
	md := goldmark.New(goldmark.WithExtensions(extension.GFM, mermaidExtension{}), goldmark.WithParserOptions(parser.WithAutoHeadingID()))
	context := parser.NewContext()
	var body bytes.Buffer
	if err := md.Convert(source, &body, parser.WithContext(context)); err != nil {
		return markdownDocument{}, err
	}
	// goldmark omits raw HTML and unsafe links by default, and mermaid blocks escape their source.
	return markdownDocument{
		Body:       template.HTML(resolveLocalURLs(path, body.String())),
		HasMermaid: context.Get(hasMermaidKey) != nil,
	}, nil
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

var (
	mermaidBlockKind = ast.NewNodeKind("MermaidBlock")
	hasMermaidKey    = parser.NewContextKey()
)

type mermaidBlock struct {
	ast.BaseBlock
}

func (n *mermaidBlock) Kind() ast.NodeKind { return mermaidBlockKind }

func (n *mermaidBlock) IsRaw() bool { return true }

func (n *mermaidBlock) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

type mermaidExtension struct{}

func (mermaidExtension) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithASTTransformers(util.Prioritized(mermaidTransformer{}, 100)))
	m.Renderer().AddOptions(renderer.WithNodeRenderers(util.Prioritized(mermaidRenderer{}, 100)))
}

type mermaidTransformer struct{}

func (mermaidTransformer) Transform(document *ast.Document, reader text.Reader, context parser.Context) {
	source := reader.Source()
	var fences []*ast.FencedCodeBlock
	ast.Walk(document, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if fence, ok := n.(*ast.FencedCodeBlock); ok && entering && bytes.EqualFold(fence.Language(source), []byte("mermaid")) {
			fences = append(fences, fence)
		}
		return ast.WalkContinue, nil
	})
	for _, fence := range fences {
		block := &mermaidBlock{}
		block.SetLines(fence.Lines())
		block.SetBlankPreviousLines(fence.HasBlankPreviousLines())
		fence.Parent().ReplaceChild(fence.Parent(), fence, block)
		context.Set(hasMermaidKey, true)
	}
}

type mermaidRenderer struct{}

func (mermaidRenderer) RegisterFuncs(registerer renderer.NodeRendererFuncRegisterer) {
	registerer.Register(mermaidBlockKind, func(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		_, _ = w.WriteString(`<div class="mermaid-block" data-mermaid-state="pending"><pre class="mermaid-source">`)
		lines := n.Lines()
		for i := 0; i < lines.Len(); i++ {
			segment := lines.At(i)
			_, _ = w.Write(util.EscapeHTML(segment.Value(source)))
		}
		_, _ = w.WriteString("</pre></div>\n")
		return ast.WalkSkipChildren, nil
	})
}
