// Command demo shows offline, against a scripted model, how the session deals with failed
// requests: it waits and retries a rate limit or an overload, leaves a used-up quota alone,
// refuses the tool calls of an answer the output limit cut off, and compacts once when the
// request no longer fits the context window. The waits are printed, not waited.
//
// With -i it starts the interactive mode on a fake model whose first answer to every line
// fails with HTTP 503: the session waits 2 seconds for real and retries, and Ctrl+C during
// the wait stops it.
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
	local, err := env.NewLocal(dir)
	if err != nil {
		return err
	}
	work := workEnv{local}
	if interactive {
		return runInteractive(dir, work)
	}
	ctx := context.Background()

	fmt.Println("== 先失败两次再成功 ==")
	flaky := ai.NewFaux(
		failure(`openai: HTTP 429: {"error":{"message":"Rate limit reached for requests"}}`),
		failure(`openai: HTTP 503: {"error":{"message":"The engine is currently overloaded"}}`),
		answer("你好！这次请求成功了。"),
	)
	s, err := newSession(dir, work, flaky, harness.CompactionSettings{})
	if err != nil {
		return err
	}
	if err := ask(ctx, s, "你好"); err != nil {
		return err
	}
	fmt.Printf("模型一共被请求了 %d 次。对话里的消息：\n", len(flaky.Calls()))
	printTranscript(s.Messages())
	fmt.Println("两条出错的回答留在对话和会话文件里；发请求时模型层跳过它们，模型看不到。")

	fmt.Println()
	fmt.Println("== 配额用完不重试 ==")
	broke := ai.NewFaux(failure(`openai: HTTP 429: {"error":{"message":"You exceeded your current quota, please check your plan and billing details.","type":"insufficient_quota"}}`))
	s, err = newSession(dir, work, broke, harness.CompactionSettings{})
	if err != nil {
		return err
	}
	if err := ask(ctx, s, "你好"); err != nil {
		return err
	}
	fmt.Printf("同样是 HTTP 429，但说的是配额：等多久都不会好，所以不重试。模型被请求了 %d 次。\n", len(broke.Calls()))

	fmt.Println()
	fmt.Println("== 输出被截断的工具调用 ==")
	cut := ai.NewFaux(
		ai.AssistantMessage{
			Content:    []ai.AssistantContent{toolCall("call_1", "write", `{"path":"hello.txt","content":"第一行\n第二`)},
			StopReason: ai.StopReasonLength,
		},
		ai.FauxMessage(toolCall("call_2", "write", `{"path":"hello.txt","content":"第一行\n第二行\n"}`)),
		answer("写好了。"),
	)
	s, err = newSession(dir, work, cut, harness.CompactionSettings{})
	if err != nil {
		return err
	}
	if err := ask(ctx, s, "写一个两行的 hello.txt"); err != nil {
		return err
	}
	written, err := os.ReadFile(filepath.Join(dir, "hello.txt"))
	if err != nil {
		return err
	}
	fmt.Printf("hello.txt 的内容：%q\n", written)

	fmt.Println()
	fmt.Println("== 上下文溢出：压缩一次再试 ==")
	full := ai.NewFaux(
		answer(mondayPlan),
		answer(tuesdayPlan),
		failure(`openai: HTTP 400: {"error":{"message":"This model's maximum context length is 128000 tokens. However, your messages resulted in 131072 tokens.","code":"context_length_exceeded"}}`),
		answer("## Goal\n排这周的工作。\n## Progress\n周一改登录页。\n## Key Decisions\n无。\n## Next Steps\n回答下一个问题。"),
		answer("先改页面再加限流：限流的倒计时要显示在新页面上。"),
	)
	// The window is far from full by the estimate, so only the model's own error starts the compaction.
	s, err = newSession(dir, work, full, harness.CompactionSettings{ContextWindow: 128000, ReserveTokens: 16384, KeepRecentTokens: 1})
	if err != nil {
		return err
	}
	for _, question := range []string{"周一做什么？", "周二呢？", "先做哪个？"} {
		if err := ask(ctx, s, question); err != nil {
			return err
		}
	}
	fmt.Println("压缩后对话里的消息：")
	printTranscript(s.Messages())
	return nil
}

const mondayPlan = `周一改登录页：表单换成单栏布局，按钮和输入框换成设计稿里的新样式，错误提示挪到对应的输入框下面，
去掉“记住密码”，“忘记密码”放到密码框右侧，窄屏左右各留 16px，提交时按钮变灰防止重复提交，
失败三次后显示图形验证码，底部加上用户协议和隐私政策的链接，深色模式按设计稿第二页来，
删掉旧页面的样式文件，改完请设计师走查一遍再合并。`

const tuesdayPlan = `周二给登录接口加限流：同一个账号一分钟最多试 5 次，同一个 IP 一分钟最多试 20 次，
超了返回 HTTP 429 并在 Retry-After 里写明要等的秒数，计数放在 Redis 里 60 秒过期，登录成功后清掉计数，
页面收到 429 时显示倒计时，每分钟被限流超过 100 次就报警，阈值写进配置，被限流的请求记一行日志。`

// newSession works in dir with the coding tools, on model, with the default retry settings
// except that a wait is printed instead of waited.
func newSession(dir string, work workEnv, model *ai.Faux, compaction harness.CompactionSettings) (*harness.AgentSession, error) {
	retry := harness.DefaultRetrySettings
	retry.Sleep = func(ctx context.Context, d time.Duration) error {
		fmt.Printf("（等 %s）\n", d)
		return nil
	}
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         model.Stream,
		Tools:          tools.Coding(work),
		ContextCeiling: dir,
		Session:        harness.InMemorySession(),
		Env:            work,
		Compaction:     compaction,
		Retry:          retry,
	})
	if err != nil {
		return nil, err
	}
	s.Subscribe(printEvent)
	return s, nil
}

// ask prints the prompt and sends it; the events print themselves.
func ask(ctx context.Context, s *harness.AgentSession, prompt string) error {
	fmt.Println(">", prompt)
	return s.Prompt(ctx, prompt)
}

// printEvent prints answers, errors, tool calls and the session's own events, one line each.
func printEvent(e agent.AgentEvent) {
	switch e := e.(type) {
	case agent.MessageEnd:
		m, ok := e.Message.(ai.AssistantMessage)
		switch {
		case !ok:
		case m.StopReason == ai.StopReasonError:
			fmt.Println("[出错]", m.ErrorMessage)
		case m.StopReason == ai.StopReasonLength:
			fmt.Println("[截断] 回答撞上了输出上限")
		case m.Text() != "":
			first, _, more := strings.Cut(m.Text(), "\n")
			if more {
				first += "…"
			}
			fmt.Println("[回答]", first)
		}
	case agent.ToolExecutionStart:
		fmt.Printf("[工具] %s %s\n", e.ToolName, e.Args)
	case agent.ToolExecutionEnd:
		tag := "[结果]"
		if e.Result.IsError {
			tag = "[出错]"
		}
		fmt.Println(tag, e.Result.Text)
	case harness.AutoRetryStartEvent, harness.AutoRetryEndEvent, harness.CompactionEndEvent, harness.CompactionFailedEvent:
		line, err := harness.MarshalEvent(e)
		if err != nil {
			panic(err)
		}
		fmt.Println("[事件]", string(line))
	}
}

// printTranscript prints one line per message: its role, and how an assistant message ended.
func printTranscript(messages []agent.AgentMessage) {
	for i, m := range messages {
		line := string(m.Role())
		switch m := m.(type) {
		case ai.UserMessage:
			line += ": " + m.Text
		case ai.AssistantMessage:
			line += fmt.Sprintf(" (%s)", m.StopReason)
		case harness.CompactionSummaryMessage:
			first, _, _ := strings.Cut(m.Summary, "\n")
			line += ": " + first + "…"
		}
		fmt.Printf("  %d %s\n", i+1, line)
	}
}

func answer(text string) ai.AssistantMessage { return ai.FauxMessage(ai.TextContent{Text: text}) }

func failure(message string) ai.AssistantMessage {
	return ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: message}
}

func toolCall(id, name, args string) ai.ToolCall {
	return ai.ToolCall{ID: id, Name: name, Arguments: []byte(args)}
}

// workEnv is the temp directory as the model is told about it: /work. The system prompt names
// the working directory, and the token counts this demo prints must not depend on where the
// temp directory is. The demo's model only uses relative paths, which the embedded Local
// resolves in the real directory.
type workEnv struct{ *env.Local }

func (workEnv) Cwd() string { return "/work" }

// runInteractive waits for real: the point is to try Ctrl+C during the wait.
func runInteractive(dir string, work workEnv) error {
	model := &flakyModel{answers: []string{
		"你好！我是离线的演示模型。你刚才看到的 [出错] 是故意的：我对每句话的第一次回答都是 HTTP 503，" +
			"会话等了 2 秒，重试了一次，才拿到这个回答。",
		"重试的等待一次比一次长：2 秒、4 秒、8 秒，最多三次。等待的时候按 Ctrl+C，会马上停下，不再重试，" +
			"屏幕上会写 [重试失败] retry cancelled，然后回到提示符。",
		"出错的回答没有被删掉：它留在对话和会话文件里，只是发请求时被跳过，模型看不到它。",
	}}
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         model.Stream,
		Tools:          tools.Coding(work),
		ContextCeiling: dir,
		Session:        harness.InMemorySession(),
		Env:            work,
		Compaction:     harness.CompactionSettings{},
		Retry:          harness.DefaultRetrySettings,
	})
	if err != nil {
		return err
	}
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	fmt.Println("== 交互模式（假模型，每句话的第一次回答都是 HTTP 503；等待重试时按 Ctrl+C 可以停下）==")
	return modes.RunInteractive(context.Background(), s, modes.InteractiveOptions{
		In:        os.Stdin,
		Out:       os.Stdout,
		Interrupt: interrupts,
	})
}

// eventPause makes an answer stream slowly enough to be watched.
const eventPause = 100 * time.Millisecond

// flakyModel fails every request that ends in the user's line with HTTP 503, and answers the
// retry, which ends in that failed answer, with its next answer, starting over after the last.
// It waits eventPause before every event.
type flakyModel struct {
	mu      sync.Mutex
	next    int
	answers []string
}

func (m *flakyModel) Stream(ctx context.Context, req ai.Context) iter.Seq[ai.AssistantEvent] {
	script := failure(`openai: HTTP 503: {"error":{"message":"The engine is currently overloaded"}}`)
	if _, fresh := req.Messages[len(req.Messages)-1].(ai.UserMessage); !fresh {
		m.mu.Lock()
		script = answer(m.answers[m.next%len(m.answers)])
		m.next++
		m.mu.Unlock()
	}
	faux := ai.NewFaux(script)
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
