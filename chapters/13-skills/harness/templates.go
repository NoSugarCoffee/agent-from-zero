package harness

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// PromptTemplate is one .md file under .afz/prompts; its name is the file name without .md.
type PromptTemplate struct {
	Name        string
	Description string // the description field, else the first non-empty body line cut to 60 runes
	Body        string
}

// BuiltinCommands are the commands the interactive mode handles itself, without the slash. A
// template with one of these names could never run, so LoadPromptTemplates skips it.
var BuiltinCommands = []string{"quit", "tree", "branch", "compact", "skills", "prompts"}

var promptsDir = path.Join(".afz", "prompts")

const descriptionRunes = 60

// LoadPromptTemplates finds <cwd>/.afz/prompts/*.md, sorted by name. A file that cannot be parsed,
// or whose name is empty, contains whitespace or matches a built-in command, is skipped with a
// diagnostic. The error is for a directory or file that cannot be read.
func LoadPromptTemplates(cwd string) ([]PromptTemplate, []SkillDiagnostic, error) {
	entries, err := os.ReadDir(filepath.Join(cwd, filepath.FromSlash(promptsDir)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("harness: load prompt templates: %w", err)
	}
	var templates []PromptTemplate
	var diagnostics []SkillDiagnostic
	for _, entry := range entries {
		name, isTemplate := strings.CutSuffix(entry.Name(), ".md")
		if !isTemplate || entry.IsDir() {
			continue
		}
		location := path.Join(promptsDir, entry.Name())
		if name == "" || strings.ContainsFunc(name, unicode.IsSpace) {
			diagnostics = append(diagnostics, SkillDiagnostic{Path: location, Message: "template name must be nonempty and contain no whitespace; skipped"})
			continue
		}
		if slices.Contains(BuiltinCommands, name) {
			diagnostics = append(diagnostics, SkillDiagnostic{Path: location, Message: fmt.Sprintf("/%s is a built-in command; skipped", name)})
			continue
		}
		data, err := readWithin(cwd, location)
		if errors.Is(err, errOutsideWorkingDir) {
			diagnostics = append(diagnostics, SkillDiagnostic{Path: location, Message: errOutsideWorkingDir.Error() + "; skipped"})
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("harness: load prompt template: %w", err)
		}
		fields, body, err := ParseFrontmatter(string(data))
		if err != nil {
			diagnostics = append(diagnostics, SkillDiagnostic{Path: location, Message: err.Error() + "; skipped"})
			continue
		}
		body = strings.TrimSpace(body)
		description := fields["description"]
		if description == "" {
			description = firstLine(body, descriptionRunes)
		}
		templates = append(templates, PromptTemplate{Name: name, Description: description, Body: body})
	}
	return templates, diagnostics, nil
}

// firstLine returns the first non-empty line of text, trimmed and cut to limit runes.
func firstLine(text string, limit int) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			if runes := []rune(line); len(runes) > limit {
				return string(runes[:limit])
			}
			return line
		}
	}
	return ""
}

// ExpandTemplate fills $1…$9, $@ and $ARGUMENTS with args split like a shell would (double and
// single quotes group words). A placeholder without an argument becomes "".
//
// The body is scanned once, so a placeholder inside an argument stays as typed.
func ExpandTemplate(body string, args string) string {
	words := splitArgs(args)
	all := strings.Join(words, " ")
	var out strings.Builder
	for i := 0; i < len(body); i++ {
		rest := body[i:]
		switch {
		case strings.HasPrefix(rest, "$ARGUMENTS"):
			out.WriteString(all)
			i += len("$ARGUMENTS") - 1
		case strings.HasPrefix(rest, "$@"):
			out.WriteString(all)
			i++
		case len(rest) >= 2 && rest[0] == '$' && rest[1] >= '1' && rest[1] <= '9':
			if n := int(rest[1] - '1'); n < len(words) {
				out.WriteString(words[n])
			}
			i++
		default:
			out.WriteByte(body[i])
		}
	}
	return out.String()
}

// splitArgs splits on spaces outside quotes. A quote may start mid-word and joins the word, as
// in a shell; an unclosed quote runs to the end of the text.
func splitArgs(args string) []string {
	var words []string
	var word strings.Builder
	inWord := false
	var quote rune
	for _, r := range args {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '"' || r == '\'':
			quote, inWord = r, true
		case unicode.IsSpace(r):
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteRune(r)
			inWord = true
		}
	}
	if inWord {
		words = append(words, word.String())
	}
	return words
}
