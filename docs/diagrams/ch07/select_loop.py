"""Chapter 7: the six channels RunInteractive's main loop waits on, and who sends into each.

Left, the sender of each channel as chapters/07-modes/modes/interactive.go and demo/main.go set it up.
Middle, the six cases of the select in RunInteractive, copied from the source. Right, the terminal,
which only the loop writes to.

The accent marks one thing: the loop itself, the only place that reads and writes running and the only
writer of Out. Tietou points at it.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch07/select_loop.py
"""
from sketch import Sheet

SENDER_X, SENDER_W = 30, 400
LOOP_X, LOOP_W = 510, 330
OUT_X = 950
TOP, STEP = 150, 54

SENDERS = [
    ("读输入的 goroutine", "go readLines(opts.In, lines, inputEnded, stopReading)", "case line := <-lines:"),
    ("同一个 goroutine，输入结束时", "ended <- err", "case err := <-inputEnded:"),
    ("Ctrl+C", "signal.Notify(interrupts, os.Interrupt)", "case <-opts.Interrupt:"),
    ("调用方取消 ctx", "ctx.Done()", "case <-cancelled:"),
    ("监听器", "case events <- e:", "case e := <-events:"),
    ("跑运行的 goroutine", "runDone <- run(ctx)", "case err := <-runDone:"),
]

sheet = Sheet(1190, 560, title="主循环的 select 等着六路",
              subtitle="左边的 goroutine 只往 channel 里送一个值；判断「是不是正在运行」和往屏幕上写字，都只在中间这个循环里")

loop_top = TOP - 44
loop_bottom = TOP + STEP * (len(SENDERS) - 1) + 30
sheet.box(LOOP_X, loop_top, LOOP_W, loop_bottom - loop_top + 40, kind="accent")
sheet.code(LOOP_X + 16, loop_top + 24, "for {", bold=True)
sheet.code(LOOP_X + 32, loop_top + 42, "select {", bold=True)

for i, (who, how, case) in enumerate(SENDERS):
    y = TOP + i * STEP + 12
    sheet.box(SENDER_X, y - 24, SENDER_W, 44, kind="wash")
    sheet.label(SENDER_X + 12, y - 6, who, size=14.5, bold=True)
    sheet.code(SENDER_X + 12, y + 12, how, size=11.5)
    sheet.arrow(SENDER_X + SENDER_W + 8, y, LOOP_X + 40, y, tone="pencil", weight=1.4)
    sheet.code(LOOP_X + 48, y + 4, case)

sheet.code(LOOP_X + 32, loop_bottom + 6, "}", bold=True)
sheet.code(LOOP_X + 16, loop_bottom + 24, "}", bold=True)

# The only writer of the terminal.
out_y = TOP + STEP * 2 + 20
sheet.arrow(LOOP_X + LOOP_W + 8, out_y + 20, OUT_X - 8, out_y + 20, tone="accent", weight=1.8)
sheet.code(LOOP_X + LOOP_W + 18, out_y + 10, "out.event(e)", size=12, tone="accent", bold=True)
sheet.box(OUT_X, out_y, 190, 44, kind="wash")
sheet.label(OUT_X + 14, out_y + 28, "屏幕（opts.Out）", size=15, bold=True)

sheet.tietou(LOOP_X + LOOP_W + 24, out_y + 64, 112, pose="pointing-left")

sheet.label(LOOP_X, loop_bottom + 74, [("running", "accent", True), (" 只有这个循环读写，所以不用锁", "accent", True)], size=14.5)
sheet.label(LOOP_X, loop_bottom + 98, "events 没有缓冲：监听器要等循环把事件接走才返回", size=13.5, tone="grey")
sheet.save("chapters/07-modes/diagram/select-loop.svg")
