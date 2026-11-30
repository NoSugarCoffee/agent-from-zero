// Build: writes the whole site into an output directory.
package main

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Embedded so the generator works from any working directory.
//
//go:embed static templates
var assets embed.FS

var chapterTemplate = template.Must(template.ParseFS(assets, "templates/chapter.tmpl"))

// assetDirs are the directories next to a README that the chapter page links to.
var assetDirs = []string{"illustration", "diagram"}

// Build clears outDir and writes one page per chapter plus its assets and static files.
func Build(chaptersDir, outDir string) error {
	chapters, err := LoadChapters(chaptersDir)
	if err != nil {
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
	for _, chapter := range chapters {
		if err := writeChapter(chaptersDir, outDir, chapter); err != nil {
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

func writeChapter(chaptersDir, outDir string, chapter Chapter) error {
	pageDir := filepath.Join(outDir, chapter.Dir)
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", pageDir, err)
	}
	page, err := os.Create(filepath.Join(pageDir, "index.html"))
	if err != nil {
		return fmt.Errorf("create page for %s: %w", chapter.Dir, err)
	}
	if err := chapterTemplate.Execute(page, chapter); err != nil {
		page.Close()
		return fmt.Errorf("render page for %s: %w", chapter.Dir, err)
	}
	if err := page.Close(); err != nil {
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
