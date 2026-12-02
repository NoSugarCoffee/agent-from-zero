package main

import (
	"encoding/json"
	"image"
	"image/png"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	chaptersDir = "../chapters"
	siteBase    = "/agent-from-zero/"
)

func buildSite(t *testing.T) string {
	t.Helper()
	out := t.TempDir()
	if err := Build(chaptersDir, out, siteBase); err != nil {
		t.Fatal(err)
	}
	return out
}

// countPublished counts the files under dir that the site publishes: all but picture prompts.
func countPublished(t *testing.T, dir string) int {
	t.Helper()
	count := 0
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && !strings.HasSuffix(path, promptSuffix) {
			count++
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return count
}

func TestBuildWritesOnePagePerChapter(t *testing.T) {
	out := buildSite(t)
	readmes, err := filepath.Glob(filepath.Join(chaptersDir, "*", "README.md"))
	if err != nil || len(readmes) == 0 {
		t.Fatalf("no chapters found under %s: %v", chaptersDir, err)
	}
	for _, readme := range readmes {
		dir := filepath.Base(filepath.Dir(readme))
		if _, err := os.Stat(filepath.Join(out, dir, "index.html")); err != nil {
			t.Errorf("chapter %s has no page: %v", dir, err)
		}
		for _, name := range []string{"illustration", "diagram"} {
			source := filepath.Join(chaptersDir, dir, name)
			if _, err := os.Stat(source); err != nil {
				continue
			}
			if want, got := countPublished(t, source), countPublished(t, filepath.Join(out, dir, name)); want != got {
				t.Errorf("%s/%s: want %d files in output, got %d", dir, name, want, got)
			}
		}
	}
	err = filepath.WalkDir(out, func(path string, entry os.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".go") {
			t.Errorf("Go source leaked into the site: %s", path)
		}
		if err == nil && strings.HasSuffix(path, promptSuffix) {
			t.Errorf("picture prompt leaked into the site: %s", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

var localReference = regexp.MustCompile(`(?:href|src)="([^"]*)"`)

func TestLocalLinksResolve(t *testing.T) {
	out := buildSite(t)
	err := filepath.WalkDir(out, func(page string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(page) != ".html" || filepath.Base(page) == notFoundFile {
			return err
		}
		content, err := os.ReadFile(page)
		if err != nil {
			return err
		}
		for _, match := range localReference.FindAllStringSubmatch(string(content), -1) {
			address := match[1]
			if strings.Contains(address, ":") || strings.HasPrefix(address, "#") || address == "" {
				continue
			}
			if strings.HasPrefix(address, "/") {
				t.Errorf("%s: %q starts with /; site links must be relative", page, address)
				continue
			}
			address, _, _ = strings.Cut(address, "#")
			decoded, err := url.PathUnescape(address)
			if err != nil {
				t.Errorf("%s: %q is not a valid address: %v", page, match[1], err)
				continue
			}
			address = decoded
			target := filepath.Join(filepath.Dir(page), filepath.FromSlash(address))
			if info, err := os.Stat(target); err == nil && info.IsDir() {
				target = filepath.Join(target, "index.html")
			}
			if _, err := os.Stat(target); err != nil {
				t.Errorf("%s: %q does not resolve (looked for %s)", page, match[1], target)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// pictureDir returns a chapter-like directory holding illustration/a.png, 3 by 2 pixels.
func pictureDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "illustration"), 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(dir, "illustration", "a.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, image.NewGray(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRenderKeepsWhatTheChaptersUse(t *testing.T) {
	source := "# 标题\n\n## 小节\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n```go\nfunc main() {}\n```\n\n```diff\n-a\n+b\n```\n\n```demo\nhello\n```\n\n行内 `{\"pa` 结束。\n\n![图](illustration/a.png)\n\n[上一章](../01-messages/)\n"
	html, _, err := Render([]byte(source), pictureDir(t))
	if err != nil {
		t.Fatal(err)
	}
	body := string(html)
	if strings.Count(body, `class="chroma"`) != 2 {
		t.Errorf("go and diff blocks should both be highlighted with chroma classes:\n%s", body)
	}
	if !strings.Contains(body, "<pre><code class=\"language-demo\">hello\n</code></pre>") {
		t.Errorf("demo block should stay a plain code block with its text:\n%s", body)
	}
	for _, want := range []string{"<table>", "<pre", "<code", `src="illustration/a.png"`, `href="../01-messages/"`} {
		if !strings.Contains(body, want) {
			t.Errorf("rendered HTML lacks %q:\n%s", want, body)
		}
	}
	if !strings.Contains(body, "{&#34;pa") && !strings.Contains(body, "{&quot;pa") {
		t.Errorf("inline code is not escaped as expected:\n%s", body)
	}
	if strings.Contains(body, "<h1") {
		t.Errorf("h1 must not be in the body:\n%s", body)
	}
}

func TestRenderSizesAndDefersPictures(t *testing.T) {
	dir := pictureDir(t)
	source := "# 标题\n\n![一](illustration/a.png)\n\n![二](illustration/a.png)\n\n![图](diagram/b.svg)\n"
	html, _, err := Render([]byte(source), dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<img src="illustration/a.png" alt="一" width="3" height="2">`,
		`<img src="illustration/a.png" alt="二" loading="lazy" decoding="async" width="3" height="2">`,
		`<img src="diagram/b.svg" alt="图" loading="lazy" decoding="async">`,
	} {
		if !strings.Contains(string(html), want) {
			t.Errorf("rendered HTML lacks %s:\n%s", want, html)
		}
	}
	_, _, err = Render([]byte("# 标题\n\n![缺](illustration/missing.png)\n"), dir)
	if err == nil || !strings.Contains(err.Error(), "illustration/missing.png") {
		t.Errorf("a PNG that is not there must be an error naming it, got %v", err)
	}
}

func TestSectionsHaveStableIDs(t *testing.T) {
	source := []byte("# 第 1 章 x\n\n## 同样的标题\n\n第一段。\n\n## 同样的标题\n\n### 子节\n\n第三段。\n")
	dir := t.TempDir()
	html, sections, err := Render(source, dir)
	if err != nil {
		t.Fatal(err)
	}
	again, againSections, err := Render(source, dir)
	if err != nil {
		t.Fatal(err)
	}
	if html != again {
		t.Error("rendering the same input twice gave different HTML")
	}
	if len(sections) != 3 {
		t.Fatalf("want 3 sections, got %d", len(sections))
	}
	seen := map[string]bool{}
	for i, section := range sections {
		if section.ID == "" || seen[section.ID] {
			t.Errorf("section %d has empty or duplicate id %q", i, section.ID)
		}
		seen[section.ID] = true
		if section.ID != againSections[i].ID {
			t.Errorf("section %d id changed between renders", i)
		}
		if !strings.Contains(string(html), `id="`+section.ID+`"`) {
			t.Errorf("HTML has no element with id %q", section.ID)
		}
	}
	if got := strings.Count(string(html), ` id="`); got != len(sections) {
		t.Errorf("HTML has %d ids, want one per section (%d)", got, len(sections))
	}
	if sections[0].Text != "第一段。" || sections[2].Level != 3 {
		t.Errorf("unexpected section content: %+v", sections)
	}
}

func TestChapterLabelAndTitle(t *testing.T) {
	cases := []struct{ line, label, title string }{
		{"# 序章：地图与一条 prompt 的旅程", "序章", "地图与一条 prompt 的旅程"},
		{"# 第 3 章 工具：定义、校验、执行", "第 3 章", "工具：定义、校验、执行"},
		{"# 终章：地图上没写代码的部分", "终章", "地图上没写代码的部分"},
	}
	for _, c := range cases {
		label, title, err := ParseTitle([]byte(c.line + "\n\n正文\n"))
		if err != nil {
			t.Fatal(err)
		}
		if label != c.label || title != c.title {
			t.Errorf("%q: got (%q, %q), want (%q, %q)", c.line, label, title, c.label, c.title)
		}
	}
	if _, _, err := ParseTitle([]byte("# 没有标签\n")); err == nil {
		t.Error("a heading without a label must be an error")
	}
}

func TestBuildRefusesToClearTheChapters(t *testing.T) {
	abs, err := filepath.Abs(chaptersDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{chaptersDir, filepath.Join(chaptersDir, "01-messages", "build"), filepath.Dir(abs)} {
		if err := Build(chaptersDir, out, siteBase); err == nil {
			t.Errorf("Build with out=%s must fail", out)
		}
	}
	if _, err := os.Stat(filepath.Join(chaptersDir, "01-messages", "README.md")); err != nil {
		t.Fatalf("chapters were damaged: %v", err)
	}
}

func TestBuildClearsOnlyEmptyDirectoriesAndPreviousBuilds(t *testing.T) {
	foreign := t.TempDir()
	keep := filepath.Join(foreign, "notes.txt")
	if err := os.WriteFile(keep, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := Build(chaptersDir, foreign, siteBase)
	want := "output directory " + foreign + " is not empty and is not a previous build (it has no .afz-site-build file), and the build would delete it; choose an empty or new directory for --out"
	if err == nil || err.Error() != want {
		t.Errorf("Build into a foreign directory:\n got %v\nwant %s", err, want)
	}
	if content, err := os.ReadFile(keep); err != nil || string(content) != "mine" {
		t.Fatalf("the foreign directory was touched: %q, %v", content, err)
	}

	empty := t.TempDir()
	if err := Build(chaptersDir, empty, siteBase); err != nil {
		t.Fatalf("an empty directory must be accepted: %v", err)
	}
	stale := filepath.Join(empty, "stale.html")
	if err := os.WriteFile(stale, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Build(chaptersDir, empty, siteBase); err != nil {
		t.Fatalf("a previous build must be accepted: %v", err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("a previous build must be cleared before writing, but %s survived", stale)
	}
	if _, err := os.Stat(filepath.Join(empty, buildMarker)); err != nil {
		t.Errorf("the build lacks its marker: %v", err)
	}

	if err := Build(chaptersDir, filepath.Join(t.TempDir(), "new"), siteBase); err != nil {
		t.Errorf("a directory that does not exist must be accepted: %v", err)
	}
}

func loadRealMap(t *testing.T) (Map, []Chapter) {
	t.Helper()
	siteMap, err := LoadMap("map.json")
	if err != nil {
		t.Fatal(err)
	}
	chapters, err := LoadChapters(chaptersDir)
	if err != nil {
		t.Fatal(err)
	}
	return siteMap, chapters
}

func TestMapCoversEveryWrittenChapter(t *testing.T) {
	siteMap, chapters := loadRealMap(t)
	if err := siteMap.Check(chapters); err != nil {
		t.Fatalf("real map data must pass: %v", err)
	}
	withNew := append(append([]Chapter{}, chapters...), Chapter{Dir: "11-x", Label: "第 11 章", Title: "x"})
	err := siteMap.Check(withNew)
	if err == nil {
		t.Fatal("a written chapter that no map entry points at must be an error")
	}
	for _, want := range []string{"11-x", "site/map.json"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}

	misspelt := siteMap
	misspelt.Summaries = map[string]string{"01-message": "x"}
	if err := misspelt.Check(chapters); err == nil || !strings.Contains(err.Error(), `"01-message"`) {
		t.Errorf("a summary for a directory that is not a chapter must be an error naming it, got %v", err)
	}
}

// Every chapter is written, so the test takes the last coded one away, the way the map
// looked before it was written, and checks that writing it turns only its own blocks.
func TestNextChapterTurnsOnlyItsBlocksWritten(t *testing.T) {
	siteMap, chapters := loadRealMap(t)
	const dir, mark = "13-skills", "13"
	before := siteMap
	before.Entries = maps.Clone(siteMap.Entries)
	for key, entry := range before.Entries {
		if slices.Contains(entry.Chapters, dir) {
			entry.Chapters = nil
			before.Entries[key] = entry
		}
	}
	before.Summaries = maps.Clone(siteMap.Summaries)
	delete(before.Summaries, dir)
	withoutNext := slices.DeleteFunc(slices.Clone(chapters), func(c Chapter) bool { return c.Dir == dir })
	if len(withoutNext) != len(chapters)-1 {
		t.Fatalf("chapters/ has no %s", dir)
	}
	if err := before.Check(withoutNext); err != nil {
		t.Fatalf("map data without chapter 13 listed must pass: %v", err)
	}
	if err := siteMap.Check(chapters); err != nil {
		t.Fatalf("map data with chapter 13 listed must pass: %v", err)
	}
	after := siteMap.Written(chapters)
	beforeWritten := before.Written(withoutNext)
	for _, layer := range siteMap.Layers {
		for _, block := range layer.Blocks {
			turned := after[block.Key] && !beforeWritten[block.Key]
			if want := block.Mark == mark; turned != want {
				t.Errorf("block %q (mark %q, key %q): turned written=%v, want %v", block.Name, block.Mark, block.Key, turned, want)
			}
		}
	}
}

// With every chapter written, the real data has no unwritten block; this one unwrites chapter 11
// to keep checking that a block whose chapter does not exist gets no link and no picture.
func TestUnwrittenBlockHasNoLink(t *testing.T) {
	siteMap, chapters := loadRealMap(t)
	unwritten := siteMap
	unwritten.Entries = maps.Clone(siteMap.Entries)
	entry := unwritten.Entries["compact"]
	entry.Chapters = nil
	unwritten.Entries["compact"] = entry
	without := slices.DeleteFunc(slices.Clone(chapters), func(c Chapter) bool { return c.Dir == "11-compaction" })
	page := newHomePage(unwritten, without, map[string]string{"11-compaction": "11-compaction/illustration/01-x.png"}, "")
	if got := page.Data.Cards["compact"]; got.Href != "" || got.Picture != "" {
		t.Errorf("unwritten card must have no link or picture: got %+v", got)
	}
	for _, layer := range page.Layers {
		for _, block := range layer.Blocks {
			if block.Key == "compact" && (block.Href != "" || block.Class != "todo") {
				t.Errorf("unwritten block %q: class %q, href %q; want todo and no link", block.Name, block.Class, block.Href)
			}
		}
	}
}

// With every chapter written, the real data plans nothing; this adds one planned chapter, and one
// whose directory already exists, to keep checking how a planned chapter is shown.
func TestPlannedChapterIsPlainText(t *testing.T) {
	siteMap, chapters := loadRealMap(t)
	planned := siteMap
	planned.Planned = []PlannedChapter{{Label: "第 13 章", Title: "技能与提示词模板"}, {Label: "第 15 章", Title: "计划中的一章"}}
	out := t.TempDir()
	last := len(chapters) - 1
	chapterPath, homePath := filepath.Join(out, "chapter.html"), filepath.Join(out, "home.html")
	if err := writePage(chapterPath, chapterTemplate, newChapterPage(planned, chapters, last)); err != nil {
		t.Fatal(err)
	}
	if err := writePage(homePath, homeTemplate, newHomePage(planned, chapters, map[string]string{}, "")); err != nil {
		t.Fatal(err)
	}
	const shown = `<li class="todo"><span class="no">第 15 章</span>`
	chapter := readFile(t, chapterPath)
	sidebar := between(t, chapter, `<nav class="chapters-nav"`, `</nav>`)
	if !strings.Contains(sidebar, shown+"计划中的一章</li>") || strings.Count(sidebar, `class="todo"`) != 1 {
		t.Errorf("sidebar must list only the unwritten planned chapter, as plain text:\n%s", sidebar)
	}
	pager := between(t, chapter, `<nav class="pager"`, `</nav>`)
	if !strings.Contains(pager, "下一章还没写") || !strings.Contains(pager, "第 15 章 计划中的一章") || strings.Contains(pager, `rel="next"`) {
		t.Errorf("the last written chapter's pager must name the planned chapter without a link:\n%s", pager)
	}
	list := between(t, scriptElement.ReplaceAllString(readFile(t, homePath), ""), `<ol class="chapters">`, `</ol>`)
	if !strings.Contains(list, shown+`<span class="title">计划中的一章</span></li>`) || strings.Count(list, `class="todo"`) != 1 {
		t.Errorf("homepage chapter list must show only the unwritten planned chapter, without a link:\n%s", list)
	}
}

func TestMapEntriesPointAtKnownChapters(t *testing.T) {
	siteMap, chapters := loadRealMap(t)
	exists := map[string]bool{}
	for _, chapter := range chapters {
		exists[chapter.Dir] = true
	}
	for key, entry := range siteMap.Entries {
		written := 0
		for _, dir := range entry.Chapters {
			if exists[dir] {
				written++
			}
		}
		if written > 0 && written != len(entry.Chapters) {
			t.Errorf("entry %q lists %v; some exist and some do not", key, entry.Chapters)
		}
	}
	for _, layer := range siteMap.Layers {
		for _, block := range layer.Blocks {
			if _, ok := siteMap.Entries[block.Key]; !ok {
				t.Errorf("block %q in layer %q has key %q with no entry", block.Name, layer.Name, block.Key)
			}
		}
	}
	// Every block a chapter codes is written; the closing chapter exists, but its blocks stay told.
	written := siteMap.Written(chapters)
	if !written["loop"] || !written["sandbox"] || !written["compact"] || !written["retry"] || !written["skills"] || written["end"] {
		t.Errorf("unexpected written keys: %v", written)
	}
	if readable := siteMap.Readable(chapters); !readable["end"] || !readable["skills"] {
		t.Errorf("entries whose chapters exist must be readable: %v", readable)
	}
}

func readPage(t *testing.T, out, dir string) string {
	t.Helper()
	return readFile(t, filepath.Join(out, dir, "index.html"))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// between returns the part of page from the first start up to the following end.
func between(t *testing.T, page, start, end string) string {
	t.Helper()
	_, rest, ok := strings.Cut(page, start)
	if !ok {
		t.Fatalf("page has no %q", start)
	}
	part, _, ok := strings.Cut(rest, end)
	if !ok {
		t.Fatalf("page has no %q after %q", end, start)
	}
	return part
}

var sectionLink = regexp.MustCompile(`href="#(s-\d+)"`)

func TestChapterPageHasNavigation(t *testing.T) {
	out := buildSite(t)
	page := readPage(t, out, "02-real-model")

	pager := between(t, page, `<nav class="pager"`, `</nav>`)
	for _, want := range []string{`rel="prev" href="../01-messages/"`, `rel="next" href="../03-tools/"`} {
		if !strings.Contains(pager, want) {
			t.Errorf("pager lacks %q:\n%s", want, pager)
		}
	}

	sidebar := between(t, page, `<nav class="chapters-nav"`, `</nav>`)
	for _, dir := range []string{"00-map", "01-messages", "02-real-model", "03-tools", "04-agent-loop", "05-agent", "06-harness", "07-modes", "08-sessions", "09-extensions", "10-sandbox", "11-compaction", "12-retry", "13-skills", "14-beyond"} {
		if !strings.Contains(sidebar, `href="../`+dir+`/"`) {
			t.Errorf("sidebar has no link to %s", dir)
		}
	}
	// No chapter is planned any more, so nothing in the list is plain text.
	if strings.Contains(sidebar, `class="todo"`) {
		t.Errorf("sidebar lists a chapter as not written:\n%s", sidebar)
	}

	last := between(t, readPage(t, out, "14-beyond"), `<nav class="pager"`, `</nav>`)
	if !strings.Contains(last, `rel="prev" href="../13-skills/"`) || strings.Contains(last, `rel="next"`) || strings.Contains(last, "下一章还没写") {
		t.Errorf("the closing chapter's pager must lead back to chapter 13 and nowhere further:\n%s", last)
	}

	footer := between(t, page, `<footer`, `</footer>`)
	for _, want := range []string{"https://github.com/NoSugarCoffee/agent-from-zero", "https://github.com/earendil-works/pi", "https://nosugarcoffee.github.io/"} {
		if !strings.Contains(footer, `href="`+want) {
			t.Errorf("footer has no link to %s", want)
		}
	}

	toc := between(t, page, `<nav class="sections"`, `</nav>`)
	ids := sectionLink.FindAllStringSubmatch(toc, -1)
	if len(ids) == 0 {
		t.Fatal("section list is empty")
	}
	for _, id := range ids {
		if !strings.Contains(page, `id="`+id[1]+`"`) {
			t.Errorf("section list links #%s but no element has that id", id[1])
		}
	}
}

var miniBlock = regexp.MustCompile(`<li class="cell[^"]*"( aria-current="true")?[^>]*>([^<]+)</li>`)

func TestChapterPageMarksItsBlocksOnTheMiniMap(t *testing.T) {
	out := buildSite(t)
	page := readPage(t, out, "04-agent-loop")
	mini := between(t, page, `<a class="minimap" href="../"`, `</a>`)
	blocks := miniBlock.FindAllStringSubmatch(mini, -1)
	if len(blocks) == 0 {
		t.Fatalf("mini map has no blocks:\n%s", mini)
	}
	for _, block := range blocks {
		current, name := block[1] != "", block[2]
		if want := name == "循环" || name == "事件"; current != want {
			t.Errorf("block %q: current=%v, want %v", name, current, want)
		}
	}
	if !strings.Contains(page, `<a class="name" href="../">agent-from-zero</a>`) {
		t.Error("the name in the top bar must link to the homepage")
	}
}

// scriptElement matches a whole <script> element; dropping them leaves what a reader without JavaScript gets.
var scriptElement = regexp.MustCompile(`(?s)<script\b.*?</script>`)

var mapDataScript = regexp.MustCompile(`(?s)<script type="application/json" id="map-data">(.*?)</script>`)

func TestHomeShowsTheWholeMapWithoutScript(t *testing.T) {
	out := buildSite(t)
	siteMap, chapters := loadRealMap(t)
	page := readPage(t, out, ".")
	markup := scriptElement.ReplaceAllString(page, "")

	for _, layer := range siteMap.Layers {
		if !strings.Contains(markup, ">"+layer.Name+"<") {
			t.Errorf("homepage lacks layer %q", layer.Name)
		}
		for _, block := range layer.Blocks {
			if !strings.Contains(markup, ">"+block.Name+"<") {
				t.Errorf("homepage lacks block %q", block.Name)
			}
		}
	}
	for _, chapter := range chapters {
		if !strings.Contains(markup, `href="`+chapter.Dir+`/"`) {
			t.Errorf("homepage has no relative link to %s/", chapter.Dir)
		}
	}
	for _, planned := range siteMap.Planned {
		if !strings.Contains(markup, planned.Title) {
			t.Errorf("homepage lacks planned chapter %q", planned.Title)
		}
	}
	if len(siteMap.Unwritten(chapters)) == 0 && strings.Contains(between(t, markup, `<ol class="chapters">`, `</ol>`), `class="todo"`) {
		t.Error("every chapter is written, but the chapter list shows one as not written")
	}
	// A block's link is its chapter, so the map is a table of contents without the card.
	for _, layer := range siteMap.Layers {
		for _, block := range layer.Blocks {
			entry := siteMap.Entries[block.Key]
			if !siteMap.Written(chapters)[block.Key] {
				continue
			}
			link := regexp.MustCompile(`<a class="block [^"]*" href="` + regexp.QuoteMeta(entry.Chapters[0]) + `/"[^>]*>` + regexp.QuoteMeta(block.Name) + `<`)
			if !link.MatchString(markup) {
				t.Errorf("written block %q is not a link to %s/", block.Name, entry.Chapters[0])
			}
		}
	}

	match := mapDataScript.FindStringSubmatch(page)
	if match == nil {
		t.Fatal(`homepage has no <script type="application/json" id="map-data"> with the card text`)
	}
	var data struct {
		Cards map[string]struct{ Where, Title, Solves, PI, Picture, Href string }
		Tour  []string
	}
	if err := json.Unmarshal([]byte(match[1]), &data); err != nil {
		t.Fatalf("card data is not JSON: %v\n%s", err, match[1])
	}
	for key, entry := range siteMap.Entries {
		card, ok := data.Cards[key]
		if !ok || card.Where != entry.Where || card.Title != entry.Title || card.Solves != entry.Solves || card.PI != entry.PI {
			t.Errorf("card %q does not carry entry text: got %+v", key, card)
		}
	}
	if want := []string{"messages", "real", "tools", "loop", "agent", "ctx", "print", "ui", "session", "ext", "sandbox", "compact", "retry", "skills"}; !slices.Equal(data.Tour, want) {
		t.Errorf("tour = %v, want the written entries in chapter order %v", data.Tour, want)
	}
	if got := data.Cards["messages"]; got.Href != "01-messages/" || got.Picture != "01-messages/illustration/01-one-at-a-time.png" {
		t.Errorf("written card links and pictures its chapter: got %+v", got)
	}
	// The told card leads to the closing chapter that describes it, and so does each of its blocks.
	if got := data.Cards["end"]; got.Href != "14-beyond/" {
		t.Errorf("told card must link the closing chapter: got %+v", got)
	}
	for _, name := range []string{"外部工具接入", "多 agent", "RPC · SDK"} {
		if !regexp.MustCompile(`<a class="block todo told[^"]*" href="14-beyond/"[^>]*>` + regexp.QuoteMeta(name) + `<`).MatchString(markup) {
			t.Errorf("told block %q is not a dotted link to 14-beyond/", name)
		}
	}

	card := between(t, markup, `<aside class="card"`, `</aside>`)
	for _, want := range []string{siteMap.Entries["messages"].Title, `href="01-messages/"`, `src="01-messages/illustration/01-one-at-a-time.png"`} {
		if !strings.Contains(card, want) {
			t.Errorf("first card is not in the HTML: lacks %q\n%s", want, card)
		}
	}
}

var layerMarkup = regexp.MustCompile(`(?s)<div class="layer([^"]*)">\s*<div class="name">([^<]+)(.*?)</div>`)
var blockMarkup = regexp.MustCompile(`<(?:a|button) class="block ([^"]*)"[^>]*>([^<]+)(<sup>[^<]*</sup>)?</(?:a|button)>`)

func TestHomeMarksWrittenBlocks(t *testing.T) {
	out := buildSite(t)
	siteMap, chapters := loadRealMap(t)
	markup := scriptElement.ReplaceAllString(readPage(t, out, "."), "")
	written := siteMap.Written(chapters)

	classes := map[string]string{}
	marks := map[string]string{}
	for _, match := range blockMarkup.FindAllStringSubmatch(markup, -1) {
		classes[match[2]] = " " + match[1] + " "
		marks[match[2]] = match[3]
	}
	if marks["循环"] != "<sup>4</sup>" || marks["RPC · SDK"] != "" {
		t.Errorf("marks: 循环 shows %q, want <sup>4</sup>; RPC · SDK shows %q, want none", marks["循环"], marks["RPC · SDK"])
	}
	layerDone := map[string]bool{}
	for _, layer := range siteMap.Layers {
		done := true
		for _, block := range layer.Blocks {
			class, ok := classes[block.Name]
			if !ok {
				t.Errorf("block %q is not on the homepage", block.Name)
				continue
			}
			entry := siteMap.Entries[block.Key]
			done = done && (written[block.Key] || entry.Told)
			if written[block.Key] != strings.Contains(class, " written ") || written[block.Key] == strings.Contains(class, " todo ") {
				t.Errorf("block %q: class %q, written=%v", block.Name, class, written[block.Key])
			}
			if entry.Told != strings.Contains(class, " told ") {
				t.Errorf("block %q: class %q, told=%v", block.Name, class, entry.Told)
			}
		}
		layerDone[layer.Name] = done
	}
	// Every block is written or told, so no layer is left unfinished.
	for name, done := range layerDone {
		if !done {
			t.Errorf("layer %q should show 写好了: %v", name, layerDone)
		}
	}

	layers := layerMarkup.FindAllStringSubmatch(markup, -1)
	if len(layers) != len(siteMap.Layers) {
		t.Fatalf("found %d layers on the homepage, want %d", len(layers), len(siteMap.Layers))
	}
	for _, layer := range layers {
		name, says := layer[2], strings.Contains(layer[3], "写好了")
		if says != layerDone[name] || strings.Contains(layer[1], "done") != layerDone[name] {
			t.Errorf("layer %q: says 写好了=%v, class %q, want done=%v", name, says, layer[1], layerDone[name])
		}
	}
}

var cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
var cssRule = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
var hiding = regexp.MustCompile(`opacity:\s*0(\s*[;}]|\s*$)|visibility:\s*hidden|display:\s*none`)
var mapPart = regexp.MustCompile(`\.(map|layer|blocks|block|start)\b`)

func TestHomeHidesNothingByDefault(t *testing.T) {
	css, err := assets.ReadFile("static/home.css")
	if err != nil {
		t.Fatal(err)
	}
	hidden := 0
	for _, rule := range cssRule.FindAllStringSubmatch(cssComment.ReplaceAllString(string(css), ""), -1) {
		if !hiding.MatchString(rule[2]) {
			continue
		}
		for _, selector := range strings.Split(rule[1], ",") {
			if !mapPart.MatchString(selector) {
				continue
			}
			hidden++
			if !strings.Contains(selector, ".build") {
				t.Errorf("home.css hides %q without the .build class the script adds", strings.TrimSpace(selector))
			}
		}
	}
	if hidden == 0 {
		t.Error("home.css has no starting state for the build-up motion; the test no longer sees it")
	}
	page := readPage(t, buildSite(t), ".")
	if !regexp.MustCompile(`<div class="map" id="map">\s*<script>[^<]*prefers-reduced-motion[^<]*classList.add\("build"\)`).MatchString(page) {
		t.Error(`the map must start with an inline script that adds the "build" class unless motion is reduced`)
	}
	// If home.js never runs, the hidden map must come back on its own.
	inline := between(t, page, `<div class="map" id="map">`, `</script>`)
	script, err := assets.ReadFile("static/home.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(inline, `if (!map.dataset.live) map.classList.remove("build")`) || !strings.Contains(string(script), `map.dataset.live = "1"`) {
		t.Errorf("the inline script must remove .build after a timeout unless home.js set data-live; got %s", inline)
	}
}

type indexedSection struct {
	Chapter string `json:"chapter"`
	Label   string `json:"label"`
	Title   string `json:"title"`
	ID      string `json:"id"`
	Text    string `json:"text"`
}

func readSearchIndex(t *testing.T, out string) []indexedSection {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(out, "search.json"))
	if err != nil {
		t.Fatal(err)
	}
	var entries []indexedSection
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatalf("search.json is not the documented shape: %v", err)
	}
	return entries
}

func TestSearchIndexHasEverySection(t *testing.T) {
	out := buildSite(t)
	chapters, err := LoadChapters(chaptersDir)
	if err != nil {
		t.Fatal(err)
	}
	want := 0
	for _, chapter := range chapters {
		want += len(chapter.Sections)
	}
	entries := readSearchIndex(t, out)
	if len(entries) != want {
		t.Fatalf("search.json has %d entries, want one per section (%d)", len(entries), want)
	}
	pages := map[string]string{}
	for _, entry := range entries {
		page, ok := pages[entry.Chapter]
		if !ok {
			page = readPage(t, out, entry.Chapter)
			pages[entry.Chapter] = page
		}
		if !strings.Contains(page, `id="`+entry.ID+`"`) {
			t.Errorf("chapter %s has no element with id %q (section %q)", entry.Chapter, entry.ID, entry.Title)
		}
		if entry.Label == "" || entry.Title == "" {
			t.Errorf("entry %s#%s lacks label or title: %+v", entry.Chapter, entry.ID, entry)
		}
	}
}

func TestSearchIndexFindsChineseWords(t *testing.T) {
	entries := readSearchIndex(t, buildSite(t))
	// Code in a section may legitimately hold "<nil>" or "<T>", so only markup the renderer emits counts.
	tag := regexp.MustCompile(`</?(p|pre|code|span|div|a|em|strong|ul|ol|li|table|tr|td|th|img|h[1-6])[\s>/]`)
	found := false
	for _, entry := range entries {
		if tag.MatchString(entry.Text) {
			t.Errorf("%s#%s text contains an HTML tag: %q", entry.Chapter, entry.ID, tag.FindString(entry.Text))
		}
		if entry.Chapter == "01-messages" && strings.Contains(entry.Text, "喊停") {
			found = true
		}
	}
	if !found {
		t.Error("no entry of 01-messages contains 喊停")
	}
}

func TestEveryPageHasTheSearchBox(t *testing.T) {
	out := buildSite(t)
	home := readPage(t, out, ".")
	chapter := readPage(t, out, "01-messages")
	if !strings.Contains(home, `data-root=""`) || !strings.Contains(chapter, `data-root="../"`) {
		t.Error("search box must carry the page's root in data-root (empty on the homepage, ../ on a chapter)")
	}
	for name, page := range map[string]string{"home": home, "chapter": chapter} {
		if !strings.Contains(page, `role="search"`) || !strings.Contains(page, "static/search.js") {
			t.Errorf("%s page lacks the search form or its script", name)
		}
		// search.js un-hides the form; without scripts the box would be dead.
		form := between(t, page, `<form class="search"`, ">")
		if !strings.Contains(form, " hidden") {
			t.Errorf("%s page: the search form must start hidden, got %s", name, form)
		}
	}
}

func TestNotFoundPageWorksUnderASubpath(t *testing.T) {
	out := buildSite(t)
	page := readFile(t, filepath.Join(out, notFoundFile))
	for _, want := range []string{
		`href="/agent-from-zero/static/site.css"`,
		`href="/agent-from-zero/"`,
		`href="/agent-from-zero/static/favicon.png"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("404 page lacks %s", want)
		}
	}
	for _, match := range localReference.FindAllStringSubmatch(page, -1) {
		address := match[1]
		if strings.Contains(address, ":") || strings.HasPrefix(address, "#") || address == "" {
			continue
		}
		if !strings.HasPrefix(address, siteBase) {
			t.Errorf("404 page address %q is not under %s; it is shown at any depth", address, siteBase)
		}
	}

	other := t.TempDir()
	if err := Build(chaptersDir, other, "/"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, filepath.Join(other, notFoundFile)), `href="/static/site.css"`) {
		t.Error("404 page must follow the base it was built with")
	}
	for _, base := range []string{"", "agent-from-zero/", "/agent-from-zero"} {
		if err := Build(chaptersDir, t.TempDir(), base); err == nil {
			t.Errorf("base %q must be rejected: it has to start and end with /", base)
		}
	}
}

func TestEveryPageHasAFaviconAndADescription(t *testing.T) {
	out := buildSite(t)
	if _, err := os.Stat(filepath.Join(out, "static", "favicon.png")); err != nil {
		t.Fatalf("favicon missing: %v", err)
	}
	descriptions := regexp.MustCompile(`<meta name="description" content="([^"]+)">`)
	err := filepath.WalkDir(out, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".html" {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !strings.Contains(string(content), `rel="icon"`) {
			t.Errorf("%s has no favicon link", path)
		}
		if descriptions.FindStringSubmatch(string(content)) == nil {
			t.Errorf("%s has no description", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	first := regexp.MustCompile(`name="description" content="([^"]*)"`)
	if got := first.FindStringSubmatch(readPage(t, out, "01-messages")); got == nil || got[1] != "你在 ChatGPT 里见过回答一个字一个字往外冒。" {
		t.Errorf("chapter 1 description: got %v", got)
	}
	if got := first.FindStringSubmatch(readPage(t, out, "")); got == nil || strings.ContainsAny(got[1], "`[]") || !strings.HasSuffix(got[1], "。") || strings.Count(got[1], "。") != 1 {
		t.Errorf("home description must be one plain sentence: %v", got)
	}
}

func TestDescriptionIsTheFirstPlainSentence(t *testing.T) {
	cases := []struct{ source, want string }{
		{"# 标题\n\n用 `go run` 跑，见 [pi](https://x.y/z)。后面一句。\n\n第二段。\n", "用 go run 跑，见 pi。"},
		{"# 标题\n\n第一行\n接着第二行。尾巴。\n", "第一行接着第二行。"},
		{"# 标题\n\n没有句号的段落\n", "没有句号的段落"},
	}
	for _, c := range cases {
		if got := Describe([]byte(c.source)); got != c.want {
			t.Errorf("Describe(%q) = %q, want %q", c.source, got, c.want)
		}
	}
}

func TestLayerIsDoneWhenEveryBlockIsWrittenOrTold(t *testing.T) {
	siteMap := Map{
		Layers: []Layer{
			{Name: "完成", Blocks: []Block{{Name: "甲", Key: "a"}, {Name: "乙", Key: "told"}}},
			{Name: "未完", Blocks: []Block{{Name: "甲", Key: "a"}, {Name: "丙", Key: "todo"}}},
		},
		Entries: map[string]Entry{
			"a":    {Chapters: []string{"01-a"}},
			"told": {Chapters: []string{"02-end"}, Told: true},
			"todo": {Chapters: []string{"03-later"}},
		},
	}
	chapters := []Chapter{{Dir: "01-a"}, {Dir: "02-end"}}
	page := newHomePage(siteMap, chapters, map[string]string{}, "")
	if !page.Layers[0].Done {
		t.Errorf("a layer of written and told blocks must be done")
	}
	if page.Layers[1].Done {
		t.Errorf("a layer with an unwritten block that is not told must not be done")
	}
}
