package tools_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"afz/tools"
)

func TestTruncateHeadKeepsWholeLines(t *testing.T) {
	got := tools.TruncateHead("a\nb\nc\n", 2, 100)
	want := tools.Truncation{Text: "a\nb\n", Truncated: true, TotalLines: 3, FirstLine: 1, LastLine: 2}
	if got != want {
		t.Fatalf("maxLines=2: got %+v, want %+v", got, want)
	}

	got = tools.TruncateHead("a\nb\nc\n", 10, 100)
	want = tools.Truncation{Text: "a\nb\nc\n", Truncated: false, TotalLines: 3, FirstLine: 1, LastLine: 3}
	if got != want {
		t.Fatalf("maxLines=10: got %+v, want %+v", got, want)
	}

	got = tools.TruncateHead("", 10, 100)
	if got != (tools.Truncation{}) {
		t.Fatalf("empty: got %+v", got)
	}
}

func TestTruncateHeadByBytes(t *testing.T) {
	got := tools.TruncateHead(strings.Repeat("xxxxxxxxx\n", 3), 10, 25)
	want := tools.Truncation{Text: strings.Repeat("xxxxxxxxx\n", 2), Truncated: true, TotalLines: 3, FirstLine: 1, LastLine: 2}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestTruncateTailKeepsTheEnd(t *testing.T) {
	got := tools.TruncateTail("a\nb\nc\n", 2, 100)
	want := tools.Truncation{Text: "b\nc\n", Truncated: true, TotalLines: 3, FirstLine: 2, LastLine: 3}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestTruncateNeverSplitsARune(t *testing.T) {
	line := strings.Repeat("铁", 30)
	want := strings.Repeat("铁", 16)

	head := tools.TruncateHead(line, 10, 50)
	if head.Text != want || !utf8.ValidString(head.Text) || !head.Truncated {
		t.Fatalf("head: %+v", head)
	}
	tail := tools.TruncateTail(line, 10, 50)
	if tail.Text != want || !utf8.ValidString(tail.Text) || !tail.Truncated {
		t.Fatalf("tail: %+v", tail)
	}
}

func TestTruncateOneHugeLine(t *testing.T) {
	line := strings.Repeat("a", 200*1024)
	if got := tools.TruncateHead(line, tools.MaxLines, tools.MaxBytes); len(got.Text) != tools.MaxBytes || !got.PartialLine {
		t.Fatalf("head kept %d bytes (want %d), PartialLine %v", len(got.Text), tools.MaxBytes, got.PartialLine)
	}
	if got := tools.TruncateTail(line, tools.MaxLines, tools.MaxBytes); len(got.Text) != tools.MaxBytes || !got.PartialLine {
		t.Fatalf("tail kept %d bytes (want %d), PartialLine %v", len(got.Text), tools.MaxBytes, got.PartialLine)
	}
}

func TestTruncateNonPositiveLimitKeepsNothing(t *testing.T) {
	want := tools.Truncation{Truncated: true, TotalLines: 3}
	for _, limits := range [][2]int{{0, 100}, {10, 0}, {-1, 100}, {10, -1}} {
		if got := tools.TruncateHead("a\nb\nc\n", limits[0], limits[1]); got != want {
			t.Errorf("head %v: got %+v", limits, got)
		}
		if got := tools.TruncateTail("a\nb\nc\n", limits[0], limits[1]); got != want {
			t.Errorf("tail %v: got %+v", limits, got)
		}
	}
	if got := tools.TruncateHead("", 0, 0); got != (tools.Truncation{}) {
		t.Errorf("empty: got %+v", got)
	}
}
