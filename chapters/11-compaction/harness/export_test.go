package harness

import (
	"io"
	"os"
)

// SetOpenFile replaces how m opens its file for writing, so a test can make a write fail halfway.
func SetOpenFile(m *SessionManager, open func(name string, flag int, perm os.FileMode) (io.WriteCloser, error)) {
	m.openFile = open
}
