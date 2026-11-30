"""Chapter 4, experiment 2: which messages each of the two requests of the upper demo carries.

Each request is the line experiment 2 prints, then one box per message with what that message holds.
The accent marks the two messages the second request carries on top of the first: the model's own
tool call and the tool result. Tietou points at them.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch04/two_requests.py
"""
from sketch import Sheet, text_width

# (role printed by experiment 2, what the message holds, as written in demo/main.go and the README)
USER = ("user", "package.json 里有什么？")
ASSISTANT = ("assistant", 'read {"path":"package.json"}')
TOOL_RESULT = ("toolResult", '{"name":"demo","version":"1.0.0"}')
REQUESTS = [
    ("第 1 次请求： user", [USER]),
    ("第 2 次请求： user assistant toolResult", [USER, ASSISTANT, TOOL_RESULT]),
]
LEFT, GAP, PAD, BOX_HEIGHT = 40, 18, 14, 58
ROLE_SIZE, CONTENT_SIZE = 14, 12.5
TOPS = [112, 254]

sheet = Sheet(1010, 440, title="每次请求都带上整段对话",
              subtitle="试验 2 打印的两行，和每一行里那几条消息装着什么")

extra_left = extra_right = 0.0
for top, (printed, messages) in zip(TOPS, REQUESTS):
    sheet.code(LEFT, top, printed, size=14, bold=True)
    x = LEFT
    for index, (role, content) in enumerate(messages):
        width = max(text_width(role, ROLE_SIZE, mono=True), text_width(content, CONTENT_SIZE, mono=True)) + 2 * PAD
        is_extra = len(messages) > 1 and index > 0
        sheet.box(x, top + 22, width, BOX_HEIGHT, kind="accent" if is_extra else "wash")
        sheet.code(x + PAD, top + 46, role, size=ROLE_SIZE, bold=True, tone="accent" if is_extra else "ink")
        sheet.code(x + PAD, top + 68, content, size=CONTENT_SIZE, tone="grey")
        if is_extra:
            extra_left = extra_left or x
            extra_right = x + width
        x += width + GAP

bracket_y = TOPS[1] + 22 + BOX_HEIGHT + 14
sheet.line(extra_left, bracket_y, extra_right, bracket_y, tone="accent", weight=1.8)
sheet.line(extra_left, bracket_y, extra_left, bracket_y - 7, tone="accent", weight=1.8)
sheet.line(extra_right, bracket_y, extra_right, bracket_y - 7, tone="accent", weight=1.8)
sheet.label((extra_left + extra_right) / 2, bracket_y + 24, "第二次多出来的两条：模型自己的工具调用，和工具结果",
            size=14.5, tone="accent", bold=True, anchor="middle")

sheet.tietou(800, 236, 88, pose="pointing-left")

footer = [("label", "下半段打印的是 "), ("code", "第 2 次请求： user assistant toolResult toolResult"),
          ("label", "：两个工具的结果一起送回去。")]
x = 30.0
for font, text in footer:
    mono = font == "code"
    (sheet.code if mono else sheet.label)(x, 410, text, size=13, tone="grey")
    x += text_width(text, 13, mono=mono)
sheet.save("chapters/04-agent-loop/diagram/two-requests.svg")
