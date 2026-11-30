// Chapter: a chapter's README parsed into a typed value.
package main

import (
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Section is one level-2 or level-3 heading with the plain text under it, for search.
type Section struct {
	ID, Title string
	Level     int
	Text      string
}

// Chapter is one chapters/<dir>/README.md ready to be placed in a page.
type Chapter struct {
	Dir, Label, Title string
	// Description is the first sentence of the opening paragraph, as plain text for <meta name="description">.
	Description string
	HTML        template.HTML
	Sections    []Section
}

var titleLine = regexp.MustCompile(`^# (序章|第 \d+ 章)[：:\s]+(.+?)\s*$`)

// LoadChapters reads every chapters/<dir>/README.md, ordered by directory name (os.ReadDir sorts).
func LoadChapters(chaptersDir string) ([]Chapter, error) {
	entries, err := os.ReadDir(chaptersDir)
	if err != nil {
		return nil, fmt.Errorf("read chapters directory %q: %w", chaptersDir, err)
	}
	var chapters []Chapter
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(chaptersDir, entry.Name(), "README.md")
		source, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			// A directory without a README is a chapter that is not written yet.
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		label, title, err := ParseTitle(source)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		body, sections, err := Render(source)
		if err != nil {
			return nil, fmt.Errorf("render %s: %w", path, err)
		}
		chapters = append(chapters, Chapter{Dir: entry.Name(), Label: label, Title: title, Description: Describe(source), HTML: body, Sections: sections})
	}
	return chapters, nil
}

// ParseTitle splits the first line "# 第 N 章 标题" or "# 序章：标题" into label and title.
func ParseTitle(markdown []byte) (label, title string, err error) {
	first, _, _ := strings.Cut(string(markdown), "\n")
	match := titleLine.FindStringSubmatch(first)
	if match == nil {
		return "", "", fmt.Errorf("first line %q is not '# 序章：<title>' or '# 第 N 章 <title>'; fix the heading", first)
	}
	return match[1], match[2], nil
}

var (
	markdownLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	markdownMark = strings.NewReplacer("`", "", "**", "")
)

// Describe returns the first sentence of the first paragraph under the title line, with Markdown marks removed.
// A paragraph without a full stop is returned whole.
func Describe(markdown []byte) string {
	_, rest, _ := strings.Cut(string(markdown), "\n")
	var lines []string
	for _, line := range strings.Split(rest, "\n") {
		if strings.TrimSpace(line) == "" {
			if len(lines) > 0 {
				break
			}
			continue
		}
		lines = append(lines, strings.TrimSpace(line))
	}
	paragraph := markdownMark.Replace(markdownLink.ReplaceAllString(strings.Join(lines, ""), "$1"))
	if sentence, _, found := strings.Cut(paragraph, "。"); found {
		return sentence + "。"
	}
	return paragraph
}
