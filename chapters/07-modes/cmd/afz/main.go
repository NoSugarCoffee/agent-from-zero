// Command afz is the coding agent. It talks to the model named by AFZ_BASE_URL,
// AFZ_API_KEY and AFZ_MODEL and works in the current directory. Without flags
// it is interactive: one message per line. afz -p "prompt" answers one prompt
// and prints the answer; with --mode json it prints every event as a line of JSON.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"afz/ai"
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
	Getenv    func(string) string
	Getwd     func() (string, error)
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	Interrupt <-chan os.Signal // one value per Ctrl+C
	NewStream func(cfg ai.OpenAIConfig) ai.StreamFunc
	// ContextCeiling is where the search for AGENTS.md stops; the program searches up to the root.
	ContextCeiling string
}

const usage = `usage: afz [-p "prompt" [--mode text|json]]`

// run is the whole program; it returns the exit code.
func run(ctx context.Context, args []string, d deps) int {
	flags := flag.NewFlagSet("afz", flag.ContinueOnError)
	// The usage line below replaces the flag package's own messages.
	flags.SetOutput(io.Discard)
	prompt := flags.String("p", "", "the prompt to answer")
	mode := flags.String("mode", "text", "text or json; only with -p")
	// Words after the prompt are most likely an unquoted rest of it; answering only the first word would mislead.
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		fmt.Fprintln(d.Stderr, usage)
		return 2
	}
	set := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { set[f.Name] = true })
	interactive := !set["p"]
	if (set["p"] && *prompt == "") || (interactive && set["mode"]) || (*mode != "text" && *mode != "json") {
		fmt.Fprintln(d.Stderr, usage)
		return 2
	}

	s, err := newSession(d)
	if err == nil {
		switch {
		case interactive:
			err = modes.RunInteractive(ctx, s, modes.InteractiveOptions{In: d.Stdin, Out: d.Stdout, Interrupt: d.Interrupt})
		case *mode == "json":
			err = runOnce(ctx, d.Interrupt, func(ctx context.Context) error { return modes.RunJSON(ctx, s, *prompt, d.Stdout) })
		default:
			err = runOnce(ctx, d.Interrupt, func(ctx context.Context) error { return modes.RunPrint(ctx, s, *prompt, d.Stdout) })
		}
	}
	if err != nil {
		fmt.Fprintf(d.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func newSession(d deps) (*harness.AgentSession, error) {
	cfg, err := ai.OpenAIConfigFromEnv(d.Getenv)
	if err != nil {
		return nil, err
	}
	cwd, err := d.Getwd()
	if err != nil {
		return nil, err
	}
	return harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            cwd,
		Stream:         d.NewStream(cfg),
		Tools:          tools.Coding(cwd),
		ContextCeiling: d.ContextCeiling,
	})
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
