// Package render turns lesson Markdown into safe HTML on the server.
package render

import (
	"bytes"
	"html/template"
	"strings"

	"github.com/alecthomas/chroma/v2"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Renderer converts lesson Markdown to HTML. Raw HTML in the Markdown is
// dropped and dangerous link targets (javascript:, data:) are removed,
// because goldmark runs without its unsafe option.
type Renderer struct {
	md goldmark.Markdown
}

// New returns a renderer. mediaURL is the URL prefix of the media route,
// for example "/media/". Image and link targets that point into the
// offline/ media folder get this prefix.
func New(mediaURL string) *Renderer {
	return &Renderer{md: goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithASTTransformers(util.Prioritized(mediaLinks{prefix: mediaURL}, 100))),
		goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(codeBlocks{}, 100))),
	)}
}

// HTML renders markdown. The result is safe to put into a page as is.
func (r *Renderer) HTML(markdown string) (template.HTML, error) {
	var buf bytes.Buffer
	if err := r.md.Convert([]byte(markdown), &buf); err != nil {
		return "", err
	}
	return template.HTML(buf.String()), nil
}

// mediaLinks rewrites offline/... targets to the media route and marks
// external links to open in a new tab.
type mediaLinks struct{ prefix string }

func (m mediaLinks) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.Image:
			node.Destination = m.rewrite(node.Destination)
		case *ast.Link:
			node.Destination = m.rewrite(node.Destination)
			if isExternal(node.Destination) {
				node.SetAttributeString("target", []byte("_blank"))
				node.SetAttributeString("rel", []byte("noopener noreferrer"))
			}
		}
		return ast.WalkContinue, nil
	})
}

func (m mediaLinks) rewrite(dest []byte) []byte {
	d := strings.TrimPrefix(string(dest), "./")
	if strings.HasPrefix(d, "offline/") {
		return []byte(m.prefix + d)
	}
	return dest
}

func isExternal(dest []byte) bool {
	return bytes.HasPrefix(dest, []byte("https://")) || bytes.HasPrefix(dest, []byte("http://"))
}

// codeBlocks renders fenced and indented code with chroma. It writes CSS
// classes, not inline colors, so the page sets light and dark themes.
type codeBlocks struct{}

func (codeBlocks) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindFencedCodeBlock, renderCode)
	reg.Register(ast.KindCodeBlock, renderCode)
}

var formatter = chromahtml.New(chromahtml.WithClasses(true), chromahtml.ClassPrefix("hl-"))

func renderCode(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkSkipChildren, nil
	}
	var code bytes.Buffer
	lines := n.Lines()
	for i := range lines.Len() {
		seg := lines.At(i)
		code.Write(seg.Value(source))
	}
	language := ""
	if fenced, ok := n.(*ast.FencedCodeBlock); ok && fenced.Info != nil {
		language = string(fenced.Language(source))
	}

	lexer := lexers.Get(language)
	if lexer == nil {
		lexer = lexers.Fallback
	}
	lexer = chroma.Coalesce(lexer)
	tokens, err := lexer.Tokenise(nil, code.String())
	if err != nil {
		return ast.WalkStop, err
	}
	_, _ = w.WriteString(`<div class="code-block" data-language="`)
	_, _ = w.WriteString(template.HTMLEscapeString(language))
	_, _ = w.WriteString(`">`)
	if err := formatter.Format(w, chromaStyle, tokens); err != nil {
		return ast.WalkStop, err
	}
	_, _ = w.WriteString("</div>\n")
	return ast.WalkSkipChildren, nil
}
