package env

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Local works directly on this machine. Its file methods refuse paths outside root.
// Exec is not restricted: a command can reach everything the user running the agent can.
type Local struct {
	cwd  string // absolute, as given to NewLocal; what the model sees
	root string // cwd with every symlink resolved; what paths are checked against
}

// NewLocal returns a Local rooted at root, which must be an existing directory.
func NewLocal(root string) (*Local, error) {
	cwd, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("env: resolve root %s: %w", root, err)
	}
	// Resolved once here so that every check compares real locations: on macOS the temp
	// directories sit behind /var -> /private/var, and a file's resolved path starts with /private.
	real, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return nil, fmt.Errorf("env: root %s: %w", cwd, err)
	}
	info, err := os.Stat(real)
	if err != nil {
		return nil, fmt.Errorf("env: root %s: %w", cwd, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("env: root %s is not a directory; give the directory the agent works in", cwd)
	}
	return &Local{cwd: cwd, root: real}, nil
}

// Cwd returns the root as it was given, made absolute.
func (l *Local) Cwd() string { return l.cwd }

// ReadFile reads a file inside the root.
func (l *Local) ReadFile(ctx context.Context, path string) ([]byte, error) {
	real, err := l.resolve(path)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(real)
}

// WriteFile writes a file inside the root, creating its parent directories.
func (l *Local) WriteFile(ctx context.Context, path string, data []byte) error {
	real, err := l.resolve(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(real), 0o755); err != nil {
		return err
	}
	// WriteFile truncates an existing file in place, so its permission bits stay as they were;
	// the mode argument only applies to a newly created file.
	return os.WriteFile(real, data, 0o644)
}

// resolve returns the real location of a caller-given path, or an *OutsideRootError when
// that location is not the root or inside it. The check runs on the real location because a
// symlink inside the root may point anywhere.
func (l *Local) resolve(path string) (string, error) {
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(l.cwd, abs)
	}
	abs = filepath.Clean(abs)
	// Refused before any file system call: resolving a path outside the root would report
	// errors such as "not a directory" or "permission denied" that tell whether it exists.
	// The root may be named by the given path or by its resolved one.
	if !inside(l.cwd, abs) && !inside(l.root, abs) {
		return "", &OutsideRootError{Path: path, Root: l.cwd}
	}
	real, err := realPath(abs)
	if err != nil {
		return "", err
	}
	if !inside(l.root, real) {
		return "", &OutsideRootError{Path: path, Root: l.cwd}
	}
	return real, nil
}

// inside reports whether path is root or below it. Rel compares whole path segments,
// so /work2 does not count as inside /work.
func inside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// realPath resolves every symlink in an absolute, clean path. For a path that does not exist
// yet it resolves the deepest ancestor that does and appends the rest: that is where a write
// would create it.
func realPath(path string) (string, error) {
	rest := ""
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			return filepath.Join(resolved, rest), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		// A symlink whose target is missing exists itself, and a write through it creates the
		// target; so the target, not the link, is what must lie inside the root.
		if target, linkErr := os.Readlink(path); linkErr == nil {
			if !filepath.IsAbs(target) {
				dir, err := filepath.EvalSymlinks(filepath.Dir(path))
				if err != nil {
					return "", err
				}
				target = filepath.Join(dir, target)
			}
			path = filepath.Clean(target)
			continue
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", err
		}
		rest = filepath.Join(filepath.Base(path), rest)
		path = parent
	}
}

// KeptOutputBytes is how much of a command's output Exec keeps. It must stay at least twice the
// byte limit of the tools' truncation (tools.MaxBytes), so the bash tool's cut still has whole
// lines to choose from; env cannot import tools, so a test in tools checks it.
const KeptOutputBytes = 100 * 1024

// Exec runs `bash -c command` in Cwd and waits for it.
func (l *Local) Exec(ctx context.Context, command string, timeout time.Duration) (ExecResult, error) {
	runCtx := ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	output := &tailBuffer{limit: KeptOutputBytes}
	cmd := exec.CommandContext(runCtx, "bash", "-c", command)
	cmd.Dir = l.cwd
	// One writer for both streams makes exec use a single pipe, so lines keep their arrival order.
	cmd.Stdout = output
	cmd.Stderr = output
	// Children such as `sleep 30 &` would outlive a kill of bash alone; their own
	// process group lets one signal reach all of them.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	// A background child keeps the pipe open after bash exits; do not wait for it forever.
	cmd.WaitDelay = time.Second

	if err := cmd.Start(); err != nil {
		return ExecResult{}, err
	}
	// Wait's error repeats what ProcessState and the contexts already say:
	// a non-zero exit, a kill after cancellation, or ErrWaitDelay for a lingering child.
	_ = cmd.Wait()

	return ExecResult{
		Output:     string(output.data),
		TotalLines: output.lines(),
		ExitCode:   cmd.ProcessState.ExitCode(),
		Aborted:    ctx.Err() != nil,
		TimedOut:   ctx.Err() == nil && runCtx.Err() != nil,
	}, nil
}

// tailBuffer keeps only the last limit bytes written, so endless output cannot exhaust memory,
// and counts every line that passed through.
type tailBuffer struct {
	limit    int
	data     []byte
	newlines int
	written  int
	last     byte
}

// Write is called by a single goroutine: exec copies one shared pipe for Stdout and Stderr.
func (b *tailBuffer) Write(p []byte) (int, error) {
	for _, c := range p {
		if c == '\n' {
			b.newlines++
		}
	}
	if len(p) > 0 {
		b.written += len(p)
		b.last = p[len(p)-1]
	}
	b.data = append(b.data, p...)
	if extra := len(b.data) - b.limit; extra > 0 {
		b.data = append(b.data[:0], b.data[extra:]...)
	}
	return len(p), nil
}

// lines counts like the tools' line splitting: a final line without "\n" still counts.
func (b *tailBuffer) lines() int {
	if b.written > 0 && b.last != '\n' {
		return b.newlines + 1
	}
	return b.newlines
}
