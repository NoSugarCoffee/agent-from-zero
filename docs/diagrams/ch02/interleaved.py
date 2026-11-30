"""Chapter 2, aside 1: the two calls' chunks arrive interleaved, wire index 0, 0, 1, 0, 0, and the code,
which keeps one call open at a time, builds three calls out of them.

Left: the tool_calls part of each chunk in the edited replay/toolcall.sse, in arrival order. Right: the
three toolcall_end lines on screen, one box per call, with an arrow from each chunk to the call it went
into. The accent marks the one wrong thing: the third call, made of the two chunks that came back to
"index":0 after "index":1 (its box and the two arrows into it). Tietou points at that box.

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
# One box per call on screen: (first chunk, last chunk, note, toolcall_end line, kind).
CALLS = [
    (0, 1, "第 0 块：call_abc 只拿到半截参数就收了尾",
     'toolcall_end    index=0 id=call_abc name=read arguments={"path":', "plain"),
    (2, 2, "第 1 块：call_def，一个分片就齐了",
     'toolcall_end    index=1 id=call_def name=read arguments={"path":"go.mod"}', "plain"),
    (3, 4, "第 2 块：多出来的调用，没有编号，没有名字",
     'toolcall_end    index=2 id= name= arguments="package.json"}', "accent"),
]

ORDER, WIRE = 46, 76
TOP, STEP = 162, 66
BOX_MIN = 70
BOX_X, BOX_W = 600, 610
SIZE = 13

sheet = Sheet(1360, 580, title="两个调用的分片交错着来，拼出了三个调用",
              subtitle="旁白 1：左边是 replay/toolcall.sse 里带 tool_calls 的五个分片，按到达的顺序；右边是屏幕上的三个 toolcall_end")

sheet.label(ORDER, 116, "到达的分片", size=14, tone="grey")
sheet.label(BOX_X, 116, "拼出来的调用", size=14, tone="grey")
sheet.line(30, 128, 1330, 128, tone="pencil", weight=1.2)

for order, chunk in enumerate(CHUNKS):
    y = TOP + order * STEP
    sheet.label(ORDER, y, str(order + 1), size=14, tone="grey")
    sheet.code(WIRE, y, chunk, size=SIZE)

for first, last, note, end_line, kind in CALLS:
    middle = TOP + (first + last) * STEP / 2 - 6
    half = max(BOX_MIN, (last - first) * STEP + 36) / 2
    top, bottom = middle - half, middle + half
    sheet.box(BOX_X, top, BOX_W, bottom - top, kind=kind)
    accent = kind == "accent"
    sheet.label(BOX_X + 16, middle - 6, note, size=14, tone="accent" if accent else "ink", bold=accent)
    sheet.code(BOX_X + 16, middle + 18, end_line, size=SIZE)
    for order in range(first, last + 1):
        y = TOP + order * STEP - 4
        sheet.arrow(478, y, BOX_X - 8, middle, tone="accent" if accent else "ink", weight=2 if accent else 1.3)

sheet.tietou(1222, 336, 116, pose="pointing-left")

sheet.label(46, 506, '分片 4 的 "index" 是 0，和正在收的 1 不一样，代码就把它当成了一个新调用。', size=15, bold=True)
sheet.label(46, 540, "代码一次只开一个调用：一个调用的分片到齐了，下一个才开始。交错着来的分片，它拼不对。",
            size=13, tone="grey")
sheet.save("chapters/02-real-model/diagram/interleaved.svg")
