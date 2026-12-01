"""Chapter 9: the stations a request and a tool call pass in the loop, and where the four hooks sit.

Top row, requestMessages in chapters/09-extensions/agent/loop.go: the conversation is cloned, then
TransformContext and ConvertToLLM run, and the result is what the model is sent. Middle row, the
preflight loop of executeToolCalls: prepareToolCall (agent/tool.go) checks ctx, finds the tool and
validates the arguments, then BeforeToolCall is asked and ctx is checked again; under each station is
the error result a call gets when it stops there (the one under BeforeToolCall is the demo's output).
Bottom row, runPreparedCall, one goroutine per call that passed: ctx, executeToolCall, AfterToolCall,
then ToolCallID and ToolName are put back.

The accent marks one thing: the four hooks. Tietou stands where the top row's messages go out and points
back along the arrow at ConvertToLLM.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch09/hook_stations.py
"""
from sketch import Sheet

LEFT = 40
BOX_H = 44
GAP = 40

sheet = Sheet(1100, 650, title="四个钩子在循环里的位置",
              subtitle="每次请求模型之前过上面一行；一条助手消息里的工具调用，先一个一个过中间一行，过了的再一起过下面一行")


def station_row(y, stations, tail):
    """Draw boxes left to right joined by arrows that start tail after a box; return each box's (x, width)."""
    placed = []
    x = LEFT
    for i, (text, width, kind) in enumerate(stations):
        if i:
            sheet.arrow(x - GAP + tail, y + BOX_H / 2, x - 6, y + BOX_H / 2, tone="pencil", weight=1.4)
        sheet.box(x, y, width, BOX_H, kind=kind)
        sheet.code(x + width / 2, y + 27, text, anchor="middle", bold=kind == "accent",
                   tone="accent" if kind == "accent" else "ink")
        placed.append((x, width))
        x += width + GAP
    return placed


# Each model request.
top = 128
sheet.label(LEFT, top - 18, "每次请求模型之前（requestMessages）", size=15, bold=True)
row = station_row(top, [
    ("conversation", 140, "wash"),
    ("slices.Clone", 140, "plain"),
    ("TransformContext", 170, "accent"),
    ("ConvertToLLM", 150, "accent"),
], tail=6)
end_x = row[-1][0] + row[-1][1]
sheet.arrow(end_x + 6, top + BOX_H / 2, end_x + 80, top + BOX_H / 2, tone="pencil", weight=1.4)
sheet.label(end_x + 12, top + 12, "发给模型", size=13.5)
sheet.tietou(end_x + 86, top - 40, 120, pose="pointing-left")
sheet.label(row[1][0], top + BOX_H + 24, "钩子拿到拷贝，对话本身不变", size=13, tone="grey")
sheet.label(row[3][0], top + BOX_H + 24, "nil 时用", size=13, tone="grey")
sheet.code(row[3][0] + 50, top + BOX_H + 24, "keepModelMessages", size=12, tone="grey")

# Preflight, one call after another.
mid = 290
sheet.label(LEFT, mid - 40, "预检：普通的 for 循环，一个调用问完才问下一个", size=15, bold=True)
row = station_row(mid, [
    ("ctx.Err()", 110, "plain"),
    ("findTool", 110, "plain"),
    ("schema.Validate", 160, "plain"),
    ("BeforeToolCall", 160, "accent"),
    ("ctx.Err()", 110, "plain"),
], tail=6)
first, third = row[0], row[2]
sheet.line(first[0], mid - 12, third[0] + third[1], mid - 12, tone="grey", weight=1.2)
sheet.code(first[0] + (third[0] + third[1] - first[0]) / 2, mid - 18, "prepareToolCall", anchor="middle",
           size=12, tone="grey")

FAILURES = [
    "Operation aborted",
    "Tool %s not found",
    "Invalid arguments for tool %s: %s",
    'Path ".env" is protected',
    "Operation aborted",
]
for i, ((x, width), text) in enumerate(zip(row, FAILURES)):
    centre = x + width / 2
    text_y = mid + BOX_H + (30 if i % 2 == 0 else 54)
    sheet.line(centre, mid + BOX_H + 4, centre, text_y - 14, tone="pencil", weight=1.2)
    sheet.code(centre, text_y, text, anchor="middle", size=11.5, tone="grey")
sheet.label(LEFT, mid + BOX_H + 88, "停在哪一站，就拿那一站的出错结果，当场发 tool_execution_end，工具不执行", size=13.5)

# Execution, one goroutine per call that passed.
low = 505
sheet.label(LEFT, low - 22, "执行：每个通过预检的调用一个 goroutine，同时跑（runPreparedCall）", size=15, bold=True)
stations = [
    ("ctx.Err()", 110, "plain"),
    ("executeToolCall", 170, "plain"),
    ("AfterToolCall", 160, "accent"),
    ("ToolCallID, ToolName", 210, "plain"),
]
# Two dashed copies behind the row stand for the other calls running at the same time.
x = LEFT
for _, width, _ in stations:
    for shift in (12, 6):
        sheet.box(x + shift, low - shift, width, BOX_H, kind="todo")
    x += width + GAP
row = station_row(low, stations, tail=18)
end_x = row[-1][0] + row[-1][1]
sheet.arrow(end_x + 18, low + BOX_H / 2, end_x + GAP + 20, low + BOX_H / 2, tone="pencil", weight=1.4)
sheet.code(end_x + GAP + 30, low + 27, "tool_execution_end", size=12.5)
sheet.label(row[2][0], low + BOX_H + 26, "可以整个换掉结果", size=13, tone="grey")
sheet.code(row[3][0], low + BOX_H + 26, "replaced.ToolCallID, replaced.ToolName = call.ID, call.Name", size=11.5,
           tone="grey")
sheet.save("chapters/09-extensions/diagram/hook-stations.svg")
