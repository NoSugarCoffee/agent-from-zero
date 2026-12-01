"""Chapter 6: what a kill of bash alone reaches, and what a kill of its process group reaches.

Both sides are the run of TestBashAbortKillsTheProcessGroup: bash executes `sleep 30 & echo $!; wait`
and the ctx is cancelled, so os/exec calls cmd.Cancel. Left, cmd.Cancel as the README's experiment
changes it, without the minus sign: only bash dies and the test reports the sleep still alive.
Right, the line as it stands in chapters/06-harness/tools/bash.go. A dashed box with struck-out
text is a process that has been killed.

The accent marks one thing: the process group that the minus sign addresses, with bash and its
child inside and our own Go program outside. Tietou points at it.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch06/kill_the_group.py
"""
from sketch import Sheet

LEFT, RIGHT = 40, 580
BOX_W, BOX_H = 200, 34
GO_Y, BASH_Y, SLEEP_Y = 180, 284, 338

sheet = Sheet(1100, 500, title="只杀 bash，和杀掉一整组",
              subtitle="bash 执行的是 sleep 30 & echo $!; wait；ctx 一取消，os/exec 就调用 cmd.Cancel")


def process(x: float, y: float, name: str, killed: bool) -> None:
    """One process; a killed one is a dashed box with its name struck out."""
    sheet.box(x, y, BOX_W, BOX_H, kind="todo" if killed else "wash")
    sheet.code(x + 14, y + 22, name, bold=True, tone="pencil" if killed else "ink", strike=killed)


def go_program(x: float) -> None:
    sheet.box(x, GO_Y, BOX_W, BOX_H, kind="wash")
    sheet.label(x + 14, GO_Y + 22, "我们的 Go 程序", size=14.5, bold=True)


# Left: the signal goes to one process.
sheet.label(LEFT, 124, "只杀 bash", size=16, bold=True)
sheet.code(LEFT, 152, "syscall.Kill(cmd.Process.Pid, syscall.SIGKILL)")
go_program(LEFT + 20)
sheet.arrow(LEFT + 120, GO_Y + BOX_H + 4, LEFT + 120, BASH_Y - 6, tone="ink", weight=1.5)
sheet.code(LEFT + 134, GO_Y + BOX_H + 42, "SIGKILL", tone="grey")
process(LEFT + 20, BASH_Y, "bash", killed=True)
sheet.line(LEFT + 120, BASH_Y + BOX_H + 2, LEFT + 120, SLEEP_Y - 2, tone="pencil", weight=1.3)
process(LEFT + 20, SLEEP_Y, "sleep 30", killed=False)
sheet.label(LEFT + BOX_W + 34, SLEEP_Y + 22, "bash 的孩子，还活着", size=14.5, bold=True)
sheet.label(LEFT, SLEEP_Y + 72, "测试接着发现（进程号每次不一样）：", size=13.5, tone="grey")
sheet.code(LEFT, SLEEP_Y + 96, "background sleep 87467 still alive after abort")

# Right: the signal goes to the group bash founded.
sheet.label(RIGHT, 124, "杀一整组", size=16, bold=True)
sheet.code(RIGHT, 152, [("syscall.Kill(", "ink", False), ("-", "accent", True), ("cmd.Process.Pid, syscall.SIGKILL)", "ink", False)])
go_program(RIGHT + 20)
sheet.label(RIGHT + BOX_W + 34, GO_Y + 22, "不在这一组里，杀不到自己", size=13.5, tone="grey")
GROUP_Y = BASH_Y - 34
sheet.box(RIGHT + 6, GROUP_Y, 330, SLEEP_Y + BOX_H + 14 - GROUP_Y, kind="accent")
sheet.label(RIGHT + 20, GROUP_Y + 22, "进程组", size=14.5, tone="accent", bold=True)
sheet.code(RIGHT + 76, GROUP_Y + 21, "Setpgid: true")
sheet.arrow(RIGHT + 120, GO_Y + BOX_H + 4, RIGHT + 120, GROUP_Y - 6, tone="accent", weight=1.8)
sheet.code(RIGHT + 134, GO_Y + BOX_H + 24, "SIGKILL", tone="accent", bold=True)
process(RIGHT + 20, BASH_Y, "bash", killed=True)
sheet.line(RIGHT + 120, BASH_Y + BOX_H + 2, RIGHT + 120, SLEEP_Y - 2, tone="pencil", weight=1.3)
process(RIGHT + 20, SLEEP_Y, "sleep 30", killed=True)
sheet.label(RIGHT, SLEEP_Y + 72, "负号的意思：发给这个编号的整个组", size=14.5, tone="accent", bold=True)
sheet.label(RIGHT, SLEEP_Y + 96, "组的编号就是 bash 的进程号，它起的孩子都落在这一组里", size=13.5, tone="grey")

sheet.tietou(RIGHT + 352, GROUP_Y + 4, 115, pose="pointing-left")

sheet.label(30, 476, "超时走的也是这条路：runCtx 到期，cmd.Cancel 被调用，整组被杀。", size=13, tone="grey")
sheet.save("chapters/06-harness/diagram/kill-the-group.svg")
