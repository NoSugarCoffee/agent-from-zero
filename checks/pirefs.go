package main

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

const (
	PinnedPiTag    = "v1.7.0"
	PinnedPiCommit = "fb0fe823539f6d04850f6e34748c01f01f212e1f" // what the tag must resolve to
)

// PiRef is one link into the pi repository found in a Markdown file.
type PiRef struct {
	Ref     string // the path segment after /blob/
	Path    string
	Line    int // 0 when the link has no #L anchor
	EndLine int // 0 when the link has no -L part
}

var piLink = regexp.MustCompile("https://github\\.com/earendil-works/pi/blob/([^/\\s)\\]>\"'`#]+)/([^\\s)\\]>\"'`#]+)(?:#L(\\d+)(?:-L(\\d+))?)?")

// FindPiRefs lists every link into the pi repository in markdown.
func FindPiRefs(markdown []byte) []PiRef {
	var refs []PiRef
	for _, m := range piLink.FindAllStringSubmatch(string(markdown), -1) {
		// The regexp admits digits only, so Atoi cannot fail; an absent group is 0.
		line, _ := strconv.Atoi(m[3])
		endLine, _ := strconv.Atoi(m[4])
		refs = append(refs, PiRef{Ref: m[1], Path: m[2], Line: line, EndLine: endLine})
	}
	return refs
}

// CheckPiRefs reports refs whose Ref is not PinnedPiTag. When piRepo is not empty it also
// reports a tag that does not resolve to PinnedPiCommit, and refs whose file is missing
// at that tag or whose line is past its end.
func CheckPiRefs(refs []PiRef, piRepo string) []string {
	return checkPiRefsAt(refs, piRepo, PinnedPiTag, PinnedPiCommit)
}

func checkPiRefsAt(refs []PiRef, piRepo, tag, commit string) []string {
	var problems []string
	var pinned []PiRef
	for _, r := range refs {
		if r.Ref != tag {
			problems = append(problems, fmt.Sprintf("link does not point at %s: blob/%s/%s", tag, r.Ref, r.Path))
			continue
		}
		pinned = append(pinned, r)
	}
	if piRepo == "" {
		return problems
	}

	actual, err := gitOutput(piRepo, "rev-parse", tag+"^{commit}")
	if err != nil {
		return append(problems, fmt.Sprintf("tag %s cannot be resolved in %s: %v", tag, piRepo, err))
	}
	actual = strings.TrimSpace(actual)
	if actual != commit {
		// Files read from a moved tag would prove nothing, so stop here.
		return append(problems, fmt.Sprintf("tag %s resolves to %s but the pinned commit is %s; update PinnedPiCommit only after re-verifying every pi claim", tag, actual, commit))
	}

	for _, r := range pinned {
		content, err := gitOutput(piRepo, "show", commit+":"+r.Path)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: no such file at %s", r.Path, tag))
			continue
		}
		lines := countLines(content)
		for _, line := range []int{r.Line, r.EndLine} {
			if line > lines {
				problems = append(problems, fmt.Sprintf("%s: line %d is past the end of the file at %s (%d lines)", r.Path, line, tag, lines))
			}
		}
	}
	return problems
}

func countLines(content string) int {
	n := strings.Count(content, "\n")
	if content != "" && !strings.HasSuffix(content, "\n") {
		n++
	}
	return n
}

func gitOutput(repo string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).Output()
	return string(out), err
}
