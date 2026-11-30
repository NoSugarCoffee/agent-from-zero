"""Chapter 1: each line on screen carries the answer built so far (its Partial), one piece longer.

The accent marks the part of the answer that arrived with this line, the same way half-json
marks the newly arrived piece: what is already there is ink, a finished block turns grey.
Tietou points at the first new piece and says what the accent means.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch01/growing.py
"""
from sketch import Sheet, text_width

# One row per event of `go run ./demo`: event name, rest of the line, then the Partial it carries
# as (text block so far, text block new piece, tool arguments so far, tool arguments new piece).
TEXT = "你好，我来读一下文件。"
ROWS = [
    ("start", "", None),
    ("text_delta", 'index=0 delta="你好，我"', ("", "你好，我", None, None)),
    ("text_delta", 'index=0 delta="来读一下"', ("你好，我", "来读一下", None, None)),
    ("text_delta", 'index=0 delta="文件。"', ("你好，我来读一下", "文件。", None, None)),
    ("toolcall_start", "index=1", (TEXT, "", "", "")),
    ("toolcall_delta", 'index=1 delta="{\\"pa"', (TEXT, "", "", '{"pa')),
    ("toolcall_delta", 'index=1 delta="th\\":"', (TEXT, "", '{"pa', 'th":')),
    ("toolcall_delta", 'index=1 delta="\\"not"', (TEXT, "", '{"path":', '"not')),
    ("toolcall_delta", 'index=1 delta="es.t"', (TEXT, "", '{"path":"not', "es.t")),
    ("toolcall_delta", 'index=1 delta="xt\\"}"', (TEXT, "", '{"path":"notes.t', 'xt"}')),
    ("toolcall_end", "index=1 id=call_1 name=read …", (TEXT, "", '{"path":"notes.txt"}', "")),
    ("done", "", None),
]
TOP, STEP = 136, 34
SIZE = 13
PARTIAL, TOOL = 470, 690

sheet = Sheet(1040, 600, title="每到一行，程序手里的回答长一点",
              subtitle="左边是屏幕上的一行；右边是这一行的事件随身带着的 Partial，红色是这一行新到的部分")

sheet.label(42, 104, "屏幕上的一行", size=14, tone="grey")
sheet.label(PARTIAL, 104, "Partial：到这一刻为止的回答", size=14, tone="grey")
sheet.line(30, 116, 1010, 116, tone="pencil", weight=1.2)


def grown(x: float, y: float, tag: str, old: str, new: str, old_tone: str) -> None:
    """Write tag, the part already there and the part new on this line, underlining the new part."""
    sheet.code(x, y, [(tag, "grey", False), (old, old_tone, False), (new, "accent", True)], size=SIZE)
    if new:
        left = x + text_width(tag + old, SIZE, mono=True)
        sheet.line(left, y + 5, left + text_width(new, SIZE, mono=True), y + 5, tone="accent", weight=1.6)


for row, (name, rest, partial) in enumerate(ROWS):
    y = TOP + row * STEP
    sheet.code(42, y, name, bold=True)
    if rest:
        sheet.code(176, y, rest)
    sheet.arrow(414, y - 4, 450, y - 4, tone="pencil", weight=1.3)
    if partial is None:
        continue
    text_old, text_new, args_old, args_new = partial
    tool_started = args_old is not None
    grown(PARTIAL, y, "[0] ", text_old, text_new, "grey" if tool_started else "ink")
    if tool_started:
        grown(TOOL, y, "[1] ", "read  " + args_old, args_new, "ink")

y_start = TOP
sheet.label(PARTIAL, y_start, "（还是空的）", size=14, tone="grey")
y_tool_start = TOP + 4 * STEP
sheet.label(TOOL + text_width("[1] read  ", SIZE, mono=True) + 4, y_tool_start, "参数还是空的", size=13.5, tone="grey")
y_end = TOP + 10 * STEP
sheet.label(TOOL + text_width('[1] read  {"path":"notes.txt"}', SIZE, mono=True) + 12, y_end, "参数完整", size=14, bold=True)
y_done = TOP + 11 * STEP
sheet.label(PARTIAL, y_done, "回答完整了，结束原因 toolUse，用量 输入 7 输出 8", size=14, bold=True)

sheet.tietou(872, 128, 112, pose="pointing-left")
sheet.label(700, 176, "红色的，是这一行新到的", size=14.5)
sheet.arrow(694, 171, 664, 171, tone="accent", weight=1.6)

sheet.label(30, 570, "[0] 是第 0 块（那句话），[1] 是第 1 块（工具调用）。右边每一行都是一条完整的 AssistantMessage，只是还没写完。",
            size=13, tone="grey")
sheet.save("chapters/01-messages/diagram/growing.svg")
