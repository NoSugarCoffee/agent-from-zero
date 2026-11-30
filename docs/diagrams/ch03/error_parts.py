"""Chapter 3: the error call_2 gets back, split at its colons into which tool, where, and what is wrong.

The top line is the demo's output line as printed. Below it the same sentence, without the quotes and
backslashes the printing added, is cut into its three parts. The accent marks the third part, what is
wrong, which is what the model reads to fix its next call. Tietou points at it.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch03/error_parts.py
"""
from sketch import Sheet, text_width

OUTPUT_LINE = '内容    "Invalid arguments for tool read: $: missing required property \\"path\\""'
PARTS = [
    ("Invalid arguments for tool read", "哪个工具", "read 收到的参数不合格", "wash"),
    ("$", "哪个位置", "$ 指整个参数 {}", "wash"),
    ('missing required property "path"', "什么问题", "缺了必填的 path", "accent"),
]
SEPARATOR = ": "
SIZE = 15
PAD = 10
ROW = 196

sheet = Sheet(1060, 400, title="一句报错，三段", subtitle="call_2 交回的内容，在冒号处拆开")

sheet.label(40, 106, "屏幕上的一行", size=14, tone="grey")
sheet.code(40, 132, OUTPUT_LINE, size=13, tone="grey")
sheet.label(40, 166, "去掉打印时加的外层引号和反斜杠，就是这句：", size=14, tone="grey")

x = 50
for i, (text, what, gloss, kind) in enumerate(PARTS):
    width = text_width(text, SIZE, mono=True)
    sheet.box(x, ROW - 22, width + 2 * PAD, 34, kind=kind)
    sheet.code(x + PAD, ROW, text, size=SIZE, bold=kind == "accent")
    centre = x + PAD + width / 2
    sheet.line(centre, ROW + 14, centre, ROW + 50, tone="pencil", weight=1.2)
    tone = "accent" if kind == "accent" else "ink"
    sheet.label(centre, ROW + 74, what, size=16, bold=True, anchor="middle", tone=tone)
    sheet.label(centre, ROW + 98, gloss, size=14, anchor="middle", tone="grey")
    x += width + 2 * PAD
    if i < len(PARTS) - 1:
        sheet.code(x + 4, ROW, SEPARATOR, size=SIZE, tone="grey")
        x += text_width(SEPARATOR, SIZE, mono=True) + 8

sheet.tietou(880, 196, 92, pose="pointing-left")
sheet.label(760, 330, "模型读这一段，下一轮补上 path", size=14.5)

sheet.label(30, 375, "位置用 $ 起头：$ 是整个参数，$.path 是参数里的 path 字段。", size=13, tone="grey")
sheet.save("chapters/03-tools/diagram/error-parts.svg")
