package workspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

func extractLegacyWord(path string) (string, string, error) {
	converter, err := exec.LookPath("wvWare")
	if err != nil {
		return "", "", errors.New("wvWare not found in PATH (install the wv package to import legacy DOC files)")
	}
	directory, err := os.MkdirTemp("", "genesis-doc-*")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(directory)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	version, err := exec.CommandContext(ctx, converter, "--version").CombinedOutput()
	if err != nil {
		return "", "", fmt.Errorf("read wvWare version: %w (%s)", err, strings.TrimSpace(string(version)))
	}
	command := exec.CommandContext(ctx, converter, "-1", "-c", "utf-8", path)
	command.Dir = directory
	output, err := command.Output()
	if ctx.Err() != nil {
		return "", "", fmt.Errorf("convert DOC using wvWare: %w", ctx.Err())
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return "", "", fmt.Errorf("convert DOC using wvWare: %w (%s)", err, strings.TrimSpace(string(exit.Stderr)))
		}
		return "", "", fmt.Errorf("convert DOC using wvWare: %w", err)
	}
	markdown, err := htmlMarkdown(bytes.NewReader(output))
	versionLine, _, _ := strings.Cut(strings.TrimSpace(string(version)), "\n")
	return markdown, strings.TrimPrefix(versionLine, "wvWare "), err
}

func htmlMarkdown(input io.Reader) (string, error) {
	root, err := html.Parse(input)
	if err != nil {
		return "", err
	}
	return renderHTMLMarkdown(root, false), nil
}

func renderHTMLMarkdown(root *html.Node, bookContent bool) string {
	var markdown strings.Builder
	renderHTML(&markdown, root, bookContent)
	var blocks []string
	for _, block := range strings.Split(markdown.String(), "\n\n") {
		if strings.TrimSpace(block) != "" {
			blocks = append(blocks, strings.Trim(block, "\n"))
		}
	}
	return strings.Join(blocks, "\n\n")
}

func renderHTML(markdown *strings.Builder, node *html.Node, bookContent bool) {
	if node.Type == html.TextNode {
		writeInlineHTMLText(markdown, node.Data)
		return
	}
	prefix, suffix := "", ""
	if node.Type == html.ElementNode {
		switch node.Data {
		case "head", "script", "style", "noscript", "template":
			return
		case "nav", "footer", "header":
			if !bookContent {
				return
			}
			prefix, suffix = "\n\n", "\n\n"
		case "p", "div", "section", "article", "blockquote", "ul", "ol", "table", "form":
			prefix, suffix = "\n\n", "\n\n"
		case "h1", "h2", "h3", "h4", "h5", "h6":
			prefix = "\n\n" + strings.Repeat("#", int(node.Data[1]-'0')) + " "
			suffix = "\n\n"
		case "li":
			prefix, suffix = "\n- ", "\n"
		case "br":
			markdown.WriteByte('\n')
			return
		case "pre":
			markdown.WriteString("\n\n" + indentedMarkdown(rawHTMLText(node)) + "\n\n")
			return
		case "tr":
			var cells []string
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				if child.Type == html.ElementNode && (child.Data == "td" || child.Data == "th") {
					var cell strings.Builder
					renderHTML(&cell, child, bookContent)
					cells = append(cells, strings.Join(strings.Fields(cell.String()), " "))
				}
			}
			if strings.TrimSpace(strings.Join(cells, "")) != "" {
				markdown.WriteString("- " + strings.Join(cells, " | ") + "\n")
			}
			return
		}
	}
	markdown.WriteString(prefix)
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		renderHTML(markdown, child, bookContent)
	}
	markdown.WriteString(suffix)
}

func writeInlineHTMLText(markdown *strings.Builder, text string) {
	if text == "" {
		return
	}
	first, _ := utf8.DecodeRuneInString(text)
	last, _ := utf8.DecodeLastRuneInString(text)
	if unicode.IsSpace(first) {
		markdown.WriteByte(' ')
	}
	if trimmed := strings.Join(strings.Fields(text), " "); trimmed != "" {
		markdown.WriteString(trimmed)
		if unicode.IsSpace(last) {
			markdown.WriteByte(' ')
		}
	}
}

func rawHTMLText(node *html.Node) string {
	var text strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.TextNode {
			text.WriteString(child.Data)
		} else {
			text.WriteString(rawHTMLText(child))
		}
	}
	return text.String()
}
