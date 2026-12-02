package tools

import (
	"context"
	"fmt"

	"afz/agent"
	"afz/env"
)

type writeArgs struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// NewWrite returns the write tool. It writes through e.
func NewWrite(e env.ExecutionEnv) agent.Tool {
	return agent.NewTool("write",
		"Write content to a file. Creates the file and its parent directories if needed, and overwrites it if it exists.",
		[]byte(`{"type":"object","properties":{"path":{"type":"string"},"content":{"type":"string"}},"required":["path","content"]}`),
		func(ctx context.Context, args writeArgs) (string, error) {
			defer lockFile(envPath(e, args.Path))()
			if err := e.WriteFile(ctx, args.Path, []byte(args.Content)); err != nil {
				return "", err
			}
			unit := "bytes"
			if len(args.Content) == 1 {
				unit = "byte"
			}
			return fmt.Sprintf("Successfully wrote %d %s to %s", len(args.Content), unit, args.Path), nil
		})
}
