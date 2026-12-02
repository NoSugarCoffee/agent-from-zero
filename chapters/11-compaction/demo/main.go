// Command demo shows context compaction offline against a scripted model: how the
// session estimates the size of its context, what /compact sends the model and
// writes to the session file, and how a small context window makes the session
// compact on its own before a prompt.
//
// With -i it starts the interactive mode on a fake model with a context window of
// a few hundred tokens: after a few lines the session compacts by itself, and
// /compact does it on request.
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
	"sync"
	"time"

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

func run(interactive bool) error {
	dir, err := os.MkdirTemp("", "afz-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	project := filepath.Join(dir, "project")
	if err := os.Mkdir(project, 0o755); err != nil {
		return err
	}
	files := map[string]string{"a.txt": mondayNotes, "b.txt": tuesdayNotes}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(project, name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	local, err := env.NewLocal(project)
	if err != nil {
		return err
	}
	work := workEnv{local}
	if interactive {
		return runInteractive(project, work)
	}
	ctx := context.Background()

	fmt.Println("== 估算 ==")
	s, err := newSession(project, work, harness.InMemorySession(), harness.CompactionSettings{}, threeTurns())
	if err != nil {
		return err
	}
	if err := promptThree(ctx, s); err != nil {
		return err
	}
	messages := s.Messages()
	fmt.Printf("三轮对话后有 %d 条消息，估算 %d tokens：\n", len(messages), harness.EstimateContextTokens(messages))
	last := messages[len(messages)-1].(ai.AssistantMessage)
	fmt.Printf("  最后一条助手消息报告的用量：输入 %d + 输出 %d = %d\n", last.Usage.Input, last.Usage.Output, last.Usage.Input+last.Usage.Output)
	fmt.Println("  它之后没有消息，估算部分是 0")
	next := ai.UserMessage{Text: "把这两天的安排写成一张待办清单，每一项后面注明是哪天的。"}
	withNext := harness.EstimateContextTokens(append(messages, next))
	fmt.Printf("再加一句「%s」：估算 %d tokens\n", next.Text, withNext)
	fmt.Printf("  用量 %d + 这句话 %d 个字符 / 4 向上取整 = %d\n", last.Usage.Input+last.Usage.Output, len([]rune(next.Text)), withNext-last.Usage.Input-last.Usage.Output)

	fmt.Println()
	fmt.Println("== 压缩 ==")
	path := filepath.Join(dir, "session.jsonl")
	m, err := harness.OpenSession(path)
	if err != nil {
		return err
	}
	keepLastTurn := harness.CompactionSettings{ContextWindow: 0, ReserveTokens: 0, KeepRecentTokens: 1}
	s, err = newSession(project, work, m, keepLastTurn, append(threeTurns(), summaryAnswer))
	if err != nil {
		return err
	}
	if err := promptThree(ctx, s); err != nil {
		return err
	}
	fmt.Println("压缩前模型收到的消息：")
	printRequest(s.Messages())
	before, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	result, err := s.Compact(ctx, "")
	if err != nil {
		return err
	}
	after, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fmt.Printf("Compact：%d → %d tokens。会话文件新增的一行：\n", result.TokensBefore, result.TokensAfter)
	fmt.Print(string(after[len(before):]))
	fmt.Println("压缩后模型收到的消息：")
	printRequest(s.Messages())

	fmt.Println()
	fmt.Println("== 窗口快满时自动压缩 ==")
	// Without tools the system prompt is short. The long first answer leaves the context just
	// under 180 - 20 = 160 tokens, the short second one takes it over, and replacing the first
	// turn by a summary brings it well under again, so the next prompt would not compact.
	small := harness.CompactionSettings{ContextWindow: 180, ReserveTokens: 20, KeepRecentTokens: 1}
	fmt.Printf("（窗口 %d tokens，给回答留 %d：估算超过 %d 时，下一句发出之前先压缩）\n",
		small.ContextWindow, small.ReserveTokens, small.ContextWindow-small.ReserveTokens)
	week := ai.NewFaux(
		answer(mondayNotes),
		answer("周二给登录接口加限流，细节在 b.txt 里。"),
		answer("## Goal\n排周一、周二的工作。\n## Progress\n周一改登录页，列了 12 项。\n## Key Decisions\n无。\n## Next Steps\n无。"),
		answer("先改页面再加限流：限流的倒计时要显示在新页面上。"),
	)
	s, err = harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            project,
		Stream:         week.Stream,
		Tools:          nil,
		ContextCeiling: project,
		Session:        harness.InMemorySession(),
		Env:            work,
		Compaction:     small,
	})
	if err != nil {
		return err
	}
	s.Subscribe(func(e agent.AgentEvent) {
		switch e := e.(type) {
		case harness.CompactionEndEvent:
			line, err := harness.MarshalEvent(e)
			if err != nil {
				panic(err)
			}
			fmt.Println("[事件]", string(line))
		case agent.MessageEnd:
			if m, ok := e.Message.(ai.AssistantMessage); ok {
				first, _, more := strings.Cut(m.Text(), "\n")
				if more {
					first += "…"
				}
				fmt.Printf("[回答] %s（上下文估算 %d tokens）\n", first, harness.EstimateContextTokens(s.Messages()))
			}
		}
	})
	for _, question := range []string{"周一做什么？", "周二呢？", "先做哪个？"} {
		fmt.Println(">", question)
		if err := s.Prompt(ctx, question); err != nil {
			return err
		}
	}
	fmt.Print(harness.RenderTree(s.SessionManager()))
	return nil
}

const mondayNotes = `周一：登录页改成新设计。
1. 表单换成单栏布局，输入框和按钮一样宽。
2. 按钮和输入框换成设计稿里的新样式，圆角 8px。
3. 错误提示从页面顶部挪到对应的输入框下面，用红色小字。
4. 去掉“记住密码”勾选框。
5. “忘记密码”链接放到密码框右侧。
6. 屏幕宽度小于 400px 时，左右各留 16px 边距。
7. 提交时按钮变灰并显示转圈，防止重复提交。
8. 登录失败三次后显示图形验证码，验证码图片点一下可以换一张。
9. 页面底部加上用户协议和隐私政策的链接，在新窗口打开。
10. 深色模式下的配色按设计稿第二页来，不要自己调。
11. 旧页面的样式文件整个删掉，不要留着没人用的规则。
12. 改完请设计师走查一遍，截图附在合并请求里再合并。
`

const tuesdayNotes = `周二：登录接口加限流。
1. 同一个账号一分钟内最多试 5 次。
2. 同一个 IP 一分钟内最多试 20 次。
3. 超过限制返回 HTTP 429，响应头 Retry-After 写明要等的秒数。
4. 计数放在 Redis，键里带上账号或 IP，60 秒过期。
5. 登录成功后清掉这个账号的计数。
6. 页面收到 429 时显示倒计时，倒数结束前登录按钮不能点。
7. 加监控：每分钟被限流超过 100 次就报警。
8. 上线前在测试环境用脚本压一遍，确认第 6 次请求一定被拦下。
9. 内网的健康检查请求不计数，按来源网段放行。
10. 限流的阈值写进配置，改阈值不用重新发布。
11. 被限流的请求记一行日志，带上账号、IP 和剩余等待秒数。
12. 写一份给客服的说明：用户说登不上时先看是不是被限流了。
`

// threeTurns is the script of the first two sections: read a.txt, read b.txt, sum both up.
func threeTurns() []ai.AssistantMessage {
	return []ai.AssistantMessage{
		ai.FauxMessage(toolCall("call_1", "read", `{"path":"a.txt"}`)),
		answer("a.txt 是周一的安排：登录页改成新设计，一共十二项，从单栏布局、新样式、错误提示的位置、验证码到深色模式，最后请设计师走查。"),
		ai.FauxMessage(toolCall("call_2", "read", `{"path":"b.txt"}`)),
		answer("b.txt 是周二的安排：登录接口加限流，按账号每分钟 5 次、按 IP 每分钟 20 次，超了返回 429，计数放 Redis，阈值进配置，还要加监控、日志和上线前压测。"),
		answer("两件事都和登录有关：周一改页面，周二给接口限流。"),
	}
}

var summaryAnswer = answer("## Goal\n弄清 a.txt 和 b.txt 里的安排。\n## Progress\n读了两个文件：周一改登录页，周二给接口限流。\n## Key Decisions\n无。\n## Next Steps\n回答用户的下一个问题。")

func promptThree(ctx context.Context, s *harness.AgentSession) error {
	for _, question := range []string{"a.txt 里写了什么？", "b.txt 呢？", "两个文件合起来说了什么？"} {
		if err := s.Prompt(ctx, question); err != nil {
			return err
		}
	}
	return nil
}

// newSession works in project with the coding tools, scripted by answers.
func newSession(project string, e workEnv, m *harness.SessionManager, compaction harness.CompactionSettings, answers []ai.AssistantMessage) (*harness.AgentSession, error) {
	return harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            project,
		Stream:         ai.NewFaux(answers...).Stream,
		Tools:          tools.Coding(e),
		ContextCeiling: project,
		Session:        m,
		Env:            e,
		Compaction:     compaction,
	})
}

// workEnv is the temp directory as the model is told about it: /work. The system prompt names
// the working directory, and the token counts this demo prints must not depend on where the
// temp directory is. The demo's model only reads files by relative paths and the shell runs
// in the real directory, both through the embedded Local.
type workEnv struct{ *env.Local }

func (workEnv) Cwd() string { return "/work" }

// printRequest prints the messages a request would carry, one line each: role and first line.
func printRequest(messages []agent.AgentMessage) {
	for i, m := range harness.ConvertToLLM(messages) {
		var text string
		switch m := m.(type) {
		case ai.UserMessage:
			text = m.Text
		case ai.AssistantMessage:
			text = m.Text()
			for _, call := range m.ToolCalls() {
				text += fmt.Sprintf("[%s %s]", call.Name, call.Arguments)
			}
		case ai.ToolResultMessage:
			text = m.Text
		}
		first, _, _ := strings.Cut(text, "\n")
		fmt.Printf("  %d %s: %s\n", i+1, m.Role(), first)
	}
}

func answer(text string) ai.AssistantMessage { return ai.FauxMessage(ai.TextContent{Text: text}) }

func toolCall(id, name, args string) ai.ToolCall {
	return ai.ToolCall{ID: id, Name: name, Arguments: []byte(args)}
}

// interactiveWindow is the context window of the interactive demo, in tokens.
const interactiveWindow = 380

// runInteractive uses workEnv too, so the window fills after the same number of lines everywhere.
func runInteractive(project string, work workEnv) error {
	model := &slowModel{
		answers: []ai.AssistantMessage{
			answer(fmt.Sprintf("你好！我是离线的演示模型，回答都是写好的，你说什么都一样。这个会话的上下文窗口只有 %d 个 token，"+
				"光系统提示词就占了一大半，所以再聊三四句就会满。满了以后，下一句话发出去之前会先自动压缩一次，"+
				"屏幕上会多一行提示，写着压缩前后各有多少 token。压缩之后又能再聊几句，然后再压缩一次。", interactiveWindow)),
			answer("压缩的时候，较早的对话会交给模型写成一份摘要，只有最近的一轮原样留下。摘要以一条用户消息的样子放在对话最前面，" +
				"模型照样能接着聊。原来的消息并没有删掉：会话文件里多了一条压缩记录，输入 /tree 就能看到它挂在树上的位置，" +
				"前面的消息都还在它上面。"),
			answer("也可以随时输入 /compact 手动压缩，后面可以跟一句说明，比如 /compact 重点记下文件名，这句话会原样写进摘要请求。" +
				"对话太短时它会告诉你没有可压缩的；摘要要是比它替换的内容还长，它也不压缩。压缩要等模型写完摘要，" +
				"这时按 Ctrl+C 会停下压缩，对话保持原样。"),
		},
		summary: answer("## Goal\n试压缩\n## Progress\n聊了几句\n## Key Decisions\n无\n## Next Steps\n无"),
	}
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            project,
		Stream:         model.Stream,
		Tools:          tools.Coding(work),
		ContextCeiling: project,
		Session:        harness.InMemorySession(),
		Env:            work,
		Compaction:     harness.CompactionSettings{ContextWindow: interactiveWindow, ReserveTokens: 20, KeepRecentTokens: 1},
	})
	if err != nil {
		return err
	}
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	fmt.Printf("== 交互模式（假模型，上下文窗口 %d tokens，会话只在内存里；聊几句会自动压缩，也可以试 /compact 和 /tree）==\n", interactiveWindow)
	return modes.RunInteractive(context.Background(), s, modes.InteractiveOptions{
		In:        os.Stdin,
		Out:       os.Stdout,
		Interrupt: interrupts,
	})
}

// eventPause makes a run of the interactive demo last a few seconds, long
// enough for a person to press Ctrl+C mid-answer or mid-summary.
const eventPause = 150 * time.Millisecond

// slowModel answers with its scripted answers in turn, starting over after the
// last, and waits eventPause before every event. A request without tools is a
// summary request, which gets summary instead.
type slowModel struct {
	mu      sync.Mutex
	next    int
	answers []ai.AssistantMessage
	summary ai.AssistantMessage
}

func (m *slowModel) Stream(ctx context.Context, req ai.Context) iter.Seq[ai.AssistantEvent] {
	answer := m.summary
	if len(req.Tools) > 0 {
		m.mu.Lock()
		answer = m.answers[m.next%len(m.answers)]
		m.next++
		m.mu.Unlock()
	}
	faux := ai.NewFaux(answer)
	// Long answers in short pieces would take too long to watch.
	faux.ChunkRunes = 10
	events := faux.Stream(ctx, req)
	return func(yield func(ai.AssistantEvent) bool) {
		for e := range events {
			// An abort cuts the pause short; the faux model then ends the stream aborted.
			select {
			case <-time.After(eventPause):
			case <-ctx.Done():
			}
			if !yield(e) {
				return
			}
		}
	}
}
