package harness

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"afz/agent"
)

// PromptOptions is everything the system prompt is built from.
type PromptOptions struct {
	Tools        []agent.Tool
	ContextFiles []ContextFile
	Skills       []Skill
	Cwd          string
}

const preamble = "You are a coding assistant running inside afz, a small coding agent harness. Help users inspect files, run commands, and modify code."

// BuildSystemPrompt renders the sections in a fixed order: preamble, tools, rules, project context,
// skills, cwd. A section with nothing to say is left out, except tools, rules and cwd.
func BuildSystemPrompt(opts PromptOptions) string {
	sections := []string{
		preamble,
		tagged("tools", toolLines(opts.Tools)),
		tagged("rules", ruleLines(opts.Tools)),
	}
	if len(opts.ContextFiles) > 0 {
		sections = append(sections, tagged("project_context", projectContext(opts.ContextFiles)))
	}
	if len(opts.Skills) > 0 {
		sections = append(sections, tagged("skills", skillList(opts.Skills)))
	}
	sections = append(sections, tagged("cwd", opts.Cwd))
	return strings.Join(sections, "\n\n")
}

func tagged(name, body string) string {
	return fmt.Sprintf("<%s>\n%s\n</%s>", name, body, name)
}

func toolLines(tools []agent.Tool) string {
	if len(tools) == 0 {
		return "(none)"
	}
	lines := make([]string, len(tools))
	for i, t := range tools {
		lines[i] = fmt.Sprintf("- %s: %s", t.Name, t.Description)
	}
	return strings.Join(lines, "\n")
}

// ruleLines names a tool only when it is present, so the model is never told to use a tool it does not have.
func ruleLines(tools []agent.Tool) string {
	has := func(name string) bool {
		return slices.ContainsFunc(tools, func(t agent.Tool) bool { return t.Name == name })
	}
	var rules []string
	if has("read") {
		rules = append(rules, "- Use read to examine files instead of cat or sed.")
	}
	if has("edit") && has("write") {
		rules = append(rules, "- Use edit for targeted changes and write only for new files or complete rewrites.")
	}
	rules = append(rules,
		"- Be concise in your responses.",
		"- Show file paths clearly when working with files.",
	)
	return strings.Join(rules, "\n")
}

func projectContext(files []ContextFile) string {
	blocks := []string{"Project-specific instructions and guidelines:"}
	for _, f := range files {
		blocks = append(blocks, fmt.Sprintf("<project_instructions path=\"%s\">\n%s\n</project_instructions>",
			f.Path, strings.TrimRightFunc(f.Content, unicode.IsSpace)))
	}
	return strings.Join(blocks, "\n\n")
}

// skillList names each skill and where to read it; only the description is in the prompt, so a
// skill costs a few tokens until the model decides it needs the whole file.
func skillList(skills []Skill) string {
	lines := []string{
		"The following skills provide specialized instructions for specific tasks.",
		"Use the read tool to load a skill's file when the task matches its description.",
		"",
		"<available_skills>",
	}
	for _, s := range skills {
		lines = append(lines,
			"  <skill>",
			"    <name>"+xmlEscaper.Replace(s.Name)+"</name>",
			"    <description>"+xmlEscaper.Replace(s.Description)+"</description>",
			"    <location>"+xmlEscaper.Replace(s.Location)+"</location>",
			"  </skill>",
		)
	}
	lines = append(lines, "</available_skills>")
	return strings.Join(lines, "\n")
}

// xmlEscaper escapes the characters that could end a tag or an attribute early. Not
// xml.EscapeText: it also rewrites tabs, newlines and quotes as numeric references, which a
// model reads less easily than the plain text.
var xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
