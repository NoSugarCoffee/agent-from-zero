package harness

// UI is how extensions and commands reach the person at the keyboard. A mode binds one with BindUI.
type UI interface {
	Notify(message string)
}

// noUI is the UI of a session no mode has bound one to: print and JSON mode have nobody to tell.
type noUI struct{}

func (noUI) Notify(string) {}
