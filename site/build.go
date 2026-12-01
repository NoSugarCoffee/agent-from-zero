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

var (
	chapterTemplate  = template.Must(template.ParseFS(assets, "templates/base.tmpl", "templates/chapter.tmpl"))
	homeTemplate     = template.Must(template.ParseFS(assets, "templates/base.tmpl", "templates/home.tmpl"))
	notFoundTemplate = template.Must(template.ParseFS(assets, "templates/base.tmpl", "templates/notfound.tmpl"))
)

// notFoundFile is the page GitHub Pages serves for an address that does not exist.
const notFoundFile = "404.html"

// assetDirs are the directories next to a README that the chapter page links to.
var assetDirs = []string{"illustration", "diagram"}

// Build clears outDir and writes the homepage, one page per chapter plus its assets, the 404 page and the static files.
// base is the path the site is served under ("/agent-from-zero/"); only the 404 page uses it.
func Build(chaptersDir, outDir, base string) error {
	if !strings.HasPrefix(base, "/") || !strings.HasSuffix(base, "/") {
		return fmt.Errorf("base %q must start and end with /, for example /agent-from-zero/ (or / for a site at the domain root)", base)
	}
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
	rootREADME := filepath.Join(chaptersDir, "..", "README.md")
	rootSource, err := os.ReadFile(rootREADME)
	if err != nil {
		return fmt.Errorf("read %s for the homepage description: %w", rootREADME, err)
	}
	rootDescription, err := describeChapter(rootREADME, rootSource)
	if err != nil {
		return err
	}
	openers, err := findOpeners(chaptersDir, chapters)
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
	// Written first, so a build that fails halfway can still be cleared by the next one.
	if err := os.WriteFile(filepath.Join(outDir, buildMarker), nil, 0o644); err != nil {
		return fmt.Errorf("mark %s as a build: %w", outDir, err)
	}
	if err := copyFS(assets, "static", filepath.Join(outDir, "static")); err != nil {
		return err
	}
	if err := writePage(filepath.Join(outDir, "index.html"), homeTemplate, newHomePage(siteMap, chapters, openers, rootDescription)); err != nil {
		return fmt.Errorf("homepage: %w", err)
	}
	// The 404 page is shown at any depth, so it is the one page whose addresses are absolute.
	if err := writePage(filepath.Join(outDir, notFoundFile), notFoundTemplate, notFoundPage{Root: base, Description: "没有找到这一页。回到 agent-from-zero 的首页，从全景地图开始读。"}); err != nil {
		return fmt.Errorf("404 page: %w", err)
	}
	if err := writeSearchIndex(filepath.Join(outDir, searchFile), chapters); err != nil {
		return err
	}
	for i := range chapters {
		if err := writeChapter(chaptersDir, outDir, newChapterPage(siteMap, chapters, i)); err != nil {
			return err
		}
	}
	return nil
}

// buildMarker is the empty file Build leaves in every output directory; only a
// directory holding it may be deleted by the next build.
const buildMarker = ".afz-site-build"

// checkOutDirIsSafeToClear allows Build to delete outDir only when it does not exist,
// is empty, or holds buildMarker. Comparing paths cannot tell that ../Chapters, a
// symlink or ../checks is source, so the directory has to say it is a build.
// An outDir inside or around the chapters is refused as well, even when it does not
// exist yet, so the output never lands in the source tree.
func checkOutDirIsSafeToClear(chaptersDir, outDir string) error {
	entries, err := os.ReadDir(outDir)
	switch {
	case os.IsNotExist(err):
	case err != nil:
		return fmt.Errorf("inspect output directory %s: %w", outDir, err)
	case len(entries) > 0 && !slices.ContainsFunc(entries, func(entry fs.DirEntry) bool { return entry.Name() == buildMarker }):
		return fmt.Errorf("output directory %s is not empty and is not a previous build (it has no %s file), and the build would delete it; choose an empty or new directory for --out", outDir, buildMarker)
	}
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
	if err := writePage(filepath.Join(pageDir, "index.html"), chapterTemplate, page); err != nil {
		return fmt.Errorf("page for %s: %w", chapter.Dir, err)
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

// writePage renders view through the "base" template of tmpl into the file at path.
func writePage(path string, tmpl *template.Template, view any) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := tmpl.ExecuteTemplate(file, "base", view); err != nil {
		file.Close()
		return fmt.Errorf("render %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// promptSuffix ends the notes a picture was generated from; the repository keeps them, the site does not need them.
const promptSuffix = ".prompt.md"

// copyFS copies the tree at root of source into dest, leaving out picture prompts.
func copyFS(source fs.FS, root, dest string) error {
	return fs.WalkDir(source, root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, promptSuffix) {
			return nil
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
	Description string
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
	page := chapterPage{Root: "../", Description: chapters[index].Description, Chapter: chapters[index], Chapters: chapters}
	if index > 0 {
		page.Prev = &chapters[index-1]
	}
	if index+1 < len(chapters) {
		page.Next = &chapters[index+1]
	}
	page.Planned = siteMap.Unwritten(chapters)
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

// openerPrefix starts the file name of a chapter's opening picture in its illustration directory.
const openerPrefix = "01-"

// openerExtensions are the picture types an opener may have; the directory also holds prompt notes.
var openerExtensions = []string{".png", ".jpg", ".jpeg", ".webp", ".svg"}

// findOpeners returns, by chapter directory, the address of each chapter's opening
// picture relative to the site root. A chapter without one is left out.
func findOpeners(chaptersDir string, chapters []Chapter) (map[string]string, error) {
	openers := map[string]string{}
	for _, chapter := range chapters {
		entries, err := os.ReadDir(filepath.Join(chaptersDir, chapter.Dir, "illustration"))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read illustrations of %s: %w", chapter.Dir, err)
		}
		// os.ReadDir sorts, so the first match is stable.
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, openerPrefix) && slices.Contains(openerExtensions, strings.ToLower(filepath.Ext(name))) {
				openers[chapter.Dir] = chapter.Dir + "/illustration/" + name
				break
			}
		}
	}
	return openers, nil
}

// homePage is everything home.tmpl shows: the map, the first card, the data the
// script needs for the other cards, and the chapter list.
type homePage struct {
	Description string
	// Root is empty: the homepage is the site root, and base.tmpl prefixes addresses with it.
	Root     string
	Layers   []homeLayer
	Card     homeCard // the card the page opens with, so it reads without JavaScript
	Data     homeData
	Chapters []Chapter
	Planned  []PlannedChapter
	// Summaries is the line under each chapter in the chapter list, by directory.
	Summaries map[string]string
	// Written counts the chapters that write blocks of the map, for the lead line.
	Written int
	// Demo is the first chapter that writes a block, the one whose demo to run first.
	Demo string
}

type homeLayer struct {
	Name, Note string
	Done       bool // every block of the layer is written
	Blocks     []homeBlock
}

// homeBlock is one block of the map. Class is its CSS classes:
// "written", "todo" or "todo told", plus "on" while the card shows it.
// Href is its chapter's page, empty while that chapter does not exist.
type homeBlock struct {
	Name, Mark, Key, Class, Href string
}

// homeCard is what the side card says about one map entry. Href and Picture are
// empty while its chapters do not exist.
type homeCard struct {
	Where   string `json:"where"`
	Title   string `json:"title"`
	Solves  string `json:"solves"`
	PI      string `json:"pi"`
	Picture string `json:"picture"`
	Href    string `json:"href"`
}

// homeData is the card text the script swaps in, and the keys it walks through
// on its own before the reader takes over.
type homeData struct {
	Cards map[string]homeCard `json:"cards"`
	Tour  []string            `json:"tour"`
}

// notFoundPage is what notfound.tmpl places; Root is the absolute site base.
type notFoundPage struct {
	Root, Description string
}

func newHomePage(siteMap Map, chapters []Chapter, openers map[string]string, description string) homePage {
	written := siteMap.Written(chapters)
	readable := siteMap.Readable(chapters)
	order := map[string]int{}
	for i, chapter := range chapters {
		order[chapter.Dir] = i
	}

	page := homePage{
		Description: description,
		Chapters:    chapters,
		Planned:     siteMap.Unwritten(chapters),
		Summaries:   siteMap.Summaries,
		Data:        homeData{Cards: map[string]homeCard{}},
	}
	onMap := map[string]bool{}
	for key, entry := range siteMap.Entries {
		card := homeCard{Where: entry.Where, Title: entry.Title, Solves: entry.Solves, PI: entry.PI}
		if readable[key] {
			first := entry.Chapters[0]
			card.Href = first + "/"
			card.Picture = openers[first]
		}
		if written[key] {
			for _, dir := range entry.Chapters {
				onMap[dir] = true
			}
		}
		page.Data.Cards[key] = card
	}
	page.Written = len(onMap)
	for _, chapter := range chapters {
		if onMap[chapter.Dir] {
			page.Demo = chapter.Dir
			break
		}
	}
	// The tour reads like the tutorial: chapter order, and bottom-up map order inside one chapter.
	for _, layer := range slices.Backward(siteMap.Layers) {
		for _, block := range layer.Blocks {
			if written[block.Key] && !slices.Contains(page.Data.Tour, block.Key) {
				page.Data.Tour = append(page.Data.Tour, block.Key)
			}
		}
	}
	slices.SortStableFunc(page.Data.Tour, func(a, b string) int {
		return order[siteMap.Entries[a].Chapters[0]] - order[siteMap.Entries[b].Chapters[0]]
	})

	shown := firstShown(siteMap, page.Data.Tour)
	page.Card = page.Data.Cards[shown]
	for _, layer := range siteMap.Layers {
		home := homeLayer{Name: layer.Name, Note: layer.Note, Done: true}
		for _, block := range layer.Blocks {
			entry := siteMap.Entries[block.Key]
			// A told block links to the chapter that describes it, but keeps its dotted outline.
			view := homeBlock{Name: block.Name, Mark: block.Mark, Key: block.Key, Class: "written", Href: page.Data.Cards[block.Key].Href}
			if !written[block.Key] {
				view.Class = "todo"
				if entry.Told {
					view.Class = "todo told"
				}
			}
			if block.Key == shown {
				view.Class += " on"
			}
			// A told block is finished by design: its closing chapter describes it without coding it.
			home.Done = home.Done && (written[block.Key] || entry.Told)
			home.Blocks = append(home.Blocks, view)
		}
		page.Layers = append(page.Layers, home)
	}
	return page
}

// firstShown picks the card the page opens with: the first written chapter's, or,
// before any chapter is written, the first block of the bottom layer, where the tutorial starts.
func firstShown(siteMap Map, tour []string) string {
	if len(tour) > 0 {
		return tour[0]
	}
	bottom := siteMap.Layers[len(siteMap.Layers)-1]
	return bottom.Blocks[0].Key
}
