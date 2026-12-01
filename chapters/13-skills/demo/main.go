// Command demo shows offline, against a scripted model, the skills and prompt templates of a
// project: which skills the system prompt lists, a model that picks a skill by its description
// and reads it with the read tool, /skill:name expanded before it is sent, and a template
// filled with its arguments.
//
// With -i it starts the interactive mode in the same project, on a fake model that repeats the
// first line of what it received: try /skills, /prompts, /skill:release-notes and /review.
package main

import (
	"context"
	"flag"
	"fmt"
	"iter"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"afz/agent"
	"afz/ai"
	"afz/env"
	"afz/harness"
	"afz/modes"
	"afz/tools"
)

func main() {
	interactive := flag.Bool("i", false, "start the interactive mode on a fake model")
	flag.Parse()
	if err := run(*interactive); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// project is the demo's working directory: one skill, one skill without a description and one template.
var project = map[string]string{
	".afz/skills/release-notes/SKILL.md": `---
name: release-notes
description: Write release notes from the git log.
---

# 写发布说明

1. 用 git log 列出上个版本以来的提交。
2. 按「新功能」「修复」「文档」分组，每条一行。
3. 不写内部重构。
`,
	".afz/skills/draft/SKILL.md": `---
name: draft
---

还没写完的技能：没有 description，模型无从判断什么时候用它。
`,
	".afz/prompts/review.md": `---
description: Review a chapter.
---
检查$1 $2 $3的 README，重点看$4。逐条列出问题和所在的行。
`,
}

func run(interactive bool) error {
	dir, err := os.MkdirTemp("", "afz-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for name, content := range project {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return err
		}
	}
	skills, skillDiagnostics, err := harness.LoadSkills(dir)
	if err != nil {
		return err
	}
	templates, templateDiagnostics, err := harness.LoadPromptTemplates(dir)
	if err != nil {
		return err
	}
	diagnostics := append(skillDiagnostics, templateDiagnostics...)
	open := func(stream ai.StreamFunc) (*harness.AgentSession, error) {
		return newSession(dir, stream, skills, templates)
	}
	if interactive {
		return runInteractive(open)
	}
	ctx := context.Background()

	fmt.Println("== 系统提示词里的技能 ==")
	s, err := open(ai.NewFaux().Stream)
	if err != nil {
		return err
	}
	_, section, _ := strings.Cut(s.SystemPrompt(), "\n\n<skills>\n")
	section, _, _ = strings.Cut(section, "\n</skills>")
	fmt.Println("<skills>\n" + section + "\n</skills>")
	fmt.Println("加载时的诊断：")
	for _, d := range diagnostics {
		fmt.Printf("  %s: %s\n", d.Path, d.Message)
	}
	fmt.Println("提示词里只有名字、描述和路径，正文要等模型用 read 去读。")

	fmt.Println()
	fmt.Println("== 模型自己选中技能 ==")
	picker := ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":".afz/skills/release-notes/SKILL.md"}`)}),
		answer("照 release-notes 技能来：先用 git log 列出 v1.1 以来的提交，再按新功能、修复、文档分组，内部重构不写。"),
	)
	if s, err = open(picker.Stream); err != nil {
		return err
	}
	s.Subscribe(printEvent)
	if err := ask(ctx, s, "帮我写 v1.2 的发布说明"); err != nil {
		return err
	}
	fmt.Println("路径是相对工作目录的，read 只开得了工作目录里的文件，所以技能放在 .afz/skills/ 下。")

	fmt.Println()
	fmt.Println("== /skill: 直接展开 ==")
	direct := ai.NewFaux(answer("好的。"))
	if s, err = open(direct.Stream); err != nil {
		return err
	}
	if err := ask(ctx, s, "/skill:release-notes 只写 v1.2"); err != nil {
		return err
	}
	fmt.Println("模型收到的用户消息：")
	fmt.Println(received(direct))

	fmt.Println()
	fmt.Println("== 提示词模板 ==")
	review := ai.NewFaux(answer("好的。"))
	if s, err = open(review.Stream); err != nil {
		return err
	}
	if err := ask(ctx, s, `/review 第 3 章 "错别字和链接"`); err != nil {
		return err
	}
	fmt.Println("模型收到的用户消息：")
	fmt.Println(received(review))
	fmt.Println("参数像 shell 一样按空格切开，依次填进 $1 到 $9；一对引号里的字算一个参数，空格也留在里面。")
	return nil
}

// newSession works in dir with the coding tools, on stream, with the project's skills and templates.
func newSession(dir string, stream ai.StreamFunc, skills []harness.Skill, templates []harness.PromptTemplate) (*harness.AgentSession, error) {
	local, err := env.NewLocal(dir)
	if err != nil {
		return nil, err
	}
	return harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         stream,
		Tools:          tools.Coding(local),
		ContextCeiling: dir,
		Session:        harness.InMemorySession(),
		Env:            local,
		Skills:         skills,
		Templates:      templates,
	})
}

// ask prints the prompt and sends it.
func ask(ctx context.Context, s *harness.AgentSession, prompt string) error {
	fmt.Println(">", prompt)
	return s.Prompt(ctx, prompt)
}

// received is the text of the last user message of the model's first request.
func received(model *ai.Faux) string {
	messages := model.Calls()[0].Messages
	return messages[len(messages)-1].(ai.UserMessage).Text
}

// printEvent prints answers, tool calls and tool results; a result is indented under its call.
func printEvent(e agent.AgentEvent) {
	switch e := e.(type) {
	case agent.MessageEnd:
		if m, ok := e.Message.(ai.AssistantMessage); ok && m.Text() != "" {
			fmt.Println("[回答]", m.Text())
		}
	case agent.ToolExecutionStart:
		fmt.Printf("[工具] %s %s\n", e.ToolName, e.Args)
	case agent.ToolExecutionEnd:
		tag := "[结果]"
		if e.Result.IsError {
			tag = "[出错]"
		}
		fmt.Println(tag)
		for _, line := range strings.Split(strings.TrimRight(e.Result.Text, "\n"), "\n") {
			fmt.Println("  " + line)
		}
	}
}

func answer(text string) ai.AssistantMessage { return ai.FauxMessage(ai.TextContent{Text: text}) }

func runInteractive(open func(ai.StreamFunc) (*harness.AgentSession, error)) error {
	s, err := open(echo)
	if err != nil {
		return err
	}
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	fmt.Println("== 交互模式（假模型，只复述收到的第一行；试试 /skills、/prompts、/skill:release-notes、/review 第 3 章 \"错别字\"）==")
	return modes.RunInteractive(context.Background(), s, modes.InteractiveOptions{
		In:        os.Stdin,
		Out:       os.Stdout,
		Interrupt: interrupts,
	})
}

// echo answers with the first line of the last user message, so an expansion shows what it became.
func echo(ctx context.Context, req ai.Context) iter.Seq[ai.AssistantEvent] {
	reply := "（演示模型）"
	if m, ok := req.Messages[len(req.Messages)-1].(ai.UserMessage); ok {
		first, _, more := strings.Cut(m.Text, "\n")
		if more {
			first += "…"
		}
		reply += "收到：" + first
	}
	return ai.NewFaux(answer(reply)).Stream(ctx, req)
}
