"""Chapter 2, aside 1: the two calls' chunks arrive interleaved, wire index 0, 0, 1, 0, 0, and the code,
which keeps every call by its index until finish_reason, still builds two complete calls.

Left: the tool_calls part of each chunk in the edited replay/toolcall.sse, in arrival order. Right: the
two toolcall_end lines on screen, one box per call, with an arrow from each chunk to the call it went
into. The accent marks the one thing to see: the two chunks that come back to "index":0 after
"index":1 still go into call_abc (its box and the two arrows into it from below). Tietou points at that box.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch02/interleaved.py
"""
from sketch import Sheet

INK = "ink"
CHUNKS = [
    [("{", INK, False), ('"index":0', INK, True), (',"id":"call_abc"', INK, False)],
    [("{", INK, False), ('"index":0', INK, True), (',"function":{"arguments":"{\\"path\\":"}}', INK, False)],
    [("{", INK, False), ('"index":1', INK, True), (',"id":"call_def"', INK, False)],
    [("{", INK, False), ('"index":0', INK, True), (',"function":{"arguments":"\\"package"}}', INK, False)],
    [("{", INK, False), ('"index":0', INK, True), (',"function":{"arguments":".json\\"}"}}', INK, False)],
]
# One box per call on screen: (row its box is centred on, chunks that went into it, note, toolcall_end line, kind).
CALLS = [
    (0.5, (0, 1, 3, 4), "第 0 块：call_abc，四个分片按 index 接回来",
     'toolcall_end    index=0 id=call_abc name=read arguments={"path":"package.json"}', "accent"),
    (3.5, (2,), "第 1 块：call_def，一个分片就齐了",
     'toolcall_end    index=1 id=call_def name=read arguments={"path":"go.mod"}', "plain"),
]

ORDER, WIRE = 46, 76
TOP, STEP = 162, 66
BOX_X, BOX_W, BOX_H = 600, 690, 92
SIZE = 13

sheet = Sheet(1460, 580, title="两个调用的分片交错着来，照样拼成两个调用",
              subtitle="旁白 1：左边是 replay/toolcall.sse 里带 tool_calls 的五个分片，按到达的顺序；右边是屏幕上的两个 toolcall_end")

sheet.label(ORDER, 116, "到达的分片", size=14, tone="grey")
sheet.label(BOX_X, 116, "拼出来的调用", size=14, tone="grey")
sheet.line(30, 128, 1430, 128, tone="pencil", weight=1.2)

for order, chunk in enumerate(CHUNKS):
    y = TOP + order * STEP
    sheet.label(ORDER, y, str(order + 1), size=14, tone="grey")
    sheet.code(WIRE, y, chunk, size=SIZE)

for row, chunks, note, end_line, kind in CALLS:
    middle = TOP + row * STEP - 6
    sheet.box(BOX_X, middle - BOX_H / 2, BOX_W, BOX_H, kind=kind)
    accent = kind == "accent"
    sheet.label(BOX_X + 16, middle - 6, note, size=14, tone="accent" if accent else "ink", bold=accent)
    sheet.code(BOX_X + 16, middle + 18, end_line, size=SIZE)
    for order in chunks:
        y = TOP + order * STEP - 4
        # Only the chunks that come back to "index":0 after "index":1 carry the accent.
        late = accent and order > 2
        sheet.arrow(478, y, BOX_X - 8, middle, tone="accent" if late else "ink", weight=2 if late else 1.3)

sheet.tietou(1312, 150, 116, pose="pointing-left")

sheet.label(46, 506, '分片 4、5 的 "index" 是 0，calls 表里查到第 0 块，就接回 call_abc。', size=15, bold=True)
sheet.label(46, 540, "每个调用一直开着，等 finish_reason 到了，两个调用才按块的顺序收尾。",
            size=13, tone="grey")
sheet.save("chapters/02-real-model/diagram/interleaved.svg")
