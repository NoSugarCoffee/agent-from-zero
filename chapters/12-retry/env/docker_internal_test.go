package env

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// The kill path cannot be timed from outside: a command that ends just before the cancel
// leaves a window of milliseconds. These tests call killGroup on a finished command directly.

func startInternalDocker(t *testing.T) *Docker {
	t.Helper()
	image := os.Getenv("AFZ_TEST_DOCKER_IMAGE")
	if image == "" {
		image = DefaultDockerImage
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if !DockerAvailable(ctx) {
		t.Skip("docker cannot reach a daemon")
	}
	if err := exec.CommandContext(ctx, "docker", "image", "inspect", image).Run(); err != nil {
		t.Skipf("image %s is not present locally; pull it or set AFZ_TEST_DOCKER_IMAGE to a local image with bash and setsid", image)
	}
	// The pid files live in the container's /tmp, so the mount does not matter here.
	d, err := StartDocker(ctx, DockerOptions{Image: image, HostDir: t.TempDir()})
	if err != nil {
		t.Fatalf("StartDocker returned %v", err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestKillGroupOfAFinishedCommandSucceeds(t *testing.T) {
	d := startInternalDocker(t)
	if _, err := d.Exec(context.Background(), "exit 0", 0); err != nil {
		t.Fatalf("Exec returned %v", err)
	}
	start := time.Now()
	if err := d.killGroup(fmt.Sprintf("/tmp/afz-exec-%d.pid", d.execs.Load())); err != nil {
		t.Errorf("killGroup returned %v, want nil: the command had finished", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("killGroup took %v, want it to see at once that the command finished", elapsed)
	}
}

func TestKillGroupWithoutAPidFileFails(t *testing.T) {
	d := startInternalDocker(t)
	err := d.killGroup("/tmp/afz-exec-never.pid")
	if err == nil || !strings.Contains(err.Error(), "may still be running") {
		t.Errorf("killGroup returned %v, want an error saying the command may still be running", err)
	}
}
