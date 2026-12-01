package harness_test

import (
	"strings"
	"testing"

	"afz/agent"
	"afz/harness"
	"afz/tools"
)

// work gives the tools a directory; BuildSystemPrompt only reads their names and descriptions.
var work = &fakeEnv{cwd: "/work"}

func TestBuildSystemPromptExactText(t *testing.T) {
	got := harness.BuildSystemPrompt(harness.PromptOptions{
		Tools:        []agent.Tool{tools.NewRead(work), tools.NewBash(work)},
		ContextFiles: []harness.ContextFile{{Path: "/work/AGENTS.md", Content: "用中文回答。\n\n"}},
		Cwd:          "/work",
	})
	want := `You are a coding assistant running inside afz, a small coding agent harness. Help users inspect files, run commands, and modify code.

<tools>
- read: Read the contents of a file. Output is limited to 2000 lines or 50KB; use offset and limit to read large files in parts.
- bash: Execute a bash command in the working directory. Returns stdout and stderr together, limited to the last 2000 lines or 50KB. Optionally give a timeout in seconds.
</tools>

<rules>
- Use read to examine files instead of cat or sed.
- Be concise in your responses.
- Show file paths clearly when working with files.
</rules>

<project_context>
Project-specific instructions and guidelines:

<project_instructions path="/work/AGENTS.md">
用中文回答。
</project_instructions>
</project_context>

<cwd>
/work
</cwd>`
	if got != want {
		t.Errorf("BuildSystemPrompt returned\n%s\n\nwant\n%s", got, want)
	}
}

func TestBuildSystemPromptWithoutToolsOrContext(t *testing.T) {
	got := harness.BuildSystemPrompt(harness.PromptOptions{Tools: nil, ContextFiles: nil, Cwd: "/work"})
	if !strings.Contains(got, "<tools>\n(none)\n</tools>") {
		t.Errorf("tools section is not (none):\n%s", got)
	}
	rules := "<rules>\n- Be concise in your responses.\n- Show file paths clearly when working with files.\n</rules>"
	if !strings.Contains(got, rules) {
		t.Errorf("rules section is not only the two fixed rules:\n%s", got)
	}
	if strings.Contains(got, "<project_context>") {
		t.Errorf("prompt has a project context without context files:\n%s", got)
	}
}

func TestBuildSystemPromptEditRuleNeedsEditAndWrite(t *testing.T) {
	editRule := "- Use edit for targeted changes and write only for new files or complete rewrites."
	onlyEdit := harness.BuildSystemPrompt(harness.PromptOptions{Tools: []agent.Tool{tools.NewEdit(work)}, ContextFiles: nil, Cwd: "/work"})
	if strings.Contains(onlyEdit, editRule) {
		t.Errorf("edit rule present without the write tool:\n%s", onlyEdit)
	}
	all := harness.BuildSystemPrompt(harness.PromptOptions{Tools: tools.Coding(work), ContextFiles: nil, Cwd: "/work"})
	if !strings.Contains(all, "- Use read to examine files instead of cat or sed.\n"+editRule+"\n") {
		t.Errorf("edit rule missing or out of order with all four tools:\n%s", all)
	}
}

func TestBuildSystemPromptSkillsSection(t *testing.T) {
	got := harness.BuildSystemPrompt(harness.PromptOptions{
		Tools:        []agent.Tool{tools.NewRead(work)},
		ContextFiles: []harness.ContextFile{{Path: "/work/AGENTS.md", Content: "用中文回答。"}},
		Skills: []harness.Skill{{
			Name:        "release-notes",
			Description: "Write release notes from the git log.",
			Location:    ".afz/skills/release-notes/SKILL.md",
			Dir:         ".afz/skills/release-notes",
		}},
		Cwd: "/work",
	})
	want := `</project_context>

<skills>
The following skills provide specialized instructions for specific tasks.
Use the read tool to load a skill's file when the task matches its description.

<available_skills>
  <skill>
    <name>release-notes</name>
    <description>Write release notes from the git log.</description>
    <location>.afz/skills/release-notes/SKILL.md</location>
  </skill>
</available_skills>
</skills>

<cwd>
/work
</cwd>`
	if !strings.HasSuffix(got, want) {
		t.Errorf("BuildSystemPrompt returned\n%s\n\nwant it to end with\n%s", got, want)
	}
}

func TestBuildSystemPromptEscapesSkills(t *testing.T) {
	got := harness.BuildSystemPrompt(harness.PromptOptions{
		Skills: []harness.Skill{{
			Name:        `a&b`,
			Description: `Use <tags> & "quotes" when 'needed'.`,
			Location:    `.afz/skills/x"<y>/SKILL.md`,
		}},
		Cwd: "/work",
	})
	want := `    <name>a&amp;b</name>
    <description>Use &lt;tags&gt; &amp; &quot;quotes&quot; when 'needed'.</description>
    <location>.afz/skills/x&quot;&lt;y&gt;/SKILL.md</location>`
	if !strings.Contains(got, want) {
		t.Errorf("BuildSystemPrompt returned\n%s\n\nwant it to contain\n%s", got, want)
	}
}

func TestBuildSystemPromptWithoutSkills(t *testing.T) {
	got := harness.BuildSystemPrompt(harness.PromptOptions{Tools: tools.Coding(work), Cwd: "/work"})
	if strings.Contains(got, "<skills>") || strings.Contains(got, "available_skills") {
		t.Errorf("prompt has a skills section without skills:\n%s", got)
	}
}
