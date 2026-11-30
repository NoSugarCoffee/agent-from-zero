"""Chapter 1: for range and yield take turns on one thread; when the loop stops reading, yield
returns false and the fake model stops sending.

The accent marks the false coming back and what it prevents: the arrow that carries false, and
the struck-out call that would panic if the fake model ignored it. Calls into the loop are solid
ink, returns to the fake model are dashed ink, the hypothetical call is dashed pencil.
Tietou points at the false coming back.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch01/yield_.py
"""
from sketch import Sheet

LOOP, FUNC = 300, 760
HEAD_TOP, HEAD_HEIGHT, HEAD_WIDTH = 86, 54, 310
LIFE_END = 556

sheet = Sheet(1010, 640, title="for range 和 yield：一来一回",
              subtitle="假模型每调用一次 yield，我们的循环体就跑一遍；yield 的返回值告诉假模型还要不要接着发")

for centre, name, where in [
    (LOOP, "读事件的循环", "demo/main.go 里的 for event := range …"),
    (FUNC, "发事件的函数", "ai/faux.go 里 Stream 返回的 func(yield)"),
]:
    sheet.box(centre - HEAD_WIDTH / 2, HEAD_TOP, HEAD_WIDTH, HEAD_HEIGHT, kind="wash")
    sheet.label(centre, HEAD_TOP + 23, name, size=16, bold=True, anchor="middle")
    sheet.label(centre, HEAD_TOP + 43, where, size=12.5, tone="grey", anchor="middle")
    sheet.line(centre, HEAD_TOP + HEAD_HEIGHT, centre, LIFE_END, tone="pencil", weight=1.2, dashed=True)


def call(y: float, text: str) -> None:
    """The fake model calls yield: control passes to the loop body."""
    sheet.arrow(FUNC, y, LOOP + 4, y, tone="ink", weight=1.6)
    sheet.code(530, y - 10, text, anchor="middle")


def body(y: float, first: str, second: str, tone: str) -> None:
    """What the loop body does, written beside the loop's lifeline."""
    sheet.label(LOOP - 16, y - 2, first, size=14, tone=tone, anchor="end")
    sheet.label(LOOP - 16, y + 17, second, size=14, tone=tone, anchor="end")


sheet.arrow(LOOP, 186, FUNC - 4, 186, tone="ink", weight=1.6)
sheet.label(530, 176, "for range 开始：Go 调用这个函数，递给它一个 yield", size=14, anchor="middle")

call(244, "yield(EventStart{…})")
body(244, "循环体跑一遍：", "打印 start", "grey")

sheet.arrow(LOOP, 292, FUNC - 4, 292, tone="ink", weight=1.4, dashed=True)
sheet.label(530, 282, "循环体跑完，yield 返回 true：接着发", size=14, anchor="middle")

call(350, 'yield(EventTextDelta{Delta: "你好，我", …})')
body(350, "循环体打印这一行，", "然后 return：不读了", "ink")

sheet.arrow(LOOP, 400, FUNC - 4, 400, tone="accent", weight=2.2, dashed=True)
sheet.label(530, 389, "yield 返回 false：别发了", size=15, tone="accent", bold=True, anchor="middle")

sheet.line(FUNC - 11, 450, FUNC + 11, 450, tone="ink", weight=2.4)
sheet.code(FUNC - 32, 446, "if !yield(…) { return }", anchor="end", bold=True)
sheet.label(FUNC - 32, 468, "假模型就此收手，一切正常结束", size=14, tone="grey", anchor="end")

sheet.arrow(FUNC, 520, LOOP + 4, 520, tone="pencil", weight=1.3, dashed=True)
sheet.mark(530, 520, "cross")
sheet.label(530, 506, "要是不理会 false，再调一次 yield：Go 当场 panic", size=14, tone="accent", anchor="middle")

sheet.tietou(800, 340, 110, pose="pointing-left")

sheet.label(30, 610, "两边在同一条执行线上轮流跑：没有第二个线程，也没有需要关掉的东西。", size=13, tone="grey")
sheet.save("chapters/01-messages/diagram/yield.svg")
