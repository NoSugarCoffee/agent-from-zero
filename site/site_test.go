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
