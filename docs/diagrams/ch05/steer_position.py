"""Chapter 5: where a steering message would land if it went in at once, and where it does land.

Left, the conversation if 「顺便告诉我版本号」 went in the moment it was typed: wedged between call_1
and its result, which the model endpoint rejects. Right, the order the demo prints: the message waits
for the turn to end and opens the second turn. Rows copy the README's pasted listing and the demo's
`对话：` line.

The accent marks the one place the steering message really goes: the row that opens the second turn.
The wedged row on the left is a dashed box with a pencil strike, not red.
Tietou points at the red row.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch05/steer_position.py
"""
from sketch import Sheet

ROW_H, STEP = 34, 46
LEFT, RIGHT, COL_W = 40, 560, 400
TOP = 150

USER_Q = ("user", "package.json 里有什么？")
CALL = ("assistant", "调用 read，id=call_1")
STEER = ("user", "顺便告诉我版本号")
RESULT = ("toolResult", "call_1 的结果")

sheet = Sheet(1110, 560, title="插话要是马上塞进去，和它实际排在哪",
              subtitle="用户打字时，模型已经交出了 call_1，read 正在跑")


def row(x: float, y: float, role: str, text: str, kind: str, strike: bool = False) -> None:
    """One message: its role in the code font, then what it says."""
    sheet.box(x, y, COL_W, ROW_H, kind=kind)
    tone = "pencil" if strike else "ink"
    sheet.code(x + 14, y + 22, role, bold=True, tone=tone, strike=strike)
    sheet.code(x + 130, y + 22, text, tone=tone, strike=strike)


sheet.label(LEFT, 124, "马上塞进去", size=16, bold=True)
for i, (role, text) in enumerate([USER_Q, CALL, STEER, RESULT]):
    wedged = (role, text) == STEER
    row(LEFT, TOP + i * STEP, role, text, kind="todo" if wedged else "wash", strike=wedged)
sheet.bracket(LEFT + COL_W + 24, TOP + STEP + ROW_H / 2, TOP + 3 * STEP + ROW_H / 2, depth=12)
sheet.label(LEFT, TOP + 4 * STEP + 22, "call_1 后面必须紧跟它的结果，", size=14, tone="grey")
sheet.label(LEFT, TOP + 4 * STEP + 44, "这样的对话发过去会被拒绝", size=14, tone="grey")

sheet.label(RIGHT, 124, "实际：等这一轮做完", size=16, bold=True)
for i, (role, text) in enumerate([USER_Q, CALL, RESULT]):
    row(RIGHT, TOP + i * STEP, role, text, kind="wash")
divider = TOP + 3 * STEP - 6
sheet.line(RIGHT - 8, divider, RIGHT + COL_W + 8, divider, tone="pencil", weight=1.2, dashed=True)
sheet.code(RIGHT - 14, divider + 4, "turn_end", tone="grey", anchor="end")
row(RIGHT, TOP + 3 * STEP + 6, *STEER, kind="accent")
sheet.box(RIGHT, TOP + 4 * STEP + 6, COL_W, ROW_H, kind="wash")
sheet.code(RIGHT + 14, TOP + 4 * STEP + 28, "assistant", bold=True)
sheet.label(RIGHT + 130, TOP + 4 * STEP + 28, "回答，不再调工具", size=14, tone="grey")

sheet.label(RIGHT, TOP + 5 * STEP + 30, "demo 第一段的最后一行：", size=14, tone="grey")
sheet.code(RIGHT, TOP + 5 * STEP + 54, "对话：user assistant toolResult user assistant")

sheet.tietou(RIGHT + COL_W + 18, TOP + 3 * STEP + 6 + ROW_H / 2 - 62, 110, pose="pointing-left")
sheet.label(RIGHT + COL_W + 125, TOP + 4 * STEP + 76, "第二轮一开头进对话", size=14.5, anchor="end")

sheet.label(30, 536, "插话等这一轮的工具全部做完，在下一次模型请求之前进对话。", size=13, tone="grey")
sheet.save("chapters/05-agent/diagram/steer-position.svg")
