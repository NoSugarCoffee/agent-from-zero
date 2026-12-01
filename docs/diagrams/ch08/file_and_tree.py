"""Chapter 8: the lines of the session file and the tree they make.

Left, the session file as it stands after the three parts of chapters/08-sessions/demo, one line per
row: the header, then the eight entries, each copied from its start up to its parentId and its role.
An arrow runs from every entry to the entry its parentId names. Right, on the same rows, the tree the
demo prints with RenderTree (harness/session_manager.go); the tree lists the entries in file order, so
each entry sits on the row of its own line.

The accent marks one thing: the walk from the leaf to the root, 8, 7, 4, 3, 2, 1. Those parentId arrows
are red on the left and those rows carry a red dot on the right; entries 5 and 6 are off the walk and
stay grey. Tietou points at the leaf mark.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch08/file_and_tree.py
"""
from sketch import Sheet

CODE_X = 110
TREE_X = 690
TOP, ROW = 136, 38
WALK = {"1", "2", "3", "4", "7", "8"}

# (id, parentId as written in the file, role, tree line as RenderTree prints it)
ENTRIES = [
    ("1", "null", "user", "1 user: hello.sh 是做什么的？"),
    ("2", '"1"', "assistant", "2 assistant: [read]"),
    ("3", '"2"', "toolResult", "3 toolResult: echo hello"),
    ("4", '"3"', "assistant", "4 assistant: hello.sh 只有一行：echo hello，运行它会打…"),
    ("5", '"4"', "user", "├─ 5 user: 怎么运行它？"),
    ("6", '"5"', "assistant", "│  6 assistant: 在终端里输入 sh hello.sh。"),
    ("7", '"4"', "user", "└─ 7 user: 能让它打印「你好」吗？"),
    ("8", '"7"', "assistant", "   8 assistant: 可以，把 echo hello 改成 echo 你好。 ←"),
]

sheet = Sheet(1260, 640, title="会话文件的每一行，和它画成的树",
              subtitle="左边是 demo 跑完三段后的会话文件，每行只抄了开头和 role，箭头从一条记录指向它的 parentId；右边是 demo 打印的树，和文件逐行对齐")

sheet.label(CODE_X, TOP - 34, "会话文件", size=14, tone="grey")
sheet.label(TREE_X, TOP - 34, "RenderTree 画出的树", size=14, tone="grey")
sheet.code(CODE_X, TOP, '{"type":"session","version":1}', size=12.5, tone="grey")


def row_y(entry_id: str) -> float:
    """The baseline of an entry's row; the header takes the row above entry 1."""
    return TOP + int(entry_id) * ROW


for entry_id, parent, role, tree_line in ENTRIES:
    y = row_y(entry_id)
    on_walk = entry_id in WALK
    tone = "ink" if on_walk else "grey"
    sheet.code(CODE_X, y, [
        ('{"type":"message","id":', tone, False),
        (f'"{entry_id}"', tone, True),
        (',"parentId":', tone, False),
        (parent, "accent" if on_walk and parent != "null" else tone, True),
        (",", tone, False),
    ], size=12.5)
    sheet.label(CODE_X + 330, y, "…", size=13, tone="grey")
    sheet.code(CODE_X + 350, y, f'"role":"{role}"', size=12.5, tone=tone)
    sheet.code(TREE_X, y, tree_line, size=13, tone=tone)
    if on_walk:
        sheet.mark(TREE_X - 18, y - 4, "dot")


def parent_arrow(child: str, parent: str, depth: float, end_offset: float) -> None:
    """An elbow on the left margin from the top of the child's row to the parent's row."""
    tone, weight = ("accent", 1.8) if child in WALK else ("pencil", 1.4)
    x = CODE_X - 10
    # Out of a row near its top, into a row near its bottom, so the elbows of neighbouring rows never touch.
    y1, y2 = row_y(child) - 14, row_y(parent) + end_offset
    sheet.line(x, y1, x - depth, y1, tone=tone, weight=weight)
    sheet.line(x - depth, y1, x - depth, y2, tone=tone, weight=weight)
    sheet.arrow(x - depth, y2, x, y2, tone=tone, weight=weight)


for child, parent in [("2", "1"), ("3", "2"), ("4", "3"), ("5", "4"), ("6", "5"), ("8", "7")]:
    parent_arrow(child, parent, 18, 4)
# 7 hangs under 4, not under 6: the one arrow that jumps rows, drawn further out.
parent_arrow("7", "4", 52, -5)
sheet.label(CODE_X - 62, row_y("8") + 40, "7 挂在 4 下面，不是 6", size=13.5, tone="accent", bold=True)

sheet.tietou(1130, row_y("8") - 30, 120, pose="pointing-left")

bottom = row_y("8") + 70
sheet.label(TREE_X, bottom, "从叶子 8 沿着 parentId 往上走到根：8、7、4、3、2、1", size=14.5, tone="accent", bold=True)
sheet.label(TREE_X, bottom + 26, "再倒过来，发给模型的对话就是 1、2、3、4、7、8", size=14)
sheet.label(TREE_X, bottom + 50, "5 和 6 还在文件里，只是不在这条路上", size=13.5, tone="grey")
sheet.save("chapters/08-sessions/diagram/file-and-tree.svg")
