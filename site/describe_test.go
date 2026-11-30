package main

import (
	"strings"
	"testing"
)

func TestDescribeSkipsBlocksThatAreNotParagraphs(t *testing.T) {
	cases := []struct{ name, source, want string }{
		{"image first", "# 标题\n\n![图](a.png)\n\n这是 **正文** 和 *重点*。其余。\n", "这是 正文 和 重点。"},
		{"heading, list and fence first", "# 标题\n\n## 小节\n\n- 一项\n\n```\n代码\n\n还是代码。\n```\n\n真正的段落。\n", "真正的段落。"},
	}
	for _, c := range cases {
		if got := Describe([]byte(c.source)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDescribeChapterFailsNamingTheReadme(t *testing.T) {
	_, err := describeChapter("chapters/09-x/README.md", []byte("# 第 9 章 x\n\n![图](a.png)\n\n- 列表\n"))
	if err == nil || !strings.Contains(err.Error(), "chapters/09-x/README.md") {
		t.Errorf("want an error naming the README, got %v", err)
	}
}
