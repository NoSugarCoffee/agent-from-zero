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
			// strings.Count reports an empty string as found before every character and at the end.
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
			// Replacing only an unambiguous match keeps the model from editing a place it did not mean.
			switch n := strings.Count(content, args.OldText); {
			case n == 0:
				return "", fmt.Errorf("Could not find the exact text in %s. The old text must match exactly, including whitespace and newlines.", args.Path)
			case n > 1:
				return "", fmt.Errorf("Found %d occurrences of the text in %s. The text must be unique. Provide more context to make it unique.", n, args.Path)
			}
			if args.NewText == args.OldText {
				return "", fmt.Errorf("No changes made to %s. The replacement text is identical to the original.", args.Path)
			}
			// WriteFile truncates an existing file in place, so its permission bits stay as they were;
			// the mode argument only applies to a newly created file.
			if err := os.WriteFile(path, []byte(strings.Replace(content, args.OldText, args.NewText, 1)), 0o644); err != nil {
				return "", err
			}
			return fmt.Sprintf("Successfully replaced text in %s.", args.Path), nil
		})
}
