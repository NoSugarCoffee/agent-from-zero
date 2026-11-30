"""Chapter 3: RunToolCall's gates in the order of agent/tool.go, and the Text each one hands back.

Left, top to bottom, is each check as it reads in agent/tool.go; right, the Text the result gets
when that check stops the call, as the format string in the code, with where the reader saw it.
Every exit is a ToolResultMessage with IsError true, filled in on the first line. The accent marks
the one exit where IsError becomes false: the last lines, after every gate has passed. Tietou
points at it.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch03/run_tool_call.py
"""
from sketch import Sheet

SIZE = 12.5
GATE_X, GATE_W = 110, 410
OUT_X = 590
CENTRE = GATE_X + GATE_W / 2

sheet = Sheet(1100, 760, title="RunToolCall：一道一道关卡",
              subtitle="左边是 agent/tool.go 里的检查，按代码顺序；右边是被拦下时 Text 填的那句话")

sheet.code(GATE_X, 112, "result = ai.ToolResultMessage{ToolCallID: call.ID, ToolName: call.Name, IsError: true}",
           size=SIZE)
sheet.label(GATE_X, 134, "先填成失败；下面哪一道没过，填上 Text 就 return", size=13.5, tone="grey")


def gate(y: float, number: str, lines: list[str], height: float) -> None:
    """One check: its number on the left, its code in a box, an arrow down to the next one."""
    sheet.label(GATE_X - 16, y + 24, number, size=15, bold=True, anchor="end")
    sheet.box(GATE_X, y, GATE_W, height, kind="wash")
    for i, text in enumerate(lines):
        sheet.code(GATE_X + 12, y + 24 + i * 20, text, size=SIZE)
    sheet.arrow(CENTRE, y + height + 4, CENTRE, y + height + 26, tone="ink", weight=1.4)


def stopped(y: float, text: str, seen: str, prefix: str = "") -> None:
    """Where a check sends the call: an arrow out to the Text it gets, and where the reader saw it."""
    sheet.arrow(GATE_X + GATE_W + 6, y - 4, OUT_X - 10, y - 4, tone="ink", weight=1.4)
    x = OUT_X
    if prefix:
        sheet.label(x, y, prefix, size=13.5)
        x += 92
    sheet.code(x, y, text, size=SIZE, bold=True)
    sheet.label(x, y + 20, seen, size=13, tone="grey")


gate(160, "1", ["if ctx.Err() != nil {"], 40)
stopped(184, '"Operation aborted"', "第 4 步：先喊停，再跑两次调用")

gate(236, "2", ["tool, ok := findTool(tools, call.Name)", "if !ok {"], 56)
stopped(268, '"Tool %s not found"', "试验 2 的 call_5：Tool write not found")

gate(328, "3", ["schema.Validate(tool.Parameters, call.Arguments)", "if errors.As(err, &violation) {", "} else {"], 76)
stopped(350, '"Invalid arguments for tool %s: %s"', "call_2、call_3、call_4", prefix="参数不合格：")
stopped(404, '"Tool %s has an invalid parameter schema: %s"', "第 4 步：把 required 写成字符串", prefix="schema 坏了：")

gate(440, "4", ["defer func() {", "    if r := recover(); r != nil {"], 56)
stopped(472, '"Tool %s panicked: %v"', "试验 3 的 boom；执行时崩了才用上")

gate(532, "5", ["text, err := tool.Execute(ctx, call.Arguments)", "if err != nil {"], 56)
stopped(564, "err.Error()", "call_6：no such file or directory")

sheet.box(GATE_X, 624, GATE_W, 56, kind="accent")
sheet.code(GATE_X + 12, 648, "result.Text = text", size=SIZE, bold=True)
sheet.code(GATE_X + 12, 668, "result.IsError = false", size=SIZE, bold=True)
sheet.label(GATE_X - 16, 648, "过", size=15, bold=True, anchor="end", tone="accent")
sheet.label(OUT_X, 656, "只有这里 IsError 变成 false", size=15, bold=True, tone="accent")
sheet.arrow(OUT_X - 10, 651, GATE_X + GATE_W + 8, 651, tone="accent", weight=1.6)

sheet.tietou(900, 588, 112, pose="pointing-left")

sheet.label(30, 730, "第一个 %s 填的是工具名 call.Name；不论从哪里出去，交回的都是一条 ToolResultMessage，不是 Go 的 error。",
            size=13, tone="grey")
sheet.save("chapters/03-tools/diagram/run-tool-call.svg")
