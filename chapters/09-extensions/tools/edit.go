package tools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"afz/agent"
)

type editArgs struct {
	Path    string `json:"path"`
	OldText string `json:"oldText"`
	NewText string `json:"newText"`
}

// NewEdit returns the edit tool. Relative paths resolve against root.
func NewEdit(root string) agent.Tool {
	return agent.NewTool("edit",
		"Edit a file by replacing exact text. oldText must match exactly one place in the file.",
		[]byte(`{"type":"object","properties":{"path":{"type":"string"},"oldText":{"type":"string"},"newText":{"type":"string"}},"required":["path","oldText","newText"]}`),
		func(ctx context.Context, args editArgs) (string, error) {
			if args.OldText == "" {
				return "", errors.New("oldText must not be empty")
			}
			path := resolve(root, args.Path)
			// Held from the read to the write back, so a parallel edit or write of the same file
			// cannot land in between and be overwritten.
			defer lockFile(path)()
			data, err := os.ReadFile(path)
			if err != nil {
				return "", err
			}
			content := string(data)
			first := strings.Index(content, args.OldText)
			if first < 0 {
				return "", fmt.Errorf("Could not find the exact text in %s. The old text must match exactly, including whitespace and newlines.", args.Path)
			}
			if strings.Contains(content[first+1:], args.OldText) {
				return "", fmt.Errorf("Found multiple matches for the text in %s. The text must be unique. Provide more context to make it unique.", args.Path)
			}
			if args.NewText == args.OldText {
				return "", fmt.Errorf("No changes made to %s. The replacement text is identical to the original.", args.Path)
			}
			// WriteFile truncates an existing file in place, so its permission bits stay as they were;
			// the mode argument only applies to a newly created file.
			updated := content[:first] + args.NewText + content[first+len(args.OldText):]
			if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
				return "", err
			}
			return fmt.Sprintf("Successfully replaced text in %s.", args.Path), nil
		})
}
