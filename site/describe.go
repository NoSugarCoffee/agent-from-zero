// Describe: the plain-text description of a README for <meta name="description">.
package main

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	markdownLink     = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	markdownEmphasis = regexp.MustCompile(`\*+([^*]+)\*+`)
	// notParagraph matches the first line of a block that is a heading, image, list, quote, table, fence or HTML.
	notParagraph = regexp.MustCompile("^(#|!|[-*+] |\\d+[.)] |>|\\||```|~~~|<)")
)

// describeChapter is Describe, but an error naming the file when the README has no paragraph to describe it by.
func describeChapter(path string, markdown []byte) (string, error) {
	description := Describe(markdown)
	if description == "" {
		return "", fmt.Errorf("%s has no plain paragraph after its title line to use as the page description; add one", path)
	}
	return description, nil
}

// Describe returns the first sentence of the first plain paragraph under the title line, with Markdown marks removed.
// A paragraph without a full stop is returned whole. It returns "" when there is no such paragraph.
func Describe(markdown []byte) string {
	_, rest, _ := strings.Cut(string(markdown), "\n")
	for _, block := range blocks(rest) {
		if notParagraph.MatchString(block[0]) {
			continue
		}
		paragraph := strings.Join(block, "")
		paragraph = markdownLink.ReplaceAllString(paragraph, "$1")
		paragraph = markdownEmphasis.ReplaceAllString(paragraph, "$1")
		paragraph = strings.ReplaceAll(paragraph, "`", "")
		if sentence, _, found := strings.Cut(paragraph, "。"); found {
			return sentence + "。"
		}
		return paragraph
	}
	return ""
}

// blocks splits text into runs of non-blank lines; a fenced code block is one block even if it holds blank lines.
func blocks(text string) [][]string {
	var result [][]string
	var current []string
	inFence := false
	flush := func() {
		if len(current) > 0 {
			result = append(result, current)
			current = nil
		}
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			if !inFence {
				flush()
			}
			inFence = !inFence
			current = append(current, line)
			if !inFence {
				flush()
			}
			continue
		}
		if line == "" && !inFence {
			flush()
			continue
		}
		current = append(current, line)
	}
	flush()
	return result
}
