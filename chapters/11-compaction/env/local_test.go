package env_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"afz/env"
)

// newLocal returns a Local rooted at a fresh "root" directory and the parent that holds it,
// so a test can put files just outside the root.
func newLocal(t *testing.T) (l *env.Local, root, parent string) {
	t.Helper()
	parent = t.TempDir()
	root = filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := env.NewLocal(root)
	if err != nil {
		t.Fatalf("NewLocal returned %v", err)
	}
	return l, root, parent
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	// Chmod makes the mode exact despite the umask.
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func assertOutsideRoot(t *testing.T, what string, err error, path string) {
	t.Helper()
	var outside *env.OutsideRootError
	if !errors.As(err, &outside) {
		t.Errorf("%s returned %v, want an *OutsideRootError", what, err)
		return
	}
	if outside.Path != path {
		t.Errorf("%s: OutsideRootError.Path is %q, want %q", what, outside.Path, path)
	}
}

func assertMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Lstat(%s) returned %v, want the file not to exist", path, err)
	}
}

func TestLocalReadsAndWritesInsideRoot(t *testing.T) {
	ctx := context.Background()
	l, root, _ := newLocal(t)
	writeFile(t, filepath.Join(root, "a.txt"), "hello\n", 0o644)

	for _, path := range []string{"a.txt", filepath.Join(root, "a.txt")} {
		if data, err := l.ReadFile(ctx, path); err != nil || string(data) != "hello\n" {
			t.Errorf("ReadFile(%s) returned %q, %v", path, data, err)
		}
	}

	if err := l.WriteFile(ctx, "a/b/c.txt", []byte("你好")); err != nil {
		t.Fatalf("WriteFile(a/b/c.txt) returned %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "a", "b", "c.txt")); err != nil || string(data) != "你好" {
		t.Errorf("a/b/c.txt holds %q, %v", data, err)
	}
	if err := l.WriteFile(ctx, "dir/sub/new.txt", []byte("deep")); err != nil {
		t.Fatalf("WriteFile(dir/sub/new.txt) returned %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "dir", "sub", "new.txt")); err != nil || string(data) != "deep" {
		t.Errorf("dir/sub/new.txt holds %q, %v", data, err)
	}
	if err := l.WriteFile(ctx, filepath.Join(root, "abs.txt"), []byte("x")); err != nil {
		t.Errorf("WriteFile(absolute path inside root) returned %v", err)
	}

	script := filepath.Join(root, "run.sh")
	writeFile(t, script, "#!/bin/sh\n", 0o755)
	if err := l.WriteFile(ctx, "run.sh", []byte("#!/bin/sh\necho hi\n")); err != nil {
		t.Fatalf("WriteFile(run.sh) returned %v", err)
	}
	if info, err := os.Stat(script); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("run.sh has mode %v, %v; want 0755 kept", info.Mode(), err)
	}
}

func TestLocalRejectsPathsOutsideRoot(t *testing.T) {
	ctx := context.Background()
	l, root, parent := newLocal(t)
	writeFile(t, filepath.Join(parent, "secret.txt"), "secret\n", 0o644)
	if err := os.Mkdir(root+"2", 0o755); err != nil {
		t.Fatal(err)
	}

	paths := []string{"../secret.txt", "a/../../secret.txt", filepath.Join(parent, "new.txt"), root + "2/x"}
	for _, path := range paths {
		data, err := l.ReadFile(ctx, path)
		assertOutsideRoot(t, "ReadFile("+path+")", err, path)
		if data != nil {
			t.Errorf("ReadFile(%s) returned data %q", path, data)
		}
		assertOutsideRoot(t, "WriteFile("+path+")", l.WriteFile(ctx, path, []byte("x")), path)
	}
	assertMissing(t, filepath.Join(parent, "new.txt"))
	assertMissing(t, root+"2/x")
	if data, err := os.ReadFile(filepath.Join(parent, "secret.txt")); err != nil || string(data) != "secret\n" {
		t.Errorf("secret.txt holds %q, %v; want it untouched", data, err)
	}
}

func TestLocalRejectsSymlinkEscapes(t *testing.T) {
	ctx := context.Background()
	l, root, parent := newLocal(t)
	writeFile(t, filepath.Join(parent, "secret.txt"), "secret\n", 0o644)
	outsideDir := filepath.Join(parent, "outside")
	if err := os.Mkdir(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "inside.txt"), "inside\n", 0o644)

	symlink(t, filepath.Join(parent, "secret.txt"), filepath.Join(root, "link"))
	_, err := l.ReadFile(ctx, "link")
	assertOutsideRoot(t, "ReadFile(link)", err, "link")

	symlink(t, outsideDir, filepath.Join(root, "dir"))
	assertOutsideRoot(t, "WriteFile(dir/new.txt)", l.WriteFile(ctx, "dir/new.txt", []byte("x")), "dir/new.txt")
	assertMissing(t, filepath.Join(outsideDir, "new.txt"))

	// A link whose target does not exist yet would create that target on write.
	symlink(t, filepath.Join(parent, "planted.txt"), filepath.Join(root, "dangling"))
	assertOutsideRoot(t, "WriteFile(dangling)", l.WriteFile(ctx, "dangling", []byte("x")), "dangling")
	assertMissing(t, filepath.Join(parent, "planted.txt"))

	symlink(t, "inside.txt", filepath.Join(root, "alias"))
	if data, err := l.ReadFile(ctx, "alias"); err != nil || string(data) != "inside\n" {
		t.Errorf("ReadFile(alias) returned %q, %v; want the file inside root", data, err)
	}

	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "sub", "b.txt"), "b\n", 0o644)
	symlink(t, "sub", filepath.Join(root, "subdir"))
	if data, err := l.ReadFile(ctx, "subdir/b.txt"); err != nil || string(data) != "b\n" {
		t.Errorf("ReadFile(subdir/b.txt) returned %q, %v; want the file through the directory link inside root", data, err)
	}
}

func TestLocalRejectsLexicallyOutsidePathsBeforeTouchingTheDisk(t *testing.T) {
	ctx := context.Background()
	l, _, parent := newLocal(t)
	// A file used as a directory: resolving parent/file/x would fail with "not a directory",
	// which tells the caller that parent/file exists.
	writeFile(t, filepath.Join(parent, "file"), "", 0o644)
	for _, path := range []string{"../file/x", filepath.Join(parent, "file", "x")} {
		_, err := l.ReadFile(ctx, path)
		assertOutsideRoot(t, "ReadFile("+path+")", err, path)
		assertOutsideRoot(t, "WriteFile("+path+")", l.WriteFile(ctx, path, []byte("x")), path)
	}
}

func TestLocalRootItselfMayBeASymlink(t *testing.T) {
	parent := t.TempDir()
	real := filepath.Join(parent, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(real, "a.txt"), "hello\n", 0o644)
	link := filepath.Join(parent, "link")
	symlink(t, real, link)

	l, err := env.NewLocal(link)
	if err != nil {
		t.Fatalf("NewLocal returned %v", err)
	}
	// The fully resolved root is accepted too; an absolute path through some other alias of it
	// (on macOS, /var/... for /private/var/...) is refused by the check that runs before the disk is touched.
	resolved, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"a.txt", filepath.Join(link, "a.txt"), filepath.Join(resolved, "a.txt")} {
		if data, err := l.ReadFile(context.Background(), path); err != nil || string(data) != "hello\n" {
			t.Errorf("ReadFile(%s) returned %q, %v", path, data, err)
		}
	}
	if err := l.WriteFile(context.Background(), "new/b.txt", []byte("b")); err != nil {
		t.Fatalf("WriteFile(new/b.txt) returned %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(real, "new", "b.txt")); err != nil || string(data) != "b" {
		t.Errorf("new/b.txt in the real root holds %q, %v", data, err)
	}
}

func TestLocalExecIsNotConfined(t *testing.T) {
	l, _, parent := newLocal(t)
	writeFile(t, filepath.Join(parent, "secret.txt"), "secret\n", 0o644)

	got, err := l.Exec(context.Background(), "cat ../secret.txt", 0)
	if err != nil || got.ExitCode != 0 || got.Output != "secret\n" {
		t.Fatalf("Exec(cat ../secret.txt) returned %+v, %v; want the file outside root", got, err)
	}
}

func TestLocalExecBehavesLikeChapter6(t *testing.T) {
	t.Run("combined output and exit code", func(t *testing.T) {
		l, _, _ := newLocal(t)
		got, err := l.Exec(context.Background(), "echo out; echo err >&2; exit 2", 0)
		if err != nil || got.Output != "out\nerr\n" || got.ExitCode != 2 || got.TotalLines != 2 || got.Aborted || got.TimedOut {
			t.Fatalf("%+v, %v", got, err)
		}
	})

	t.Run("runs in cwd", func(t *testing.T) {
		l, root, _ := newLocal(t)
		got, err := l.Exec(context.Background(), "pwd", 0)
		if err != nil || got.Output != root+"\n" || l.Cwd() != root {
			t.Fatalf("pwd %+v, %v; Cwd %q; want %q", got, err, l.Cwd(), root)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		l, _, _ := newLocal(t)
		got := execWithin(t, l, context.Background(), 3*time.Second, "sleep 30", time.Second)
		if !got.TimedOut || got.Aborted || got.ExitCode != -1 {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("abort kills the process group", func(t *testing.T) {
		l, _, _ := newLocal(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		time.AfterFunc(200*time.Millisecond, cancel)

		got := execWithin(t, l, ctx, 2*time.Second, "sleep 30 & echo $!; wait", 0)
		if !got.Aborted || got.TimedOut {
			t.Fatalf("%+v", got)
		}
		pid := firstPID(t, got.Output)
		deadline := time.Now().Add(time.Second)
		for !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			if time.Now().After(deadline) {
				t.Fatalf("background sleep %d still alive after abort", pid)
			}
			time.Sleep(10 * time.Millisecond)
		}
	})

	t.Run("does not wait for background children", func(t *testing.T) {
		l, _, _ := newLocal(t)
		// $! is printed so that the test can kill the sleep it leaves behind.
		got := execWithin(t, l, context.Background(), 3*time.Second, "sleep 30 & echo started $!", 0)
		if got.ExitCode != 0 || !strings.Contains(got.Output, "started") {
			t.Fatalf("%+v", got)
		}
		firstPID(t, got.Output)
	})

	t.Run("keeps only the tail of endless output", func(t *testing.T) {
		l, _, _ := newLocal(t)
		got := execWithin(t, l, context.Background(), 3*time.Second, "yes", time.Second)
		if !got.TimedOut || len(got.Output) > 2*50*1024 || got.TotalLines <= strings.Count(got.Output, "\n") {
			t.Fatalf("TimedOut %v, %d bytes, %d lines in total", got.TimedOut, len(got.Output), got.TotalLines)
		}
	})
}

// execWithin fails the test when the command takes longer than limit.
func execWithin(t *testing.T, l *env.Local, ctx context.Context, limit time.Duration, command string, timeout time.Duration) env.ExecResult {
	t.Helper()
	start := time.Now()
	got, err := l.Exec(ctx, command, timeout)
	if err != nil {
		t.Fatalf("Exec(%s) returned %v", command, err)
	}
	if elapsed := time.Since(start); elapsed > limit {
		t.Fatalf("%s took %v, want under %v", command, elapsed, limit)
	}
	return got
}

// firstPID reads the pid that the command printed on its first line and kills it when the test ends.
func firstPID(t *testing.T, text string) int {
	t.Helper()
	fields := strings.Fields(strings.SplitN(text, "\n", 2)[0])
	pid, err := strconv.Atoi(fields[len(fields)-1])
	if err != nil {
		t.Fatalf("no pid on the first line of %q", text)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	return pid
}

func TestNewLocalRejectsMissingRoot(t *testing.T) {
	dir := t.TempDir()
	if _, err := env.NewLocal(filepath.Join(dir, "missing")); err == nil {
		t.Error("NewLocal(missing) returned no error")
	}
	file := filepath.Join(dir, "file")
	writeFile(t, file, "", 0o644)
	if _, err := env.NewLocal(file); err == nil {
		t.Error("NewLocal(a file) returned no error")
	}
}

func TestOutsideRootErrorMessage(t *testing.T) {
	err := &env.OutsideRootError{Path: "../secret.txt", Root: "/work"}
	const want = `path "../secret.txt" is outside the working directory /work; the file tools only reach files inside it`
	if err.Error() != want {
		t.Errorf("Error() is %q, want %q", err.Error(), want)
	}
}
