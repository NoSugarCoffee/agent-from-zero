// Command afz is the coding agent: afz -p "prompt" answers one prompt with the
// model named by AFZ_BASE_URL, AFZ_API_KEY and AFZ_MODEL, working in the current
// directory, and prints the answer.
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
	// Ctrl+C cancels ctx, which aborts the run instead of killing the process mid-tool.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], deps{
		Getenv:    os.Getenv,
		Getwd:     os.Getwd,
		Stdout:    os.Stdout,
		Stderr:    os.Stderr,
		NewStream: ai.NewOpenAI,
	})
	stop()
	os.Exit(code)
}

// deps is everything run takes from the outside world, so tests can replace it.
type deps struct {
	Getenv    func(string) string
	Getwd     func() (string, error)
	Stdout    io.Writer
	Stderr    io.Writer
	NewStream func(cfg ai.OpenAIConfig) ai.StreamFunc
}

// run is the whole program; it returns the exit code.
func run(ctx context.Context, args []string, d deps) int {
	flags := flag.NewFlagSet("afz", flag.ContinueOnError)
	// The usage line below replaces the flag package's own messages.
	flags.SetOutput(io.Discard)
	prompt := flags.String("p", "", "the prompt to answer")
	if err := flags.Parse(args); err != nil || *prompt == "" {
		fmt.Fprintln(d.Stderr, `usage: afz -p "prompt"`)
		return 2
	}

	if err := answer(ctx, *prompt, d); err != nil {
		fmt.Fprintf(d.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func answer(ctx context.Context, prompt string, d deps) error {
	cfg, err := ai.OpenAIConfigFromEnv(d.Getenv)
	if err != nil {
		return err
	}
	cwd, err := d.Getwd()
	if err != nil {
		return err
	}
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            cwd,
		Stream:         d.NewStream(cfg),
		Tools:          tools.Coding(cwd),
		ContextCeiling: "",
	})
	if err != nil {
		return err
	}
	return modes.RunPrint(ctx, s, prompt, d.Stdout)
}
