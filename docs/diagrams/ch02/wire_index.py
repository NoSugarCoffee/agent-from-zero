"""Chapter 2, experiment 1: the wire "index" in the file counts tool calls; the index on screen counts
blocks of the answer. A line of text in front shifts every tool call down one block.

Left: the part of each data: line in the edited replay/toolcall.sse that carries the delta. Right: the
line it produces on screen. Each group on the left is joined to its group on the right by an arrow.
The last group is the finish_reason line: only then do both calls end, in block order.
The accent marks the one mismatch to see: call_abc's "index":0 in the file becoming index=1 on screen
(the two numbers and the arrow between them). Tietou stands under that arrow and points at the red index=1 rows.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch02/wire_index.py
"""
from sketch import Sheet

WIRE, SCREEN = 42, 720
TOP, STEP = 150, 32
# Room between the two calls for Tietou, under the arrow she points at.
GAP, GAP_FROM = 130, 5
SIZE = 13

# (wire fragment as parts, screen line as parts); None where a row has nothing on that side.
INK, RED = "ink", "accent"
ROWS = [
    ([('"delta":{"content":"我来读两个文件。"}', INK, False)],
     [("text_delta      ", INK, False), ("index=0", INK, True), (' delta="我来读两个文件。"', INK, False)]),
    ([("{", INK, False), ('"index":0', RED, True), (',"id":"call_abc"', INK, False)],
     [("toolcall_start  ", INK, False), ("index=1", RED, True)]),
    ([("{", INK, False), ('"index":0', RED, True), (',"function":{"arguments":"{\\"path\\":"}}', INK, False)],
     [("toolcall_delta  ", INK, False), ("index=1", RED, True), (' delta="{\\"path\\":"', INK, False)]),
    ([("{", INK, False), ('"index":0', RED, True), (',"function":{"arguments":"\\"package"}}', INK, False)],
     [("toolcall_delta  ", INK, False), ("index=1", RED, True), (' delta="\\"package"', INK, False)]),
    ([("{", INK, False), ('"index":0', RED, True), (',"function":{"arguments":".json\\"}"}}', INK, False)],
     [("toolcall_delta  ", INK, False), ("index=1", RED, True), (' delta=".json\\"}"', INK, False)]),
    ([("{", INK, False), ('"index":1', INK, True), (',"id":"call_def"', INK, False)],
     [("toolcall_start  ", INK, False), ("index=2", INK, True)]),
    (None,
     [("toolcall_delta  ", INK, False), ("index=2", INK, True), (' delta="{\\"path\\":\\"go.mod\\"}"', INK, False)]),
    ([('"delta":{},"finish_reason":"tool_calls"', INK, False)],
     [("toolcall_end    ", INK, False), ("index=1", RED, True), (' id=call_abc name=read arguments={"path":"package.json"}', INK, False)]),
    (None,
     [("toolcall_end    ", INK, False), ("index=2", INK, True), (' id=call_def name=read arguments={"path":"go.mod"}', INK, False)]),
]

sheet = Sheet(1380, 680, title="同一个调用，文件里是 0，屏幕上是 1",
              subtitle='试验 1：左边是 replay/toolcall.sse 每个 data: 行里带 delta 的那一段，右边是它在屏幕上打出的行（start 和 done 没画）')

sheet.label(WIRE, 112, '文件里的 "index"：第几个工具调用', size=14, tone="grey")
sheet.label(SCREEN, 112, "屏幕上的 index：回答里的第几块", size=14, tone="grey")
sheet.line(30, 124, 1350, 124, tone="pencil", weight=1.2)



def row_y(row: int) -> float:
    """Baseline of a row; rows of the second call sit below the gap."""
    return TOP + row * STEP + (GAP if row >= GAP_FROM else 0)


for row, (wire, screen) in enumerate(ROWS):
    y = row_y(row)
    if wire:
        sheet.code(WIRE, y, wire, size=SIZE)
    sheet.code(SCREEN, y, screen, size=SIZE)

# One bracket per group on each side, and an arrow from group to group.
GROUPS = [(0, 0, 0, 0, "文字 → 第 0 块", "ink"),
          (1, 4, 1, 4, "调用 0 → 第 1 块", "accent"),
          (5, 5, 5, 6, "调用 1 → 第 2 块", "ink"),
          (7, 7, 7, 8, "说完了 → 两块一起收尾", "ink")]
WIRE_EDGE, SCREEN_EDGE = 474, 702
for wire_first, wire_last, screen_first, screen_last, note, tone in GROUPS:
    wy1, wy2 = row_y(wire_first) - 16, row_y(wire_last) + 6
    sy1, sy2 = row_y(screen_first) - 16, row_y(screen_last) + 6
    sheet.bracket(WIRE_EDGE, wy1, wy2, depth=8, tone="pencil")
    sheet.bracket(SCREEN_EDGE, sy1, sy2, depth=-8, tone="pencil")
    wy, sy = (wy1 + wy2) / 2, (sy1 + sy2) / 2
    sheet.arrow(WIRE_EDGE + 6, wy, SCREEN_EDGE - 6, sy, tone="accent" if tone == "accent" else "ink",
                weight=2.2 if tone == "accent" else 1.4)
    sheet.label((WIRE_EDGE + SCREEN_EDGE) / 2, min(wy, sy) - 8, note, size=13.5, tone=tone,
                bold=tone == "accent", anchor="middle")

sheet.tietou(540, 262, 116, pose="pointing-right")
sheet.label(42, 612, "前面多了一块文字，第 0 个工具调用就排到了第 1 块。", size=15, bold=True)
sheet.label(42, 644, '翻译的一方要把文件里的 "index" 换算成屏幕上的 index；没有 tool_calls 的文字分片，自己占一块。',
            size=13, tone="grey")
sheet.save("chapters/02-real-model/diagram/wire-index.svg")
