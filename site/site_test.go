package main

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const chaptersDir = "../chapters"

func buildSite(t *testing.T) string {
	t.Helper()
	out := t.TempDir()
	if err := Build(chaptersDir, out); err != nil {
		t.Fatal(err)
	}
	return out
}

func countFiles(t *testing.T, dir string) int {
	t.Helper()
	count := 0
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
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
			if want, got := countFiles(t, source), countFiles(t, filepath.Join(out, dir, name)); want != got {
				t.Errorf("%s/%s: want %d files in output, got %d", dir, name, want, got)
			}
		}
	}
	err = filepath.WalkDir(out, func(path string, entry os.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".go") {
			t.Errorf("Go source leaked into the site: %s", path)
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
		if err != nil || entry.IsDir() || filepath.Ext(page) != ".html" {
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

func TestRenderKeepsWhatTheChaptersUse(t *testing.T) {
	source := "# 标题\n\n## 小节\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n```go\nfunc main() {}\n```\n\n```diff\n-a\n+b\n```\n\n```demo\nhello\n```\n\n行内 `{\"pa` 结束。\n\n![图](illustration/a.png)\n\n[上一章](../01-messages/)\n"
	html, _, err := Render([]byte(source))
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

func TestSectionsHaveStableIDs(t *testing.T) {
	source := []byte("# 第 1 章 x\n\n## 同样的标题\n\n第一段。\n\n## 同样的标题\n\n### 子节\n\n第三段。\n")
	html, sections, err := Render(source)
	if err != nil {
		t.Fatal(err)
	}
	again, againSections, err := Render(source)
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
		if err := Build(chaptersDir, out); err == nil {
			t.Errorf("Build with out=%s must fail", out)
		}
	}
	if _, err := os.Stat(filepath.Join(chaptersDir, "01-messages", "README.md")); err != nil {
		t.Fatalf("chapters were damaged: %v", err)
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
	withNew := append(append([]Chapter{}, chapters...), Chapter{Dir: "06-x", Label: "第 6 章", Title: "x"})
	err := siteMap.Check(withNew)
	if err == nil {
		t.Fatal("a written chapter that no map entry points at must be an error")
	}
	for _, want := range []string{"06-x", "site/map.json"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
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
	written := siteMap.Written(chapters)
	if !written["loop"] || written["ctx"] || written["end"] {
		t.Errorf("unexpected written keys: %v", written)
	}
}

func readPage(t *testing.T, out, dir string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(out, dir, "index.html"))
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

var linkedPlanned = regexp.MustCompile(`<a[^>]*>[^<]*第 6 章`)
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
	for _, dir := range []string{"00-map", "01-messages", "02-real-model", "03-tools", "04-agent-loop", "05-agent"} {
		if !strings.Contains(sidebar, `href="../`+dir+`/"`) {
			t.Errorf("sidebar has no link to %s", dir)
		}
	}
	if !strings.Contains(sidebar, "第 6 章") || linkedPlanned.MatchString(sidebar) {
		t.Errorf("sidebar must list 第 6 章 as plain text:\n%s", sidebar)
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
	mini := between(t, readPage(t, out, "04-agent-loop"), `<div class="minimap"`, `</div>`)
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
}
