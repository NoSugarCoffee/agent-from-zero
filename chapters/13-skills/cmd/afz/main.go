// Command afz is the coding agent. It talks to the model named by AFZ_BASE_URL,
// AFZ_API_KEY and AFZ_MODEL and works in the current directory. Without flags
// it is interactive: one message per line. afz -p "prompt" answers one prompt
// and prints the answer; with --mode json it prints every event as a line of JSON.
//
// Every conversation is saved to a new file under ~/.afz/sessions. afz -c
// continues the most recent one for the current directory, --session <file>
// uses the named file, and --no-session saves nothing.
//
// The file tools stay inside the current directory; shell commands do not. With
// --docker, files and commands both run in a container that sees only the current
// directory, at /workspace; --docker-image picks the image and --no-network cuts it
// off the network. Before a dangerous command runs, afz asks; --ask all asks before
// every command. Print and JSON mode have nobody to ask, so the command is blocked.
//
// When the conversation nears the model's context window, afz summarizes the older
// part of it; /compact does that on request. AFZ_CONTEXT_WINDOW sets the window in
// tokens, 128000 when unset.
//
// A request that fails on a rate limit, an overload, a server or network error is sent
// again up to three times, after 2, 4 and 8 seconds; Ctrl+C during the wait stops it.
// AFZ_MAX_TOKENS caps the tokens of one answer; unset, the endpoint decides.
//
// Skills are directories under .afz/skills in the current directory, each with a SKILL.md
// whose frontmatter has a description; the model reads one when a task matches it, and
// /skill:name runs it directly. Each .afz/prompts/name.md is a template that /name fills with
// its arguments. /skills and /prompts list them.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"time"

	"afz/ai"
	"afz/env"
	"afz/extensions/permissiongate"
	"afz/extensions/protectedpaths"
	"afz/harness"
	"afz/modes"
	"afz/tools"
)

func main() {
	// Ctrl+C becomes a value on this channel instead of ending the process; run
	// decides what it means in each mode.
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	code := run(context.Background(), os.Args[1:], deps{
		Getenv:         os.Getenv,
		Getwd:          os.Getwd,
		UserHomeDir:    os.UserHomeDir,
		Now:            time.Now,
		Stdin:          os.Stdin,
		Stdout:         os.Stdout,
		Stderr:         os.Stderr,
		Interrupt:      interrupts,
		NewStream:      ai.NewOpenAI,
		ContextCeiling: "",
	})
	os.Exit(code)
}

// deps is everything run takes from the outside world, so tests can replace it.
type deps struct {
	Getenv func(string) string
	Getwd  func() (string, error)
	// UserHomeDir is where ~/.afz/sessions lives; tests point it at a temp dir.
	UserHomeDir func() (string, error)
	Now         func() time.Time // names a new session file
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
	Interrupt   <-chan os.Signal // one value per Ctrl+C
	NewStream   func(cfg ai.OpenAIConfig) ai.StreamFunc
	// ContextCeiling is where the search for AGENTS.md stops; the program searches up to the root.
	ContextCeiling string
}

const usage = `usage: afz [-c | --session <file> | --no-session] [--docker [--docker-image <image>] [--no-network]] [--ask dangerous|all] [-p "prompt" [--mode text|json]]`

// askModes maps the values of --ask to the gate's modes.
var askModes = map[string]permissiongate.Mode{"dangerous": permissiongate.AskDangerous, "all": permissiongate.AskAll}

// run is the whole program; it returns the exit code.
func run(ctx context.Context, args []string, d deps) int {
	flags := flag.NewFlagSet("afz", flag.ContinueOnError)
	// The usage line below replaces the flag package's own messages.
	flags.SetOutput(io.Discard)
	prompt := flags.String("p", "", "the prompt to answer")
	mode := flags.String("mode", "text", "text or json; only with -p")
	continueLast := flags.Bool("c", false, "continue the most recent session of the current directory")
	sessionPath := flags.String("session", "", "the session file to use")
	noSession := flags.Bool("no-session", false, "save nothing")
	docker := flags.Bool("docker", false, "run files and commands in a container")
	dockerImage := flags.String("docker-image", env.DefaultDockerImage, "the container's image; only with --docker")
	noNetwork := flags.Bool("no-network", false, "give the container no network; only with --docker")
	ask := flags.String("ask", "dangerous", "ask before dangerous commands, or before all")
	// Words after the prompt are most likely an unquoted rest of it; answering only the first word would mislead.
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		fmt.Fprintln(d.Stderr, usage)
		return 2
	}
	set := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { set[f.Name] = true })
	interactive := !set["p"]
	// Values, not presence: -c=false asks for no continuing.
	sessionFlags := 0
	for _, on := range []bool{*continueLast, set["session"], *noSession} {
		if on {
			sessionFlags++
		}
	}
	askMode, askOK := askModes[*ask]
	if (set["p"] && *prompt == "") || (interactive && set["mode"]) || (*mode != "text" && *mode != "json") ||
		sessionFlags > 1 || (set["session"] && *sessionPath == "") || !askOK ||
		(!*docker && (set["docker-image"] || set["no-network"])) || *dockerImage == "" {
		fmt.Fprintln(d.Stderr, usage)
		return 2
	}

	var container *env.DockerOptions
	if *docker {
		container = &env.DockerOptions{Image: *dockerImage, NoNetwork: *noNetwork}
	}
	s, closeEnv, err := newSession(ctx, d, sessionChoice{continueLast: *continueLast, path: *sessionPath, none: *noSession}, container, askMode)
	if err == nil {
		defer closeEnv()
		switch {
		case interactive:
			err = modes.RunInteractive(ctx, s, modes.InteractiveOptions{In: d.Stdin, Out: d.Stdout, Interrupt: d.Interrupt})
		case *mode == "json":
			err = runOnce(ctx, d.Interrupt, func(ctx context.Context) error { return modes.RunJSON(ctx, s, *prompt, d.Stdout) })
		default:
			err = runOnce(ctx, d.Interrupt, func(ctx context.Context) error { return modes.RunPrint(ctx, s, *prompt, d.Stdout, d.Stderr) })
		}
	}
	if err != nil {
		fmt.Fprintf(d.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

// sessionChoice is what the session flags asked for; at most one is set.
type sessionChoice struct {
	continueLast bool   // -c
	path         string // --session
	none         bool   // --no-session
}

// newSession builds the session in the current directory. container, when set, runs the
// tools in a container instead of on this machine; closeEnv removes it and must be called
// when err is nil.
func newSession(ctx context.Context, d deps, choice sessionChoice, container *env.DockerOptions,
	ask permissiongate.Mode) (s *harness.AgentSession, closeEnv func(), err error) {
	cfg, err := ai.OpenAIConfigFromEnv(d.Getenv)
	if err != nil {
		return nil, nil, err
	}
	if cfg.MaxTokens, err = positiveInt(d.Getenv, "AFZ_MAX_TOKENS"); err != nil {
		return nil, nil, err
	}
	compaction, err := compactionSettings(d.Getenv)
	if err != nil {
		return nil, nil, err
	}
	cwd, err := d.Getwd()
	if err != nil {
		return nil, nil, err
	}
	m, err := openSession(d, cwd, choice)
	if err != nil {
		return nil, nil, err
	}
	skills, skillDiagnostics, err := harness.LoadSkills(cwd)
	if err != nil {
		return nil, nil, err
	}
	templates, templateDiagnostics, err := harness.LoadPromptTemplates(cwd)
	if err != nil {
		return nil, nil, err
	}
	// A skipped skill or template is worth a line, not a failed start: the rest still work.
	for _, diagnostic := range append(skillDiagnostics, templateDiagnostics...) {
		fmt.Fprintf(d.Stderr, "warning: %s: %s\n", diagnostic.Path, diagnostic.Message)
	}
	e, closeEnv, err := newEnv(ctx, cwd, container, d.Stderr)
	if err != nil {
		return nil, nil, err
	}
	s, err = harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            cwd,
		Stream:         d.NewStream(cfg),
		Tools:          tools.Coding(e),
		ContextCeiling: d.ContextCeiling,
		Session:        m,
		Extensions:     []harness.Extension{protectedpaths.New(), permissiongate.New(ask)},
		Env:            e,
		Compaction:     compaction,
		Retry:          harness.DefaultRetrySettings,
		Skills:         skills,
		Templates:      templates,
	})
	if err != nil {
		closeEnv()
		return nil, nil, err
	}
	return s, closeEnv, nil
}

// compactionSettings are the defaults with the window from AFZ_CONTEXT_WINDOW, when set.
func compactionSettings(getenv func(string) string) (harness.CompactionSettings, error) {
	settings := harness.DefaultCompactionSettings
	// 0 would turn automatic compaction off, which no window size means.
	window, err := positiveInt(getenv, "AFZ_CONTEXT_WINDOW")
	if err != nil {
		return harness.CompactionSettings{}, err
	}
	if window == 0 {
		return settings, nil
	}
	// Otherwise the part kept verbatim alone is over the threshold, and every prompt would compact.
	if minimum := settings.ReserveTokens + settings.KeepRecentTokens; window <= minimum {
		return harness.CompactionSettings{}, fmt.Errorf("AFZ_CONTEXT_WINDOW must be larger than %d (%d kept free for the answer plus %d kept verbatim), got %q",
			minimum, settings.ReserveTokens, settings.KeepRecentTokens, getenv("AFZ_CONTEXT_WINDOW"))
	}
	settings.ContextWindow = window
	return settings, nil
}

// positiveInt reads the environment variable name; 0 means it is unset.
func positiveInt(getenv func(string) string, name string) (int, error) {
	value := getenv(name)
	if value == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", name, value)
	}
	return n, nil
}

// newEnv returns where the tools work: this machine, or a container with cwd mounted.
func newEnv(ctx context.Context, cwd string, container *env.DockerOptions, stderr io.Writer) (env.ExecutionEnv, func(), error) {
	if container == nil {
		local, err := env.NewLocal(cwd)
		if err != nil {
			return nil, nil, err
		}
		return local, func() {}, nil
	}
	opts := *container
	opts.HostDir = cwd
	docker, err := env.StartDocker(ctx, opts)
	if err != nil {
		return nil, nil, err
	}
	// A container left behind keeps running; failing to remove it is worth a line, not a failed run.
	return docker, func() {
		if err := docker.Close(); err != nil {
			fmt.Fprintf(stderr, "warning: %v\n", err)
		}
	}, nil
}

// openSession finds the session file the flags name; without flags it is a new file.
func openSession(d deps, cwd string, choice sessionChoice) (*harness.SessionManager, error) {
	switch {
	case choice.none:
		return harness.InMemorySession(), nil
	case choice.path != "":
		path := choice.path
		// Relative to the directory the agent works in, which tests set apart from the process's own.
		if !filepath.IsAbs(path) {
			path = filepath.Join(cwd, path)
		}
		return harness.OpenSession(path)
	}
	home, err := d.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find the home directory for the session files: %w; pass --session <file> or --no-session", err)
	}
	if choice.continueLast {
		path, found, err := harness.MostRecentProjectSession(home, cwd)
		if err != nil {
			return nil, err
		}
		if found {
			return harness.OpenSession(path)
		}
	}
	return harness.OpenSession(harness.NewSessionPath(harness.SessionDir(home, cwd), d.Now()))
}

// runOnce runs a one-prompt mode, where Ctrl+C cancels ctx: that aborts the run
// instead of killing the process mid-tool.
func runOnce(ctx context.Context, interrupt <-chan os.Signal, mode func(context.Context) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-interrupt:
			cancel()
			// The default handler is back, so a second Ctrl+C ends the process
			// even if a tool ignores the cancellation.
			signal.Reset(os.Interrupt)
		case <-ctx.Done():
		}
	}()
	return mode(ctx)
}
