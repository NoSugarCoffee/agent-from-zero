"""Chapter 3: validate walks the schema and the arguments side by side, from $ down to $.tags[1].

Left is the test schema of schema/schema_test.go as a tree (only the parts the walk reaches);
right is the arguments of the "array item" case, {"path":"a","tags":["x",1]}. Each dashed line
is one call of validate, labelled with the path it is given. The accent marks the one node where
the check fails, $.tags[1], and the error it returns. Tietou points at that node.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch03/schema_walk.py
"""
from sketch import Sheet, text_width

SIZE = 13
PAD = 8
SCHEMA_X, VALUE_X = 40, 640
ROWS = {"root": 150, "path": 214, "tags": 278, "item0": 342, "item1": 406}
ITEMS_Y = 374

sheet = Sheet(1080, 560, title="validate 一层一层往下走",
              subtitle="左边是 schema，右边是参数；每条虚线是 validate 调用一次，线头写着这次的位置")

sheet.label(SCHEMA_X, 106, "schema（schema/schema_test.go，只画走到的部分）", size=14, tone="grey")
sheet.label(VALUE_X, 106, "参数（array item 那一条）", size=14, tone="grey")
sheet.line(30, 118, 1050, 118, tone="pencil", weight=1.2)


def schema_node(x: float, y: float, text: str) -> float:
    """Write one schema node; return where its text ends."""
    sheet.code(x, y, text, size=SIZE)
    return x + text_width(text, SIZE, mono=True)


def value_node(x: float, y: float, text: str, kind: str, note: str) -> float:
    """Box one value node with what the check found written after it; return its left edge."""
    width = text_width(text, SIZE, mono=True)
    sheet.box(x, y - 18, width + 2 * PAD, 28, kind=kind)
    sheet.code(x + PAD, y, text, size=SIZE, bold=kind == "accent")
    accent = kind == "accent"
    sheet.label(x + width + 2 * PAD + 14, y, note, size=14 if accent else 13.5, tone="accent" if accent else "grey",
                bold=accent)
    return x


def step(x1: float, y1: float, x2: float, y2: float, path: str, tone: str) -> None:
    """One call of validate: a dashed line from schema node toward value node, ending in the path it is given."""
    label_left = x2 - 10 - text_width(path, SIZE, mono=True)
    sheet.line(x1 + 10, y1 - 4, label_left - 10, y2 - 4, tone="pencil", weight=1.2, dashed=True)
    sheet.code(x2 - 10, y2, path, size=SIZE, anchor="end", tone=tone, bold=tone == "accent")


# Schema tree.
end_root = schema_node(SCHEMA_X, ROWS["root"], '"type":"object"')
sheet.code(SCHEMA_X, ROWS["root"] + 20, '"required":["path"]', size=12, tone="grey")
end_path = schema_node(SCHEMA_X + 40, ROWS["path"], '"path":{"type":"string"}')
end_tags = schema_node(SCHEMA_X + 40, ROWS["tags"], '"tags":{"type":"array",')
end_items = schema_node(SCHEMA_X + 80, ITEMS_Y, '"items":{"type":"string"}')
sheet.line(SCHEMA_X + 14, ROWS["root"] + 28, SCHEMA_X + 14, ROWS["tags"] - 4, tone="ink", weight=1.2)
for y in (ROWS["path"], ROWS["tags"]):
    sheet.line(SCHEMA_X + 14, y - 4, SCHEMA_X + 32, y - 4, tone="ink", weight=1.2)
sheet.line(SCHEMA_X + 54, ROWS["tags"] + 8, SCHEMA_X + 54, ITEMS_Y - 4, tone="ink", weight=1.2)
sheet.line(SCHEMA_X + 54, ITEMS_Y - 4, SCHEMA_X + 72, ITEMS_Y - 4, tone="ink", weight=1.2)
sheet.label(SCHEMA_X, 470, "limit、mode、opts 也在 schema 里，参数里没有，不往下查", size=13.5, tone="grey")

# Value tree.
root_x = value_node(VALUE_X, ROWS["root"], '{"path":"a","tags":["x",1]}', "wash", "是对象，有 path")
path_x = value_node(VALUE_X + 30, ROWS["path"], '"a"', "wash", "是字符串")
tags_x = value_node(VALUE_X + 30, ROWS["tags"], '["x",1]', "wash", "是数组")
item0_x = value_node(VALUE_X + 60, ROWS["item0"], '"x"', "wash", "是字符串")
item1_x = value_node(VALUE_X + 60, ROWS["item1"], "1", "accent", "是数字，停在这里")

step(end_root, ROWS["root"], root_x, ROWS["root"], "$", "ink")
step(end_path, ROWS["path"], path_x, ROWS["path"], "$.path", "ink")
step(end_tags, ROWS["tags"], tags_x, ROWS["tags"], "$.tags", "ink")
step(end_items, ITEMS_Y, item0_x, ROWS["item0"], "$.tags[0]", "ink")
step(end_items, ITEMS_Y, item1_x, ROWS["item1"], "$.tags[1]", "accent")


sheet.label(VALUE_X, 470, "交回的错误：", size=14)
sheet.code(VALUE_X + 92, 470, "$.tags[1]: expected string, got number", size=SIZE, tone="accent", bold=True)

sheet.tietou(930, 316, 104, pose="pointing-left")

sheet.label(30, 530, "属性按名字排好序再查；数组按下标查，位置接上 [下标]。", size=13, tone="grey")
sheet.save("chapters/03-tools/diagram/schema-walk.svg")
