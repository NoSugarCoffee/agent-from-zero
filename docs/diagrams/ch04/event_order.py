"""Chapter 4, step 5: the order of the events when two tools run together (the lower half of the demo).

The eight lines are the demo's output between the assistant message and turn_end. Brackets on the
right group them: start events in call order, end events in completion order, result messages in
call order again. The accent marks the one group that breaks call order, the end events.
Tietou points at it.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch04/event_order.py
"""
from sketch import Sheet

# The lower half of `go run ./demo`, without the two-space indent, and whose call each line belongs to.
LINES = [
    ("tool_execution_start id=a name=slow", None),
    ("tool_execution_start id=b name=fast", None),
    ("tool_execution_end   id=b name=fast is_error=false", None),
    ("tool_execution_end   id=a name=slow is_error=false", None),
    ("message_start        角色=toolResult", "a 的结果"),
    ("message_end          角色=toolResult", "a 的结果"),
    ("message_start        角色=toolResult", "b 的结果"),
    ("message_end          角色=toolResult", "b 的结果"),
]
# (first line, last line, what the group follows, the order it shows, accented)
GROUPS = [
    (0, 1, "开始事件：按调用顺序", "a，b", False),
    (2, 3, "结束事件：按完成顺序", "b 先跑完，排在 a 前面", True),
    (4, 7, "结果消息：又按调用顺序", "a 的在前，b 的在后", False),
]
LEFT, TOP, STEP = 44, 124, 36
BRACKET = 520

sheet = Sheet(1010, 470, title="两个工具一起跑：三组事件，两种顺序",
              subtitle="demo 下半段中间的八行；调用顺序是 a 在前，b 在后")

for row, (text, owner) in enumerate(LINES):
    y = TOP + row * STEP
    accented = 2 <= row <= 3
    sheet.code(LEFT, y, text, size=13.5, bold=accented, tone="accent" if accented else "ink")
    if owner:
        sheet.label(380, y, f"（{owner}）", size=13.5, tone="grey")

for first, last, rule, order, accented in GROUPS:
    top, bottom = TOP + first * STEP - 16, TOP + last * STEP + 6
    middle = (top + bottom) / 2
    sheet.bracket(BRACKET, top, bottom, depth=12, tone="accent" if accented else "ink")
    tone = "accent" if accented else "ink"
    sheet.label(BRACKET + 22, middle - 2, rule, size=15, tone=tone, bold=True)
    sheet.label(BRACKET + 22, middle + 18, order, size=13.5, tone=tone if accented else "grey")

sheet.tietou(735, 176, 94, pose="pointing-left")

sheet.label(30, 440, "结束事件由循环从管子里取号发出：谁先跑完，谁的号先到。结果消息按格子排，一个调用一格。",
            size=13, tone="grey")
sheet.save("chapters/04-agent-loop/diagram/event-order.svg")
