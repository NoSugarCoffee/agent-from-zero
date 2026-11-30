// Search: the JSON index the browser searches, one entry per section.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// searchFile is the index's name in the output directory.
const searchFile = "search.json"

// searchEntry is one section as search.js reads it. The field names are the wire format.
type searchEntry struct {
	Chapter string `json:"chapter"`
	Label   string `json:"label"`
	Title   string `json:"title"`
	ID      string `json:"id"`
	Text    string `json:"text"`
}

// buildSearchIndex lists every section of every chapter in reading order.
func buildSearchIndex(chapters []Chapter) []searchEntry {
	entries := []searchEntry{}
	for _, chapter := range chapters {
		for _, section := range chapter.Sections {
			entries = append(entries, searchEntry{
				Chapter: chapter.Dir,
				Label:   chapter.Label,
				Title:   section.Title,
				ID:      section.ID,
				// Line breaks only separate blocks; the browser matches on one line of text.
				Text: strings.Join(strings.Fields(section.Text), " "),
			})
		}
	}
	return entries
}

func writeSearchIndex(path string, chapters []Chapter) error {
	data, err := json.Marshal(buildSearchIndex(chapters))
	if err != nil {
		return fmt.Errorf("encode search index: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
