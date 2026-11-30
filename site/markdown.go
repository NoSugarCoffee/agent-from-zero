// Markdown: renders a chapter README to HTML and collects its sections.
package main

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

var markdown = goldmark.New(
	goldmark.WithExtensions(
		extension.GFM,
		// Classes instead of inline styles so the stylesheet owns the colors.
		highlighting.NewHighlighting(highlighting.WithFormatOptions(chromahtml.WithClasses(true))),
	),
)

// Render turns README markdown into HTML and the list of its h2/h3 sections.
// The h1 is dropped from the body because the page template writes the title.
// Heading ids are sequential (s-1, s-2, ...) because goldmark's own ids for
// Chinese headings collapse to "heading", "heading-1" and so are meaningless.
func Render(source []byte) (template.HTML, []Section, error) {
	doc := markdown.Parser().Parse(text.NewReader(source))

	var h1s []ast.Node
	for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
		if heading, ok := node.(*ast.Heading); ok && heading.Level == 1 {
			h1s = append(h1s, node)
		}
	}
	for _, node := range h1s {
		doc.RemoveChild(doc, node)
	}

	var sections []Section
	var text strings.Builder
	flush := func() {
		if len(sections) > 0 {
			sections[len(sections)-1].Text = strings.TrimSpace(text.String())
		}
		text.Reset()
	}
	for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
		heading, ok := node.(*ast.Heading)
		if !ok || heading.Level > 3 {
			plainText(node, source, &text)
			continue
		}
		flush()
		id := fmt.Sprintf("s-%d", len(sections)+1)
		heading.SetAttributeString("id", []byte(id))
		var title strings.Builder
		plainText(heading, source, &title)
		sections = append(sections, Section{ID: id, Title: strings.TrimSpace(title.String()), Level: heading.Level})
	}
	flush()

	var out bytes.Buffer
	if err := markdown.Renderer().Render(&out, source, doc); err != nil {
		return "", nil, fmt.Errorf("render markdown: %w", err)
	}
	// The README is repository content, not user input, and goldmark escapes raw HTML.
	return template.HTML(out.String()), sections, nil
}

// plainText appends the visible text of node's subtree, one block per line.
func plainText(node ast.Node, source []byte, out *strings.Builder) {
	_ = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			if n.Type() == ast.TypeBlock {
				out.WriteString("\n")
			}
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Text:
			out.Write(v.Segment.Value(source))
			if v.SoftLineBreak() || v.HardLineBreak() {
				out.WriteString(" ")
			}
		case *ast.String:
			out.Write(v.Value)
		case *ast.CodeBlock, *ast.FencedCodeBlock:
			lines := v.Lines()
			for i := 0; i < lines.Len(); i++ {
				segment := lines.At(i)
				out.Write(segment.Value(source))
			}
		}
		return ast.WalkContinue, nil
	})
}
