"""Chapter 10: what the three operations of ExecutionEnv become in env.Local and in env.Docker.

One row per method of chapters/10-sandbox/env/env.go that does work, ReadFile, WriteFile and Exec.
Left, the line in env/local.go that does it; right, the arguments env/docker.go hands to docker,
copied from the source. Docker's WriteFile script and Exec groupScript are named, not spelled out.

The accent marks one thing: where a path outside the working directory is stopped. In Local that is
l.resolve, called by the two file methods and by nothing on the Exec row; in Docker it is the
container itself, which holds all three rows and has only /workspace mounted. Tietou points at the
note under Local's Exec row, the row with no resolve.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch10/three_operations.py
"""
from sketch import Sheet

NAME_X, LOCAL_X, DOCKER_X = 40, 190, 700
LOCAL_W, DOCKER_W = 460, 650
HEAD_Y = 124
ROWS = {"ReadFile": 210, "WriteFile": 310, "Exec": 410}
ROW_H = 72

sheet = Sheet(1400, 600, title="三种操作，在两个环境里各变成什么",
              subtitle="左边是 env/local.go 里干活的那一行，右边是 env/docker.go 交给 docker 的参数；红色是越界的路径在哪里被挡下")

sheet.label(LOCAL_X, HEAD_Y, "env.Local：直接在本机", size=15, bold=True)
sheet.label(DOCKER_X, HEAD_Y, "env.Docker：每个操作都是一次 docker exec", size=15, bold=True)
sheet.code(DOCKER_X, HEAD_Y + 26, 'args = append(args, "-v", hostDir+":"+dockerWorkdir, ...', size=12, tone="grey")

for name, y in ROWS.items():
    sheet.code(NAME_X, y + 6, name, size=14, bold=True)

# Local: the two file methods go through resolve; Exec does not.
for name, call in (("ReadFile", "return os.ReadFile(real)"), ("WriteFile", "return os.WriteFile(real, data, 0o644)")):
    y = ROWS[name]
    sheet.box(LOCAL_X, y - 24, LOCAL_W, ROW_H - 8, kind="wash")
    sheet.code(LOCAL_X + 14, y, [("real, err := ", "ink", False), ("l.resolve(path)", "accent", True)])
    sheet.code(LOCAL_X + 14, y + 24, call)

y = ROWS["Exec"]
sheet.box(LOCAL_X, y - 24, LOCAL_W, ROW_H - 8, kind="wash")
sheet.code(LOCAL_X + 14, y, 'exec.CommandContext(runCtx, "bash", "-c", command)')
sheet.code(LOCAL_X + 14, y + 24, "cmd.Dir = l.cwd")
sheet.label(LOCAL_X + 14, y + 66, "这一行前面没有 resolve：命令里写什么路径都行", size=14, tone="accent", bold=True)

# Docker: one container frame holds all three rows.
frame_top = ROWS["ReadFile"] - 40
frame_bottom = ROWS["Exec"] + ROW_H - 16
sheet.box(DOCKER_X - 14, frame_top, DOCKER_W + 28, frame_bottom - frame_top, kind="accent")
sheet.label(DOCKER_X + DOCKER_W + 6, frame_top - 8, "容器里只有 /workspace", size=14, tone="accent", bold=True, anchor="end")

DOCKER_LINES = {
    "ReadFile": ['"exec", "-w", dockerWorkdir, d.id, "cat", "--", path'],
    "WriteFile": ['"exec", "-i", "-w", dockerWorkdir, d.id, "sh", "-c", script, "sh", path'],
    "Exec": ['"exec", "-w", dockerWorkdir, d.id,',
             '"setsid", "-w", "bash", "-c", groupScript, "bash", command, pidFile'],
}
for name, lines in DOCKER_LINES.items():
    y = ROWS[name]
    sheet.box(DOCKER_X, y - 24, DOCKER_W, ROW_H - 8, kind="wash")
    for i, text in enumerate(lines):
        sheet.code(DOCKER_X + 14, y + i * 24, text, size=12.5)

sheet.tietou(LOCAL_X + 400, ROWS["Exec"] + 54, 92, pose="pointing-left")
sheet.label(30, 584, "Local 的文件方法自己检查路径；Docker 不检查，cat ../secret.txt 照常执行，只是容器里没有那个文件。", size=13, tone="grey")
sheet.save("chapters/10-sandbox/diagram/three-operations.svg")
