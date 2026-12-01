// Map data: the layers and blocks of the overview map, read from site/map.json.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
)

// mapFile is where the map data lives, relative to the repository root.
const mapFile = "site/map.json"

// Map is the overview map: four layers of blocks, what each block's card says,
// and the chapters that are planned but not written. Summaries holds the line the
// homepage's chapter list shows under each chapter, by chapter directory.
type Map struct {
	Layers    []Layer           `json:"layers"`
	Entries   map[string]Entry  `json:"entries"`
	Planned   []PlannedChapter  `json:"planned"`
	Summaries map[string]string `json:"summaries"`
}

// Layer is one row of the map, from 界面 at the top to 模型层 at the bottom.
type Layer struct {
	Name   string  `json:"name"`
	Note   string  `json:"note"`
	Blocks []Block `json:"blocks"`
}

// Block is one named box on the map; Key selects its Entry. Mark is the chapter
// number written small in its corner, empty for a block no chapter codes.
type Block struct {
	Name string `json:"name"`
	Key  string `json:"key"`
	Mark string `json:"mark,omitempty"`
}

// Entry is what the map says about the blocks sharing one key. Chapters lists the
// chapter directories that write it; it is empty while those chapters are planned.
// Told marks a part the tutorial only talks about and never codes.
type Entry struct {
	Chapters []string `json:"chapters"`
	Where    string   `json:"where"`
	Title    string   `json:"title"`
	Solves   string   `json:"solves"`
	PI       string   `json:"pi"`
	Told     bool     `json:"told"`
}

// PlannedChapter is a chapter listed in the root README that has no directory yet.
type PlannedChapter struct {
	Label string `json:"label"`
	Title string `json:"title"`
}

// LoadMap reads and parses the map data file, rejecting fields it does not know
// so that a misspelt key fails the build instead of silently dropping text.
func LoadMap(path string) (Map, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Map{}, fmt.Errorf("read map data: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var m Map
	if err := decoder.Decode(&m); err != nil {
		return Map{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return m, nil
}

// Written reports, per entry key, whether the entry's blocks are written: it is readable
// and not told. A told entry stays told once its chapter exists, because that chapter
// describes the blocks without coding them.
func (m Map) Written(chapters []Chapter) map[string]bool {
	written := map[string]bool{}
	for key, readable := range m.Readable(chapters) {
		written[key] = readable && !m.Entries[key].Told
	}
	return written
}

// Readable reports, per entry key, whether every chapter the entry lists exists, so the
// entry's card and blocks can link to it. An entry with no chapters is not readable.
func (m Map) Readable(chapters []Chapter) map[string]bool {
	exists := chapterDirs(chapters)
	readable := map[string]bool{}
	for key, entry := range m.Entries {
		done := len(entry.Chapters) > 0
		for _, dir := range entry.Chapters {
			done = done && exists[dir]
		}
		readable[key] = done
	}
	return readable
}

// Check verifies the map data against the written chapters: every block has an
// entry, an entry's chapters are either all written or none are, every summary
// belongs to a written chapter, and every written chapter except the prologue is on the map.
func (m Map) Check(chapters []Chapter) error {
	var problems []string
	for _, layer := range m.Layers {
		for _, block := range layer.Blocks {
			if _, ok := m.Entries[block.Key]; !ok {
				problems = append(problems, fmt.Sprintf("block %q in layer %q has key %q, which has no entry", block.Name, layer.Name, block.Key))
			}
		}
	}
	exists := chapterDirs(chapters)
	onMap := map[string]bool{}
	// Sorted so the error lists problems in a stable order.
	for _, key := range slices.Sorted(maps.Keys(m.Entries)) {
		entry := m.Entries[key]
		var missing []string
		for _, dir := range entry.Chapters {
			onMap[dir] = true
			if !exists[dir] {
				missing = append(missing, dir)
			}
		}
		// A half-written entry is almost always a misspelt directory name.
		if len(missing) > 0 && len(missing) < len(entry.Chapters) {
			problems = append(problems, fmt.Sprintf("entry %q lists %s, which are not chapter directories", key, strings.Join(missing, ", ")))
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(m.Summaries)) {
		if !exists[dir] {
			problems = append(problems, fmt.Sprintf("summary %q is not a chapter directory", dir))
		}
	}
	for _, chapter := range chapters {
		// The prologue is the map itself, so no block stands for it.
		if chapter.Label == "序章" || onMap[chapter.Dir] {
			continue
		}
		problems = append(problems, fmt.Sprintf("chapter %s is written but no map entry lists it", chapter.Dir))
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s does not match chapters/:\n  %s\nedit %s so each written chapter is in the \"chapters\" of the entry for its blocks", mapFile, strings.Join(problems, "\n  "), mapFile)
	}
	return nil
}

// Unwritten returns the planned chapters that have no directory yet. A planned
// chapter stays in map.json after it is written; the directory wins.
func (m Map) Unwritten(chapters []Chapter) []PlannedChapter {
	written := map[string]bool{}
	for _, chapter := range chapters {
		written[chapter.Label] = true
	}
	var unwritten []PlannedChapter
	for _, planned := range m.Planned {
		if !written[planned.Label] {
			unwritten = append(unwritten, planned)
		}
	}
	return unwritten
}

func chapterDirs(chapters []Chapter) map[string]bool {
	dirs := map[string]bool{}
	for _, chapter := range chapters {
		dirs[chapter.Dir] = true
	}
	return dirs
}
