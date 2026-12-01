package env_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"afz/env"
)

// testImage is the image the Docker tests run in. They never pull it: on a machine without it
// they skip, so the suite stays offline. AFZ_TEST_DOCKER_IMAGE picks another local image that
// has bash and setsid.
func testImage(t *testing.T) string {
	t.Helper()
	image := os.Getenv("AFZ_TEST_DOCKER_IMAGE")
	if image == "" {
		image = env.DefaultDockerImage
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if !env.DockerAvailable(ctx) {
		t.Skip("docker cannot reach a daemon")
	}
	if err := exec.CommandContext(ctx, "docker", "image", "inspect", image).Run(); err != nil {
		t.Skipf("image %s is not present locally; pull it or set AFZ_TEST_DOCKER_IMAGE to a local image with bash and setsid", image)
	}
	return image
}

// startDocker starts a container on a fresh "work" directory and returns it with that
// directory's parent, so a test can put files just outside the mount. The container is
// removed when the test ends, also when it fails.
func startDocker(t *testing.T, noNetwork bool) (d *env.Docker, hostDir, parent string) {
	t.Helper()
	image := testImage(t)
	parent = t.TempDir()
	hostDir = filepath.Join(parent, "work")
	if err := os.Mkdir(hostDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	d, err := env.StartDocker(ctx, env.DockerOptions{Image: image, HostDir: hostDir, NoNetwork: noNetwork})
	if err != nil {
		t.Fatalf("StartDocker returned %v", err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Errorf("Close returned %v", err)
		}
	})
	// Some Docker hosts (a Linux VM on macOS, for example) share only some host directories
	// with the daemon; for any other, docker mounts an empty directory of its own instead.
	if err := os.WriteFile(filepath.Join(hostDir, ".probe"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if r := execOK(t, d, "test -e .probe"); r.ExitCode != 0 {
		t.Skipf("the Docker host does not share %s; set TMPDIR to a directory it shares", parent)
	}
	if err := os.Remove(filepath.Join(hostDir, ".probe")); err != nil {
		t.Fatal(err)
	}
	return d, hostDir, parent
}

func execOK(t *testing.T, d *env.Docker, command string) env.ExecResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := d.Exec(ctx, command, 0)
	if err != nil {
		t.Fatalf("Exec(%q) returned %v", command, err)
	}
	return result
}

func TestDockerFilesRoundTripThroughTheMount(t *testing.T) {
	ctx := context.Background()
	d, hostDir, _ := startDocker(t, false)
	if d.Cwd() != "/workspace" {
		t.Errorf("Cwd is %q, want /workspace", d.Cwd())
	}
	data := append([]byte("第一行\x00第二行\n"), 0xff, 0x00)
	if err := d.WriteFile(ctx, "a/b.txt", data); err != nil {
		t.Fatalf("WriteFile returned %v", err)
	}
	if onHost, err := os.ReadFile(filepath.Join(hostDir, "a", "b.txt")); err != nil || !bytes.Equal(onHost, data) {
		t.Errorf("the host sees %q, %v; want %q", onHost, err, data)
	}
	if back, err := d.ReadFile(ctx, "a/b.txt"); err != nil || !bytes.Equal(back, data) {
		t.Errorf("ReadFile returned %q, %v; want %q", back, err, data)
	}

	if err := os.WriteFile(filepath.Join(hostDir, "host.txt"), []byte("宿主机写的\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := d.ReadFile(ctx, "/workspace/host.txt"); err != nil || string(got) != "宿主机写的\n" {
		t.Errorf("ReadFile(host.txt) returned %q, %v", got, err)
	}
	if _, err := d.ReadFile(ctx, "missing.txt"); err == nil || !strings.Contains(err.Error(), "missing.txt") {
		t.Errorf("ReadFile(missing.txt) returned %v, want an error naming the path", err)
	}
}

func TestDockerExecRunsInsideTheContainer(t *testing.T) {
	d, _, parent := startDocker(t, false)
	if err := os.WriteFile(filepath.Join(parent, "secret.txt"), []byte("宿主机的秘密\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for command, want := range map[string]string{"pwd": "/workspace\n", "uname -s": "Linux\n"} {
		if r := execOK(t, d, command); r.Output != want || r.ExitCode != 0 || r.TotalLines != 1 {
			t.Errorf("Exec(%q) returned %#v, want output %q", command, r, want)
		}
	}
	if r := execOK(t, d, "exit 3"); r.ExitCode != 3 {
		t.Errorf("Exec(exit 3) returned %#v, want exit code 3", r)
	}
	if r := execOK(t, d, "cat ../secret.txt"); r.ExitCode == 0 || strings.Contains(r.Output, "宿主机的秘密") {
		t.Errorf("Exec(cat ../secret.txt) returned %#v, want a failure: the host's files outside the mount are not in the container", r)
	}
}

// checkGone fails the test unless the process whose pid the command wrote to the file pid is gone.
func checkGone(t *testing.T, d *env.Docker) {
	t.Helper()
	if r := execOK(t, d, "kill -0 $(cat pid) 2>/dev/null && echo alive || echo gone"); r.Output != "gone\n" {
		t.Errorf("the command's process is %q, want gone: stopping docker exec on the host does not stop it in the container", r.Output)
	}
}

func TestDockerAbortLeavesNoProcessBehind(t *testing.T) {
	d, _, _ := startDocker(t, false)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	start := time.Now()
	r, err := d.Exec(ctx, "echo $$ > pid; exec sleep 300", 0)
	if err != nil {
		t.Fatalf("Exec returned %v", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("Exec returned after %v, want within 3s of the cancel", elapsed)
	}
	if !r.Aborted || r.TimedOut || r.ExitCode != -1 || r.StopError != "" {
		t.Errorf("Exec returned %#v, want Aborted with exit code -1 and no StopError", r)
	}
	checkGone(t, d)
}

func TestDockerTimeout(t *testing.T) {
	d, _, _ := startDocker(t, false)
	start := time.Now()
	r, err := d.Exec(context.Background(), "echo $$ > pid; exec sleep 300", time.Second)
	if err != nil {
		t.Fatalf("Exec returned %v", err)
	}
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Errorf("Exec returned after %v, want soon after the 1s timeout", elapsed)
	}
	if !r.TimedOut || r.Aborted || r.ExitCode != -1 || r.StopError != "" {
		t.Errorf("Exec returned %#v, want TimedOut with exit code -1 and no StopError", r)
	}
	checkGone(t, d)
}

func TestDockerNoNetwork(t *testing.T) {
	d, _, _ := startDocker(t, true)
	if r := execOK(t, d, "cat /sys/class/net/eth0/operstate"); r.ExitCode == 0 {
		t.Errorf("Exec returned %#v, want a failure: a container without network has no eth0", r)
	}
}

func TestDockerCloseRemovesTheContainer(t *testing.T) {
	d, _, _ := startDocker(t, false)
	if err := d.Close(); err != nil {
		t.Fatalf("Close returned %v", err)
	}
	out, err := exec.Command("docker", "ps", "-aq", "--filter", "id="+d.ID()).Output()
	if err != nil {
		t.Fatalf("docker ps returned %v", err)
	}
	if len(bytes.TrimSpace(out)) != 0 {
		t.Errorf("docker ps still lists %s after Close", out)
	}
}

func TestStartDockerReportsABadImage(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if !env.DockerAvailable(ctx) {
		t.Skip("docker cannot reach a daemon")
	}
	// Upper case is not allowed in a repository name, so docker refuses it before looking it up
	// in a registry: the test stays offline.
	d, err := env.StartDocker(ctx, env.DockerOptions{Image: "afz-NO-such-image:0", HostDir: t.TempDir()})
	if err == nil {
		d.Close()
		t.Fatal("StartDocker returned no error for an invalid image reference")
	}
	if !strings.Contains(err.Error(), "invalid reference format") {
		t.Errorf("StartDocker returned %q, want docker's message about the image", err)
	}
}

// ctrlCHelperDir names the host directory TestHelperCtrlC works in; it is set only in the helper process.
const ctrlCHelperDir = "AFZ_CTRL_C_HOST_DIR"

func TestDockerCtrlCLeavesNoProcessBehind(t *testing.T) {
	image := testImage(t)
	// startDocker checks that the Docker host shares the directory; the helper starts its own container on it.
	_, hostDir, _ := startDocker(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperCtrlC$", "-test.v")
	cmd.Env = append(os.Environ(), ctrlCHelperDir+"="+hostDir, "AFZ_TEST_DOCKER_IMAGE="+image)
	// Its own process group, like the foreground job of a terminal: the helper's Ctrl+C reaches
	// that whole group and nothing of this test.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the helper failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "process: gone") {
		t.Errorf("after Ctrl+C the command's process is not gone; helper output:\n%s", out)
	}
}

// TestHelperCtrlC is the process TestDockerCtrlCLeavesNoProcessBehind starts. It does what afz
// does: Ctrl+C cancels the context of the running command. The Ctrl+C itself is a SIGINT to
// the helper's whole process group, as a terminal sends it.
func TestHelperCtrlC(t *testing.T) {
	hostDir := os.Getenv(ctrlCHelperDir)
	if hostDir == "" {
		t.Skip("runs only as the helper process of TestDockerCtrlCLeavesNoProcessBehind")
	}
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	d, err := env.StartDocker(context.Background(), env.DockerOptions{Image: os.Getenv("AFZ_TEST_DOCKER_IMAGE"), HostDir: hostDir})
	if err != nil {
		t.Fatalf("StartDocker returned %v", err)
	}
	t.Cleanup(func() { d.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-interrupts
		// Late on purpose: a docker client the SIGINT reached dies at once, and a cancel that
		// came first would hide that, as it may by luck in afz.
		time.Sleep(500 * time.Millisecond)
		cancel()
	}()
	done := make(chan error, 1)
	go func() {
		_, err := d.Exec(ctx, "echo $$ > pid; exec sleep 300", 0)
		done <- err
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if data, err := os.ReadFile(filepath.Join(hostDir, "pid")); err == nil && len(data) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the command did not write its pid within 10 seconds")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := syscall.Kill(0, syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Logf("Exec returned %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Exec did not return within 10 seconds of Ctrl+C")
	}
	r := execOK(t, d, "kill -0 $(cat pid) 2>/dev/null && echo alive || echo gone")
	fmt.Printf("process: %s", r.Output)
}
