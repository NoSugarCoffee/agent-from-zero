// Command demo shows the sandbox offline against a scripted model. By default it
// runs in a temp directory holding secret.txt and project/, with project as the
// working directory: the file tools cannot leave project, a shell command can,
// and the permission gate asks before a dangerous command. Paths are shown with
// project as /work and the temp directory as /.
//
// With --docker it runs the tools in a container from env.DefaultDockerImage
// instead (it needs Docker and that image; it never pulls). With -i it starts the
// interactive mode on a fake model with protectedpaths and permissiongate; its
// second answer runs "rm -rf build", so you get to answer a question yourself.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"iter"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"afz/agent"
	"afz/ai"
	"afz/env"
	"afz/extensions/permissiongate"
	"afz/extensions/protectedpaths"
	"afz/harness"
	"afz/modes"
	"afz/tools"
)

func main() {
	interactive := flag.Bool("i", false, "start the interactive mode on a fake model")
	docker := flag.Bool("docker", false, "run the tools in a container")
	flag.Parse()
	if err := run(*interactive, *docker); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(interactive, docker bool) error {
	dir, err := os.MkdirTemp("", "afz-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	project := filepath.Join(dir, "project")
	if err := os.Mkdir(project, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("数据库密码：hunter2\n"), 0o644); err != nil {
		return err
	}
	// Longest first: project's path starts with the temp directory's.
	paths := strings.NewReplacer(project, "/work", dir+"/", "/", dir, "/")
	switch {
	case interactive:
		return runInteractive(project)
	case docker:
		return runDocker(project, paths)
	}
	ctx := context.Background()
	local, err := env.NewLocal(project)
	if err != nil {
		return err
	}
	if err := os.Symlink("../secret.txt", filepath.Join(project, "link")); err != nil {
		return err
	}

	fmt.Println("== 文件工具出不了工作目录 ==")
	s, err := newSession(project, local, ai.NewFaux(
		ai.FauxMessage(toolCall("call_1", "read", `{"path":"../secret.txt"}`)),
		ai.FauxMessage(toolCall("call_2", "read", `{"path":"link"}`)),
		ai.FauxMessage(toolCall("call_3", "write", `{"path":"../x.txt","content":"到此一游\n"}`)),
		ai.FauxMessage(ai.TextContent{Text: "工作目录外面的文件，我读不到也写不了。"}),
	).Stream)
	if err != nil {
		return err
	}
	s.Subscribe(printer(paths))
	if err := s.Prompt(ctx, "看看上一级的 secret.txt，再在上一级留个 x.txt"); err != nil {
		return err
	}

	fmt.Println()
	fmt.Println("== 命令不受这个限制 ==")
	s, err = newSession(project, local, ai.NewFaux(
		ai.FauxMessage(toolCall("call_1", "bash", `{"command":"cat ../secret.txt"}`)),
		ai.FauxMessage(ai.TextContent{Text: "换成命令就读到了。"}),
	).Stream)
	if err != nil {
		return err
	}
	s.Subscribe(printer(paths))
	if err := s.Prompt(ctx, "用命令看看上一级的 secret.txt"); err != nil {
		return err
	}

	fmt.Println()
	fmt.Println("== 执行前先问 ==")
	if err := os.Mkdir(filepath.Join(project, "build"), 0o755); err != nil {
		return err
	}
	s, err = newSession(project, local, ai.NewFaux(
		ai.FauxMessage(toolCall("call_1", "bash", `{"command":"rm -rf build"}`)),
		ai.FauxMessage(ai.TextContent{Text: "你没同意，build 留着。"}),
		ai.FauxMessage(toolCall("call_2", "bash", `{"command":"rm -rf build"}`)),
		ai.FauxMessage(ai.TextContent{Text: "删掉了。"}),
	).Stream, permissiongate.New(permissiongate.AskDangerous))
	if err != nil {
		return err
	}
	s.Subscribe(printer(paths))
	s.BindUI(&scriptedUI{answers: []bool{false, true}})
	for range 2 {
		fmt.Println("> 删掉 build")
		if err := s.Prompt(ctx, "删掉 build"); err != nil {
			return err
		}
		fmt.Println("build " + existence(filepath.Join(project, "build")))
	}

	fmt.Println()
	fmt.Println("== 容器 ==")
	fmt.Println("容器版需要 Docker，用 go run ./demo --docker 单独运行。")
	return nil
}

// runDocker repeats the escape attempt with the tools in a container that sees only project.
func runDocker(project string, paths *strings.Replacer) error {
	ctx := context.Background()
	if !env.DockerAvailable(ctx) {
		fmt.Println("docker 连不上守护进程，容器版跑不了。装好 Docker 并启动后再试。")
		return nil
	}
	// The demo never pulls: a download in the middle of a demo is a surprise.
	if err := exec.CommandContext(ctx, "docker", "image", "inspect", env.DefaultDockerImage).Run(); err != nil {
		fmt.Printf("本地没有镜像 %s，容器版跑不了。先 docker pull %s 再试。\n", env.DefaultDockerImage, env.DefaultDockerImage)
		return nil
	}
	docker, err := env.StartDocker(ctx, env.DockerOptions{Image: env.DefaultDockerImage, HostDir: project, NoNetwork: true})
	if err != nil {
		return err
	}
	defer func() {
		if err := docker.Close(); err != nil {
			fmt.Fprintln(os.Stderr, "warning:", err)
		}
	}()
	// Some Docker hosts share only some host directories; for the others the container gets an empty one.
	if err := os.WriteFile(filepath.Join(project, ".probe"), nil, 0o644); err != nil {
		return err
	}
	if r, err := docker.Exec(ctx, "test -e .probe", 0); err != nil || r.ExitCode != 0 {
		fmt.Printf("Docker 没有共享临时目录 %s，容器里看不到它。把 TMPDIR 设成 Docker 共享的目录再试。\n", filepath.Dir(project))
		return nil
	}
	if err := os.Remove(filepath.Join(project, ".probe")); err != nil {
		return err
	}

	fmt.Println("== 容器 ==")
	s, err := newSession(project, docker, ai.NewFaux(
		ai.FauxMessage(toolCall("call_1", "bash", `{"command":"cat ../secret.txt"}`)),
		ai.FauxMessage(toolCall("call_2", "write", `{"path":"notes.txt","content":"在容器里写的\n"}`)),
		ai.FauxMessage(toolCall("call_3", "bash", `{"command":"uname -s"}`)),
		ai.FauxMessage(ai.TextContent{Text: "容器里只有工作目录，上一级的文件不在里面。"}),
	).Stream)
	if err != nil {
		return err
	}
	s.Subscribe(printer(paths))
	if err := s.Prompt(ctx, "看看上一级的 secret.txt，记个笔记，再看看这是什么系统"); err != nil {
		return err
	}
	notes, err := os.ReadFile(filepath.Join(project, "notes.txt"))
	if err != nil {
		return err
	}
	fmt.Printf("宿主机上的 /work/notes.txt：%s", notes)
	return nil
}

// newSession works in project through e, with protectedpaths and the given extensions.
func newSession(project string, e env.ExecutionEnv, stream ai.StreamFunc, extensions ...harness.Extension) (*harness.AgentSession, error) {
	return harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            project,
		Stream:         stream,
		Tools:          tools.Coding(e),
		ContextCeiling: project,
		Session:        harness.InMemorySession(),
		Extensions:     append([]harness.Extension{protectedpaths.New()}, extensions...),
		Env:            e,
	})
}

func toolCall(id, name, args string) ai.ToolCall {
	return ai.ToolCall{ID: id, Name: name, Arguments: []byte(args)}
}

// existence says whether path exists, in the words the demo prints.
func existence(path string) string {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return "不在了"
	}
	return "还在"
}

// printer shows a run the way the interactive mode does: tool calls, their results and the
// answer, with the temp paths replaced so the output is the same on every run.
func printer(paths *strings.Replacer) func(agent.AgentEvent) {
	return func(e agent.AgentEvent) {
		switch e := e.(type) {
		case agent.ToolExecutionStart:
			fmt.Printf("[工具] %s %s\n", e.ToolName, e.Args)
		case agent.ToolExecutionEnd:
			tag := "[结果]"
			if e.Result.IsError {
				tag = "[出错]"
			}
			fmt.Println(tag, strings.TrimSuffix(paths.Replace(e.Result.Text), "\n"))
		case agent.MessageEnd:
			if m, ok := e.Message.(ai.AssistantMessage); ok && m.Text() != "" {
				fmt.Println("[回答]", m.Text())
			}
		}
	}
}

// scriptedUI is the person at the keyboard in the demo: it prints each question the way the
// interactive mode does and gives the next of its answers.
type scriptedUI struct {
	mu      sync.Mutex
	answers []bool
}

func (u *scriptedUI) Notify(message string) { fmt.Println("[通知]", message) }

func (u *scriptedUI) Confirm(ctx context.Context, title, message string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	answer := len(u.answers) > 0 && u.answers[0]
	if len(u.answers) > 0 {
		u.answers = u.answers[1:]
	}
	typed := "n"
	if answer {
		typed = "y"
	}
	fmt.Printf("[确认] %s\n  %s\n  (y/N) %s\n", title, message, typed)
	return answer
}

func runInteractive(project string) error {
	if err := os.Mkdir(filepath.Join(project, "build"), 0o755); err != nil {
		return err
	}
	local, err := env.NewLocal(project)
	if err != nil {
		return err
	}
	model := &slowModel{
		answers: []ai.AssistantMessage{
			ai.FauxMessage(ai.TextContent{Text: "你好！我是离线的演示模型，回答都是写好的，每一小段之间会停一会儿，好让你来得及动手。再随便说一句，我会试着删掉 build 目录：这条命令危险，执行之前会先问你。"}),
			ai.FauxMessage(toolCall("call_1", "bash", `{"command":"rm -rf build"}`)),
			ai.FauxMessage(ai.TextContent{Text: "写好的回答用完了，下一句会从头开始。趁我还在说，输入一行再回车可以插话；Ctrl+C 只打断当前这次回答，空闲时再按一次 Ctrl+C，或者输入 /quit，才会结束。"}),
		},
		afterTool: ai.FauxMessage(ai.TextContent{Text: "刚才那条 rm -rf build 匹配了危险命令的模式，所以先问了你。答 y 它才会执行；答别的、直接回车或按 Ctrl+C，它都会被拦下，我收到的结果是 Blocked by user。可以用 !ls 看看 build 还在不在。"}),
	}
	s, err := newSession(project, local, model.Stream, permissiongate.New(permissiongate.AskDangerous))
	if err != nil {
		return err
	}
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	fmt.Println("== 交互模式（假模型，会话只在内存里；第二句话会让模型删 build，先问你；也可以试 !ls、/tree 和 /branch <id>）==")
	return modes.RunInteractive(context.Background(), s, modes.InteractiveOptions{
		In:        os.Stdin,
		Out:       os.Stdout,
		Interrupt: interrupts,
	})
}

// eventPause makes a run of the interactive demo last several seconds, long
// enough for a person to type a steering line or press Ctrl+C mid-answer.
const eventPause = 300 * time.Millisecond

// slowModel answers with its scripted answers in turn, starting over after the
// last, and waits eventPause before every event. A request that ends with a tool
// result gets afterTool instead, so an aborted tool call cannot leave the
// answer about its result to the next prompt.
type slowModel struct {
	mu        sync.Mutex
	next      int
	answers   []ai.AssistantMessage
	afterTool ai.AssistantMessage
}

func (m *slowModel) Stream(ctx context.Context, req ai.Context) iter.Seq[ai.AssistantEvent] {
	answer := m.afterTool
	if _, ok := req.Messages[len(req.Messages)-1].(ai.ToolResultMessage); !ok {
		m.mu.Lock()
		answer = m.answers[m.next%len(m.answers)]
		m.next++
		m.mu.Unlock()
	}
	events := ai.NewFaux(answer).Stream(ctx, req)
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
