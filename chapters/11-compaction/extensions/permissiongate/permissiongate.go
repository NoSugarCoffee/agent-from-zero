// Package permissiongate is an extension that asks the user before the model runs a shell command.
package permissiongate

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"

	"afz/harness"
)

// Mode says which commands the gate asks about.
type Mode int

const (
	AskDangerous Mode = iota // ask only for commands that match a pattern
	AskAll                   // ask before every command
)

// DangerousPatterns are the patterns AskDangerous uses when New is given none.
var DangerousPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\brm\s+(-rf?|--recursive)`),
	regexp.MustCompile(`(?i)\bsudo\b`),
	regexp.MustCompile(`(?i)\b(chmod|chown)\b.*777`),
}

const (
	question      = "允许执行这条命令吗？"
	noUIReason    = "Command blocked (no UI for confirmation)"
	refusedReason = "Blocked by user"
)

// New returns an extension that asks the user before the bash tool runs a command.
func New(mode Mode, patterns ...*regexp.Regexp) harness.Extension {
	if len(patterns) == 0 {
		patterns = DangerousPatterns
	}
	// A copy, so changing DangerousPatterns or the caller's slice later does not change a running session.
	patterns = slices.Clone(patterns)
	return func(api *harness.ExtensionAPI) {
		// The session runs OnToolCall handlers one call at a time, so two questions never overlap.
		api.OnToolCall(func(ctx context.Context, e harness.ToolCallEvent, ec harness.ExtensionContext) harness.ToolCallResult {
			if e.ToolName != "bash" {
				return harness.ToolCallResult{}
			}
			var args struct {
				Command string `json:"command"`
			}
			// The arguments passed the tool's schema, so command is a string; should
			// that ever fail, refusing is the safe answer for a guard.
			if err := json.Unmarshal(e.Args, &args); err != nil {
				return harness.ToolCallResult{Block: true, Reason: "Could not read the command of this call: " + err.Error()}
			}
			if mode != AskAll && !slices.ContainsFunc(patterns, func(p *regexp.Regexp) bool { return p.MatchString(args.Command) }) {
				return harness.ToolCallResult{}
			}
			if !ec.HasUI {
				return harness.ToolCallResult{Block: true, Reason: noUIReason}
			}
			if !ec.UI.Confirm(ctx, question, args.Command) {
				return harness.ToolCallResult{Block: true, Reason: refusedReason}
			}
			return harness.ToolCallResult{}
		})
	}
}
