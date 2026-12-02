package harness

import "context"

// UI is how extensions and commands reach the person at the keyboard. A mode binds one with BindUI.
type UI interface {
	Notify(message string)
	// Confirm asks a yes/no question and waits for the answer. It returns false when ctx is cancelled first.
	Confirm(ctx context.Context, title, message string) bool
}

// noUI is the UI of a session no mode has bound one to: print and JSON mode have nobody to tell.
type noUI struct{}

func (noUI) Notify(string) {}

// Confirm answers no: with nobody to ask, nothing that needs a yes may happen.
func (noUI) Confirm(context.Context, string, string) bool { return false }
