// Package protectedpaths is an extension that keeps the model from writing to files it should not touch.
package protectedpaths

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"afz/harness"
)

// DefaultPatterns are the path fragments New protects when given none.
var DefaultPatterns = []string{".env", ".git/", "node_modules/"}

// New returns an extension that blocks write and edit calls whose path contains one of the patterns.
func New(patterns ...string) harness.Extension {
	if len(patterns) == 0 {
		patterns = DefaultPatterns
	}
	// A copy, so changing DefaultPatterns or the caller's slice later does not change a running session.
	patterns = slices.Clone(patterns)
	for i := range patterns {
		patterns[i] = strings.ToLower(patterns[i])
	}
	return func(api *harness.ExtensionAPI) {
		api.OnToolCall(func(ctx context.Context, e harness.ToolCallEvent, ec harness.ExtensionContext) harness.ToolCallResult {
			if e.ToolName != "write" && e.ToolName != "edit" {
				return harness.ToolCallResult{}
			}
			var args struct {
				Path string `json:"path"`
			}
			// The arguments passed the tool's schema, so path is a string; should
			// that ever fail, refusing is the safe answer for a guard.
			if err := json.Unmarshal(e.Args, &args); err != nil {
				return harness.ToolCallResult{Block: true, Reason: "Could not read the path of this call: " + err.Error()}
			}
			path := strings.ToLower(args.Path)
			if !slices.ContainsFunc(patterns, func(p string) bool { return strings.Contains(path, p) }) {
				return harness.ToolCallResult{}
			}
			if ec.HasUI {
				ec.UI.Notify("Blocked write to protected path: " + args.Path)
			}
			return harness.ToolCallResult{Block: true, Reason: `Path "` + args.Path + `" is protected`}
		})
	}
}
