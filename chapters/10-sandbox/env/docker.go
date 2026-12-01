package env

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// DefaultDockerImage is a small image that has bash and setsid.
const DefaultDockerImage = "debian:bookworm-slim"

// DockerOptions configures StartDocker.
type DockerOptions struct {
	Image     string // must contain bash and setsid
	HostDir   string // mounted read-write at /workspace
	NoNetwork bool
}

// dockerWorkdir is where HostDir appears inside the container.
const dockerWorkdir = "/workspace"

// Docker runs every file operation and every command inside one container.
//
// It does not check paths: the container is the boundary. Files outside /workspace
// belong to the container and disappear with it; the host's files outside HostDir
// are not in it at all.
type Docker struct {
	id    string
	execs atomic.Int64 // numbers the pid file of each command

	closeOnce sync.Once
	closeErr  error
}

// DockerAvailable reports whether the docker command can reach a daemon.
func DockerAvailable(ctx context.Context) bool {
	// `docker version` exits non-zero when the client runs but no daemon answers.
	return dockerCommand(ctx, "version", "--format", "{{.Server.Version}}").Run() == nil
}

// StartDocker starts the container. It stays up until Close.
func StartDocker(ctx context.Context, opts DockerOptions) (*Docker, error) {
	if opts.Image == "" {
		return nil, errors.New("env: DockerOptions.Image is empty; use DefaultDockerImage or another image with bash and setsid")
	}
	if opts.HostDir == "" {
		return nil, errors.New("env: DockerOptions.HostDir is empty; set it to the directory to mount at /workspace")
	}
	hostDir, err := filepath.Abs(opts.HostDir)
	if err != nil {
		return nil, fmt.Errorf("env: resolve HostDir %s: %w", opts.HostDir, err)
	}
	// Checked here: for a missing directory docker would create an empty one, owned by root, on some hosts.
	if info, err := os.Stat(hostDir); err != nil {
		return nil, fmt.Errorf("env: HostDir: %w", err)
	} else if !info.IsDir() {
		return nil, fmt.Errorf("env: HostDir %s is not a directory; give the directory the agent works in", hostDir)
	}
	// Named before it exists: when docker run fails or ctx ends halfway, the container may
	// already be there, and the name is the only handle to remove it by.
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		return nil, fmt.Errorf("env: name the container: %w", err)
	}
	name := "afz-" + hex.EncodeToString(suffix)
	// The host user's ids, so files the agent writes into the mount belong to the user, not to root.
	args := []string{"run", "-d", "--rm", "--init", "--name", name, "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())}
	if opts.NoNetwork {
		args = append(args, "--network", "none")
	}
	args = append(args, "-v", hostDir+":"+dockerWorkdir, "-w", dockerWorkdir, opts.Image, "sleep", "infinity")
	out, err := runDocker(ctx, nil, args...)
	if err != nil {
		// Its own context: ctx may be the reason docker run failed. "No such container" is
		// the usual answer and means there is nothing to clean up.
		removeCtx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_, _ = runDocker(removeCtx, nil, "rm", "-f", name)
		return nil, fmt.Errorf("env: start a container from %s: %w", opts.Image, err)
	}
	return &Docker{id: strings.TrimSpace(string(out))}, nil
}

// ID is the container's ID, for docker commands such as `docker logs`.
func (d *Docker) ID() string { return d.id }

// Close removes the container. Calling it again returns the first call's result.
func (d *Docker) Close() error {
	d.closeOnce.Do(func() {
		// Its own context: Close also runs while the caller's context is already cancelled.
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if _, err := runDocker(ctx, nil, "rm", "-f", d.id); err != nil {
			d.closeErr = fmt.Errorf("env: remove container %s: %w", d.id, err)
		}
	})
	return d.closeErr
}

// Cwd is /workspace, the mounted HostDir.
func (d *Docker) Cwd() string { return dockerWorkdir }

// ReadFile reads a file in the container; binary content comes back unchanged.
func (d *Docker) ReadFile(ctx context.Context, path string) ([]byte, error) {
	data, err := runDocker(ctx, nil, "exec", "-w", dockerWorkdir, d.id, "cat", "--", path)
	if err != nil {
		return nil, fmt.Errorf("env: read %s in the container: %w", path, err)
	}
	return data, nil
}

// WriteFile writes a file in the container, creating its parent directories. The content
// goes through stdin, so it may hold any bytes. `cat >` truncates an existing file in place,
// so its permission bits stay.
func (d *Docker) WriteFile(ctx context.Context, path string, data []byte) error {
	const script = `mkdir -p -- "$(dirname -- "$1")" && cat > "$1"`
	if _, err := runDocker(ctx, bytes.NewReader(data), "exec", "-i", "-w", dockerWorkdir, d.id, "sh", "-c", script, "sh", path); err != nil {
		return fmt.Errorf("env: write %s in the container: %w", path, err)
	}
	return nil
}

// groupScript runs the command ($1) in a new session started by setsid, so its pid is the
// process group of everything the command starts. It leaves that pid in the file ($2) for
// killGroup and replaces it with "done" when the command ends, so a kill that comes just
// after can tell a finished command from one that has not started yet. The file stays in
// the container's /tmp, a few bytes per command, and goes with the container.
const groupScript = `echo $$ > "$2"; bash -c "$1"; status=$?; echo done > "$2"; exit $status`

// Exec runs `bash -c command` in /workspace inside the container and waits for it.
// Output limits, TotalLines, timeout and abort mean the same as for Local.Exec. StopError is
// set when an aborted or timed-out command could not be killed in the container.
func (d *Docker) Exec(ctx context.Context, command string, timeout time.Duration) (ExecResult, error) {
	runCtx := ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	pidFile := fmt.Sprintf("/tmp/afz-exec-%d.pid", d.execs.Add(1))
	output := &tailBuffer{limit: KeptOutputBytes}
	// setsid -w waits for the command when setsid has to fork, so docker exec ends with it.
	cmd := dockerCommand(runCtx, "exec", "-w", dockerWorkdir, d.id,
		"setsid", "-w", "bash", "-c", groupScript, "bash", command, pidFile)
	// One writer for both streams makes exec use a single pipe, so lines keep their arrival order.
	cmd.Stdout = output
	cmd.Stderr = output
	// Killing the docker client on the host leaves the command running in the container,
	// so the cancel first kills the command's process group in there. Wait returns only
	// after Cancel has, so killErr is safe to read then.
	var killErr error
	cmd.Cancel = func() error {
		killErr = d.killGroup(pidFile)
		return cmd.Process.Kill()
	}
	// A background child keeps the pipe open after bash exits; do not wait for it forever.
	cmd.WaitDelay = time.Second

	if err := cmd.Start(); err != nil {
		return ExecResult{}, err
	}
	// Wait's error repeats what ProcessState and the contexts already say.
	_ = cmd.Wait()

	result := ExecResult{
		Output:     string(output.data),
		TotalLines: output.lines(),
		ExitCode:   cmd.ProcessState.ExitCode(),
		Aborted:    ctx.Err() != nil,
		TimedOut:   ctx.Err() == nil && runCtx.Err() != nil,
	}
	// The docker client reports its own exit code for a killed command; Local reports -1.
	if result.Aborted || result.TimedOut {
		result.ExitCode = -1
	}
	// A command left running would go on changing files after the model was told it stopped.
	if killErr != nil {
		result.StopError = killErr.Error()
	}
	return result, nil
}

// killScript kills the process group whose pid is in the file $1, and succeeds at once when
// the file says the command is done. A cancel can come before the command has written the
// file, so it waits up to two seconds for it and fails after. A kill that fails because the
// command ended meanwhile is no failure. Known gaps: a docker exec slower than two seconds
// to start runs its command after the kill gave up, and a command that deletes its file in
// /tmp cannot be killed.
const killScript = `for i in $(seq 20); do
	pid=$(cat "$1" 2>/dev/null)
	case "$pid" in
	done) exit 0 ;;
	"") sleep 0.1 ;;
	*)
		kill -KILL -- "-$pid" 2>/dev/null && exit 0
		[ "$(cat "$1")" = done ] && exit 0
		echo "could not kill process group $pid; the command may still be running" >&2; exit 1 ;;
	esac
done
echo "no pid file $1 after 2 seconds; the command may still be running" >&2; exit 1`

// killGroup kills, inside the container, every process the command of pidFile started.
func (d *Docker) killGroup(pidFile string) error {
	// Its own context: the command's context is the one that was just cancelled.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := runDocker(ctx, nil, "exec", d.id, "bash", "-c", killScript, "bash", pidFile); err != nil {
		return fmt.Errorf("env: kill the command in container %s: %w", d.id, err)
	}
	return nil
}

// dockerCommand prepares a docker client in a process group of its own. A Ctrl+C in the
// terminal reaches the whole foreground group; a client it killed would leave its command
// running in the container, out of reach of the kill that the cancelled ctx triggers.
func dockerCommand(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

// runDocker runs the docker command and returns its stdout. Its error carries docker's stderr,
// which says what went wrong far better than an exit code.
func runDocker(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := dockerCommand(ctx, args...)
	cmd.Stdin = stdin
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}
