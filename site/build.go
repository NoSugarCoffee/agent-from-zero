// Build: writes the whole site into an output directory.
package main

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Embedded so the generator works from any working directory.
//
//go:embed static templates
var assets embed.FS

var chapterTemplate = template.Must(template.ParseFS(assets, "templates/base.tmpl", "templates/chapter.tmpl"))

// assetDirs are the directories next to a README that the chapter page links to.
var assetDirs = []string{"illustration", "diagram"}

// Build clears outDir and writes one page per chapter plus its assets and static files.
func Build(chaptersDir, outDir string) error {
	chapters, err := LoadChapters(chaptersDir)
	if err != nil {
		return err
	}
	// The map data sits beside the generator, one level above the chapters.
	siteMap, err := LoadMap(filepath.Join(chaptersDir, "..", mapFile))
	if err != nil {
		return err
	}
	if err := siteMap.Check(chapters); err != nil {
		return err
	}
	if err := checkOutDirIsSafeToClear(chaptersDir, outDir); err != nil {
		return err
	}
	if err := os.RemoveAll(outDir); err != nil {
		return fmt.Errorf("clear %s: %w", outDir, err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", outDir, err)
	}
	if err := copyFS(assets, "static", filepath.Join(outDir, "static")); err != nil {
		return err
	}
	for i := range chapters {
		if err := writeChapter(chaptersDir, outDir, newChapterPage(siteMap, chapters, i)); err != nil {
			return err
		}
	}
	return nil
}

// checkOutDirIsSafeToClear refuses an outDir that is, contains or lies inside the
// chapters directory, because Build deletes outDir before writing.
func checkOutDirIsSafeToClear(chaptersDir, outDir string) error {
	chapters, err := filepath.Abs(chaptersDir)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", chaptersDir, err)
	}
	out, err := filepath.Abs(outDir)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", outDir, err)
	}
	if isWithin(out, chapters) || isWithin(chapters, out) {
		return fmt.Errorf("output directory %s overlaps chapters directory %s and would be deleted before the build; choose an output directory outside the chapters", out, chapters)
	}
	return nil
}

// isWithin reports whether path equals dir or lies below it.
func isWithin(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func writeChapter(chaptersDir, outDir string, page chapterPage) error {
	chapter := page.Chapter
	pageDir := filepath.Join(outDir, chapter.Dir)
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", pageDir, err)
	}
	file, err := os.Create(filepath.Join(pageDir, "index.html"))
	if err != nil {
		return fmt.Errorf("create page for %s: %w", chapter.Dir, err)
	}
	if err := chapterTemplate.ExecuteTemplate(file, "base", page); err != nil {
		file.Close()
		return fmt.Errorf("render page for %s: %w", chapter.Dir, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("write page for %s: %w", chapter.Dir, err)
	}
	for _, name := range assetDirs {
		source := filepath.Join(chaptersDir, chapter.Dir, name)
		if _, err := os.Stat(source); os.IsNotExist(err) {
			continue
		}
		if err := copyFS(os.DirFS(source), ".", filepath.Join(pageDir, name)); err != nil {
			return err
		}
	}
	return nil
}

// copyFS copies the tree at root of source into dest.
func copyFS(source fs.FS, root, dest string) error {
	return fs.WalkDir(source, root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := fs.ReadFile(source, path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		return os.WriteFile(target, data, 0o644)
	})
}

// chapterPage is everything chapter.tmpl places around one chapter's body.
type chapterPage struct {
	// Root leads from this page back to the site root, so every address stays relative.
	Root        string
	Chapter     Chapter
	Prev, Next  *Chapter
	NextPlanned *PlannedChapter // the first planned chapter, when this is the last written one
	Chapters    []Chapter
	Planned     []PlannedChapter // planned chapters not written yet
	MiniMap     []miniLayer
	Here        []hereLayer // the layers and blocks this chapter writes
}

type miniLayer struct {
	Name  string
	Cells []miniCell
}

// miniCell is one block of the mini map. State is its CSS class:
// "now" (this chapter writes it), "done", "todo" or "told".
type miniCell struct {
	Name, State string
}

type hereLayer struct {
	Layer  string
	Blocks []string
}

func newChapterPage(siteMap Map, chapters []Chapter, index int) chapterPage {
	page := chapterPage{Root: "../", Chapter: chapters[index], Chapters: chapters}
	if index > 0 {
		page.Prev = &chapters[index-1]
	}
	if index+1 < len(chapters) {
		page.Next = &chapters[index+1]
	}
	written := map[string]bool{}
	for _, chapter := range chapters {
		written[chapter.Label] = true
	}
	for _, planned := range siteMap.Planned {
		// A planned chapter stays in map.json after it is written; the directory wins.
		if !written[planned.Label] {
			page.Planned = append(page.Planned, planned)
		}
	}
	if page.Next == nil && len(page.Planned) > 0 {
		page.NextPlanned = &page.Planned[0]
	}

	keyWritten := siteMap.Written(chapters)
	for _, layer := range siteMap.Layers {
		mini := miniLayer{Name: layer.Name}
		var here []string
		for _, block := range layer.Blocks {
			entry := siteMap.Entries[block.Key]
			state := "todo"
			switch {
			case slices.Contains(entry.Chapters, page.Chapter.Dir):
				state = "now"
				here = append(here, block.Name)
			case keyWritten[block.Key]:
				state = "done"
			case entry.Told:
				state = "told"
			}
			mini.Cells = append(mini.Cells, miniCell{Name: block.Name, State: state})
		}
		page.MiniMap = append(page.MiniMap, mini)
		if len(here) > 0 {
			page.Here = append(page.Here, hereLayer{Layer: layer.Name, Blocks: here})
		}
	}
	return page
}
