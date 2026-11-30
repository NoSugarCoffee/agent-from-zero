// Package tools holds the tools the agent ships with.
package tools

import (
	"context"
	"os"
	"path/filepath"

	"afz/agent"
)

type readArgs struct {
	Path string `json:"path"`
}

// NewRead returns the read tool. Relative paths resolve against root.
func NewRead(root string) agent.Tool {
	return agent.NewTool("read", "Read the contents of a file.",
		[]byte(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
		func(ctx context.Context, args readArgs) (string, error) {
			path := args.Path
			if !filepath.IsAbs(path) {
				path = filepath.Join(root, path)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return "", err
			}
			return string(data), nil
		})
}
