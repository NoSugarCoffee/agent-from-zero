"""Chapter 0: the panorama map, drawn from site/map.json.

Four layers, the model layer at the bottom and the interface at the top, the same layers, block names
and chapter marks as the site's homepage map: the script reads them from site/map.json, so when an
entry there changes, run this again. Each block's state comes from its entry: told means the final
chapter only describes it (dotted outline), whether or not that chapter is listed; otherwise chapters
listed means written (ink outline, grey wash), and none means not written yet (dashed outline, grey
name). A band below the layers is what runs through all of them; the legend under it shows the kinds
of box the map has, so with every chapter written it shows two.

The accent marks one thing: the direction the book builds in, from the bottom layer up, with the
homepage's sentence about it. Tietou stands beside the bottom layer and points at it.

sketch.py has no dotted box, so dotted_box below draws one from short pencil strokes.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch00/map.py
"""
import json

from sketch import Sheet

FRAME_X, FRAME_RIGHT = 62, 1000
ARROW_X = 40
BLOCK_X, BLOCK_W, BLOCK_H, BLOCK_GAP = 230, 140, 46, 12
PER_ROW = 5
PAD, LAYER_GAP = 16, 14
TOP = 118

with open("site/map.json", encoding="utf-8") as source:
    data = json.load(source)
entries = data["entries"]

sheet = Sheet(1150, 662, title="全景地图：一个能用的 agent 由哪几块组成",
              subtitle="从下往上读，模型层在最下面，界面在最上面；每块右上角是写它的那一章")


def state(block: dict) -> str:
    """written, todo or told, from the block's entry in map.json."""
    entry = entries[block["key"]]
    if entry.get("told"):
        return "told"
    return "written" if entry["chapters"] else "todo"


def dotted_box(x: float, y: float, w: float, h: float) -> None:
    """An outline of dots, for what the final chapter only describes."""
    step = 7
    for ax, ay, bx, by in [(x, y, x + w, y), (x + w, y, x + w, y + h), (x + w, y + h, x, y + h), (x, y + h, x, y)]:
        count = round(max(abs(bx - ax), abs(by - ay)) / step)
        for i in range(count):
            px, py = ax + (bx - ax) * i / count, ay + (by - ay) * i / count
            sheet.line(px, py, px + 0.3, py + 0.3, tone="grey", weight=2.2)


def block(x: float, y: float, kind: str, name: str, mark: str | None) -> None:
    """One block: its outline by state, its name, and its chapter in the top-right corner."""
    if kind == "told":
        dotted_box(x, y, BLOCK_W, BLOCK_H)
    else:
        sheet.box(x, y, BLOCK_W, BLOCK_H, kind="wash" if kind == "written" else "todo")
    tone = "ink" if kind == "written" else "grey"
    sheet.label(x + BLOCK_W / 2, y + 32, name, size=15, anchor="middle", tone=tone)
    if mark:
        sheet.code(x + BLOCK_W - 7, y + 14, mark, size=11, anchor="end", tone=tone)


y = TOP
for layer in data["layers"]:
    rows = [layer["blocks"][i:i + PER_ROW] for i in range(0, len(layer["blocks"]), PER_ROW)]
    height = 2 * PAD + len(rows) * BLOCK_H + (len(rows) - 1) * BLOCK_GAP
    sheet.box(FRAME_X, y, FRAME_RIGHT - FRAME_X, height, kind="plain")
    sheet.label(FRAME_X + 18, y + height / 2 - 3, layer["name"], size=18, bold=True)
    sheet.label(FRAME_X + 18, y + height / 2 + 19, layer["note"], size=13, tone="grey")
    for r, row in enumerate(rows):
        for c, item in enumerate(row):
            block(BLOCK_X + c * (BLOCK_W + BLOCK_GAP), y + PAD + r * (BLOCK_H + BLOCK_GAP),
                  state(item), item["name"], item.get("mark"))
    bottom_layer = (y, y + height)
    y += height + LAYER_GAP
stack_bottom = y - LAYER_GAP

# The one accent: the order the chapters build the stack in.
sheet.arrow(ARROW_X, stack_bottom, ARROW_X, TOP, tone="accent", weight=2.2)
sheet.label(ARROW_X - 8, TOP - 16, "从最底下一层开始，一章往上垒一块", size=15, tone="accent", bold=True)
sheet.tietou(1012, bottom_layer[1] - 128, 128, pose="pointing-left")

band_y = stack_bottom + 18
sheet.box(FRAME_X, band_y, FRAME_RIGHT - FRAME_X, 38, kind="plain")
sheet.label((FRAME_X + FRAME_RIGHT) / 2, band_y + 25, "贯穿各层：可观测性（事件、用量、成本）· 测试与评测",
            size=15, anchor="middle")


def chapter_span(kind: str) -> str:
    """The chapters whose blocks are in this state, as 第 a 到 b 章."""
    marks = sorted({int(b["mark"]) for layer in data["layers"] for b in layer["blocks"] if state(b) == kind})
    return f"第 {marks[0]} 到 {marks[-1]} 章" if len(marks) > 1 else f"第 {marks[0]} 章"


legend_y = band_y + 62
kinds = {state(b) for layer in data["layers"] for b in layer["blocks"]}
legend = []
if "written" in kinds:
    legend.append(("written", f"写好了（{chapter_span('written')}）"))
if "todo" in kinds:
    legend.append(("todo", f"还没写（{chapter_span('todo')}）"))
if "told" in kinds:
    legend.append(("told", "终章只讲不写"))
for i, (kind, text) in enumerate(legend):
    x = FRAME_X + i * 330
    if kind == "told":
        dotted_box(x, legend_y, 46, 24)
    else:
        sheet.box(x, legend_y, 46, 24, kind="wash" if kind == "written" else "todo")
    sheet.label(x + 58, legend_y + 18, text, size=14, tone="ink" if kind == "written" else "grey")

sheet.save("chapters/00-map/diagram/map.svg")
