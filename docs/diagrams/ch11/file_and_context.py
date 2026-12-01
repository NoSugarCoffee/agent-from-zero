"""Chapter 11: the lines of the session file after Compact, and the context BuildContext builds from them.

Left, the session file as it stands after the second part of chapters/11-compaction/demo, one line per
row: the header, the ten message entries, each copied from its start up to its parentId and its role,
and the compaction entry 11, copied up to its parentId and its firstKeptEntryId. Right, the three
messages the model receives after the compaction, as the demo prints them, each with the entry it
comes from; messages 2 and 3 sit on the rows of entries 9 and 10.

The accent marks one thing: what the compaction entry tells BuildContext (harness/session_manager.go).
Its firstKeptEntryId "9" and the arrow from entry 11 to entry 9 are red, and so is the source of the
first message, entry 11's summary. Entries 1 to 8 are grey: they went into the summary and stay in the
file. Tietou points at the compaction entry.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch11/file_and_context.py
"""
from sketch import Sheet

CODE_X = 96
SOURCE_X = 700
CONTEXT_X = 756
TOP, ROW = 140, 36
KEPT = {"9", "10"}

# (id, parentId as written in the file, role)
ENTRIES = [
    ("1", "null", "user"),
    ("2", '"1"', "assistant"),
    ("3", '"2"', "toolResult"),
    ("4", '"3"', "assistant"),
    ("5", '"4"', "user"),
    ("6", '"5"', "assistant"),
    ("7", '"6"', "toolResult"),
    ("8", '"7"', "assistant"),
    ("9", '"8"', "user"),
    ("10", '"9"', "assistant"),
]

# (row, source entry, line as the demo prints it after "压缩后模型收到的消息：")
CONTEXT = [
    (8, "记录 11", "1 user: The conversation history before this point was compacted into the following summary:"),
    (9, "记录 9", "2 user: 两个文件合起来说了什么？"),
    (10, "记录 10", "3 assistant: 两件事都和登录有关：周一改页面，周二给接口限流。"),
]

sheet = Sheet(1490, 670, title="压缩后的会话文件，和 BuildContext 从它拼出的对话",
              subtitle="左边是 demo 第二段压缩后的会话文件，每行只抄了开头；右边是压缩后模型收到的三条消息，每条前面写着它来自哪条记录")


def row_y(row: int) -> float:
    """The baseline of a row; row 0 is the header, row n the line of entry n."""
    return TOP + row * ROW


sheet.label(CODE_X, TOP - 34, "会话文件", size=14, tone="grey")
sheet.label(SOURCE_X, row_y(8) - 34, "来自", size=14, tone="grey")
sheet.label(CONTEXT_X, row_y(8) - 34, "BuildContext 拼出的对话", size=14, tone="grey")
sheet.code(CODE_X, TOP, '{"type":"session","version":1}', size=12.5, tone="grey")

for entry_id, parent, role in ENTRIES:
    y = row_y(int(entry_id))
    tone = "ink" if entry_id in KEPT else "grey"
    sheet.code(CODE_X, y, [
        ('{"type":"message","id":', tone, False),
        (f'"{entry_id}"', tone, entry_id in KEPT),
        (f',"parentId":{parent},', tone, False),
    ], size=12.5)
    sheet.label(CODE_X + 340, y, "…", size=13, tone="grey")
    sheet.code(CODE_X + 360, y, f'"role":"{role}"', size=12.5, tone=tone)

compaction_y = row_y(11)
sheet.code(CODE_X, compaction_y, [
    ('{"type":"compaction","id":', "ink", False),
    ('"11"', "ink", True),
    (',"parentId":"10",', "ink", False),
], size=12.5)
sheet.label(CODE_X + 362, compaction_y, "…", size=13, tone="grey")
sheet.code(CODE_X + 382, compaction_y, [('"firstKeptEntryId":', "ink", False), ('"9"', "accent", True)], size=12.5)

# firstKeptEntryId as an elbow on the left margin: out of row 11, into row 9.
x, depth = CODE_X - 10, 34
y1, y2 = compaction_y - 4, row_y(9) - 4
sheet.line(x, y1, x - depth, y1, tone="accent", weight=1.8)
sheet.line(x - depth, y1, x - depth, y2, tone="accent", weight=1.8)
sheet.arrow(x - depth, y2, x, y2, tone="accent", weight=1.8)

# Entries 1 to 8: summarized, still in the file.
sheet.bracket(CODE_X + 530, row_y(1) - 12, row_y(8) + 4, depth=12, tone="pencil")
sheet.label(CODE_X + 548, row_y(4) + 4, "1 到 8 写进了摘要", size=14, tone="grey")
sheet.label(CODE_X + 548, row_y(5) + 4, "记录都还在文件里", size=14, tone="grey")

for row, source, line in CONTEXT:
    y = row_y(row)
    first = row == 8
    sheet.label(SOURCE_X, y, source, size=12.5, tone="accent" if first else "grey", bold=first)
    sheet.code(CONTEXT_X, y, line, size=12.5)

sheet.tietou(960, compaction_y - 14, 120, pose="pointing-left")

bottom = compaction_y + 52
sheet.label(CODE_X, bottom, "BuildContext 沿路径走到压缩记录 11：先放它的 summary，再从记录 9 起原样接上", size=14.5, tone="accent", bold=True)
sheet.label(CODE_X, bottom + 26, "文件里有 11 条记录，模型收到的是三条", size=14)
sheet.save("chapters/11-compaction/diagram/file-and-context.svg")
