package harness

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Skill is one directory under .afz/skills with a SKILL.md.
type Skill struct {
	Name        string
	Description string
	Location    string // the SKILL.md path relative to the working directory, slash-separated
	Dir         string // the skill directory, relative to the working directory
}

// SkillDiagnostic explains a skill that was skipped or loaded with a warning.
type SkillDiagnostic struct {
	Path    string
	Message string
}

// skillsDir lives inside the working directory because the file tools only reach that far:
// the model loads a skill with read, and read refuses paths outside the working directory.
var skillsDir = path.Join(".afz", "skills")

const (
	skillFileName        = "SKILL.md"
	maxSkillNameLength   = 64
	maxDescriptionLength = 1024
)

// LoadSkills finds <cwd>/.afz/skills/<name>/SKILL.md, sorted by name.
//
// A skill without a description, or whose file cannot be parsed, is skipped; a skill whose name
// breaks the naming rules still loads. Both get a diagnostic. When two skills share a name, the
// one in the directory that sorts first stays. The error is for a directory that cannot be read.
//
// A SKILL.md that resolves, through symlinks, to outside the working directory is skipped with a
// diagnostic: the read tool resolves symlinks too and refuses it, so listing it would point the
// model at a file it cannot open. A symlinked skill directory inside the working directory loads.
func LoadSkills(cwd string) ([]Skill, []SkillDiagnostic, error) {
	root, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return nil, nil, fmt.Errorf("harness: load skills: resolve the working directory: %w", err)
	}
	entries, err := os.ReadDir(filepath.Join(cwd, filepath.FromSlash(skillsDir)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("harness: load skills: %w", err)
	}
	var skills []Skill
	var diagnostics []SkillDiagnostic
	// The location that claimed each name, to say which skill a duplicate lost to.
	claimed := map[string]string{}
	// os.ReadDir sorts by file name, which makes the first-found rule deterministic.
	for _, entry := range entries {
		dir := path.Join(skillsDir, entry.Name())
		// Stat, not entry.IsDir: it follows a symlinked skill directory. A dangling link is no skill.
		if info, err := os.Stat(filepath.Join(cwd, filepath.FromSlash(dir))); err != nil || !info.IsDir() {
			continue
		}
		location := path.Join(dir, skillFileName)
		resolved, err := filepath.EvalSymlinks(filepath.Join(cwd, filepath.FromSlash(location)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("harness: load skill: %w", err)
		}
		if !isWithin(root, resolved) {
			diagnostics = append(diagnostics, SkillDiagnostic{Path: location, Message: "SKILL.md resolves outside the working directory; skipped"})
			continue
		}
		data, err := os.ReadFile(resolved)
		if err != nil {
			return nil, nil, fmt.Errorf("harness: load skill: %w", err)
		}
		skill, warnings, ok := parseSkill(string(data), entry.Name(), location, dir)
		for _, w := range warnings {
			diagnostics = append(diagnostics, SkillDiagnostic{Path: location, Message: w})
		}
		if !ok {
			continue
		}
		if first, taken := claimed[skill.Name]; taken {
			diagnostics = append(diagnostics, SkillDiagnostic{Path: location,
				Message: fmt.Sprintf("name %q is already used by %s; skipped", skill.Name, first)})
			continue
		}
		claimed[skill.Name] = location
		skills = append(skills, skill)
	}
	return skills, diagnostics, nil
}

// isWithin reports whether path is root or below it; both must be resolved the same way.
func isWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// errOutsideWorkingDir is the error of readWithin for a file whose real location is outside the working directory.
var errOutsideWorkingDir = errors.New("the file resolves outside the working directory")

// readWithin reads rel, a slash-separated path below cwd, from its real location. What it reads
// goes into the prompt, so it applies read's rule: a file that symlinks take outside the working
// directory is refused with errOutsideWorkingDir. It checks at every read, not only at load time,
// because a link can be swapped in afterwards.
func readWithin(cwd, rel string) ([]byte, error) {
	root, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return nil, fmt.Errorf("resolve the working directory: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(cwd, filepath.FromSlash(rel)))
	if err != nil {
		return nil, err
	}
	if !isWithin(root, resolved) {
		return nil, fmt.Errorf("%s: %w", rel, errOutsideWorkingDir)
	}
	return os.ReadFile(resolved)
}

// parseSkill turns a SKILL.md into a Skill; ok is false when the skill must be skipped.
func parseSkill(text, dirName, location, dir string) (skill Skill, warnings []string, ok bool) {
	fields, _, err := ParseFrontmatter(text)
	if err != nil {
		return Skill{}, []string{err.Error() + "; skipped"}, false
	}
	name := fields["name"]
	if name == "" {
		name = dirName
	}
	warnings = skillNameProblems(name)
	if name != dirName {
		warnings = append(warnings, fmt.Sprintf("name %q differs from the directory name %q", name, dirName))
	}
	description := fields["description"]
	if strings.TrimSpace(description) == "" {
		// Without a description the model has nothing to choose the skill by.
		return Skill{}, append(warnings, "description is required; skipped"), false
	}
	if n := utf8.RuneCountInString(description); n > maxDescriptionLength {
		warnings = append(warnings, fmt.Sprintf("description is longer than %d characters (%d)", maxDescriptionLength, n))
	}
	return Skill{Name: name, Description: description, Location: location, Dir: dir}, warnings, true
}

var skillNamePattern = regexp.MustCompile(`^[a-z0-9-]+$`)

// skillNameProblems checks pi's naming rules, which keep a name usable in /skill:name.
func skillNameProblems(name string) []string {
	var problems []string
	if n := utf8.RuneCountInString(name); n > maxSkillNameLength {
		problems = append(problems, fmt.Sprintf("name is longer than %d characters (%d)", maxSkillNameLength, n))
	}
	if !skillNamePattern.MatchString(name) {
		problems = append(problems, "name must be lowercase letters, digits and hyphens")
	}
	if strings.HasPrefix(name, "-") || strings.HasSuffix(name, "-") {
		problems = append(problems, "name must not start or end with a hyphen")
	}
	if strings.Contains(name, "--") {
		problems = append(problems, "name must not contain two hyphens in a row")
	}
	return problems
}

const frontmatterFence = "---"

// ParseFrontmatter reads the "key: value" lines between the leading "---" lines. It returns the
// fields and the body after the closing "---".
//
// Text that does not start with a "---" line has no frontmatter: the fields are empty and the
// body is the whole text. A value may be wrapped in one pair of double quotes, which keeps the
// spaces inside. Blank lines are skipped; any other line that is not "key: value" is an error
// naming its line number.
func ParseFrontmatter(text string) (fields map[string]string, body string, err error) {
	// Files written on Windows must parse the same: editors there may add a byte order mark and CRLF.
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\uFEFF"), "\r\n", "\n")
	fields = map[string]string{}
	first, rest, _ := strings.Cut(text, "\n")
	if first != frontmatterFence {
		return fields, text, nil
	}
	lineNumber := 1
	for rest != "" {
		var line string
		line, rest, _ = strings.Cut(rest, "\n")
		lineNumber++
		if line == frontmatterFence {
			return fields, rest, nil
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		key, value, found := strings.Cut(line, ":")
		key = strings.TrimSpace(key)
		if !found || key == "" || strings.ContainsAny(key, " \t") {
			return nil, "", fmt.Errorf("frontmatter line %d: want \"key: value\", got %q", lineNumber, line)
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`) {
			value = value[1 : len(value)-1]
		}
		fields[key] = value
	}
	return nil, "", errors.New(`frontmatter: no closing "---" line`)
}
