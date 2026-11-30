"""Chapter 5: the two loops of RunAgentLoop and the three places it takes from the queues.

Lines are copied from chapters/05-agent/agent/loop.go, in their order there, with the lines between
them left out. The inner box is the inner `for`, the outer box the `run:` loop; pencil arrows on
the right go back to the top of each loop, the dashed one is `break run`.

The accent marks the three `take` calls, the only places the loop reads a queue: once before the
first request, after every `turn_end`, and for follow-ups when the agent would otherwise stop.
Tietou points at them.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch05/two_loops.py
"""
from sketch import Sheet

STEP = 30
OUTER_X, INNER_X = 40, 70
BOX_RIGHT = 680
NOTE_X = 720

sheet = Sheet(1100, 720, title="两层循环，三处取队列",
              subtitle="agent/loop.go 里 RunAgentLoop 的骨架，中间省掉的行没有画")


def take(y: float, x: float, number: str, line: str, first: str, second: str) -> None:
    """One take call in the accent, numbered, with what it is for written to the right."""
    sheet.label(x - 6, y, number, size=15, tone="accent", bold=True, anchor="end")
    sheet.code(x, y, line, tone="accent", bold=True)
    sheet.label(NOTE_X, y - 2, first, size=14.5, tone="accent", bold=True)
    sheet.label(NOTE_X, y + 18, second, size=13.5, tone="grey")


y = 112
sheet.code(OUTER_X + 20, y, "emit(AgentStart{})")
y += STEP
sheet.code(OUTER_X + 20, y, "deliver(p)")
sheet.label(OUTER_X + 120, y, "送进每个问题", size=13.5, tone="grey")
y += STEP
take(y, OUTER_X + 20, "①", "pending := take(cfg.GetSteeringMessages)", "开始时取一次插话", "第一次模型请求之前")

outer_top = y + 22
y = outer_top + 26
sheet.code(OUTER_X + 16, y, "run:", tone="grey")
sheet.code(OUTER_X + 60, y, "for {", bold=True)
sheet.label(OUTER_X + 120, y, "外层", size=13.5, tone="grey")

inner_top = y + 16
y = inner_top + 26
sheet.code(INNER_X + 16, y, "for hasToolCalls || len(pending) > 0 {", bold=True)
sheet.label(INNER_X + 16, y + 20, "里层：还有工具调用，或者还有话等着进对话", size=13.5, tone="grey")
y += 20 + STEP
sheet.code(INNER_X + 36, y, "deliver(m)")
sheet.label(INNER_X + 136, y, "先把 pending 送进对话", size=13.5, tone="grey")
y += STEP
sheet.code(INNER_X + 36, y, "assistant := streamAssistantResponse(ctx, cfg.Stream, req, emit)")
y += STEP
break_y = y
sheet.code(INNER_X + 36, y, "break run")
sheet.label(INNER_X + 126, y, "aborted 或 error：跳出两层，哪个队列都不再看", size=13.5, tone="grey")
y += STEP
sheet.code(INNER_X + 36, y, "results = executeToolCalls(ctx, agentCtx.Tools, calls, emit)")
y += STEP
sheet.code(INNER_X + 36, y, "emit(TurnEnd{Message: assistant, ToolResults: results})")
y += STEP
take(y, INNER_X + 36, "②", "pending = take(cfg.GetSteeringMessages)", "每轮 turn_end 之后取插话", "取到了，里层再转一轮")
inner_bottom = y + 18
sheet.box(INNER_X, inner_top, BOX_RIGHT - 30 - INNER_X, inner_bottom - inner_top, kind="plain")

y = inner_bottom + 32
take(y, INNER_X + 20, "③", "pending = take(cfg.GetFollowUpMessages)", "本来要停时取后续消息", "取到了，外层再转一圈，进新的一轮")
y += STEP
sheet.code(INNER_X + 20, y, "if len(pending) == 0 {")
sheet.label(INNER_X + 210, y, "空的：break，跳出外层", size=13.5, tone="grey")
outer_bottom = y + 18
sheet.box(OUTER_X, outer_top, BOX_RIGHT - OUTER_X, outer_bottom - outer_top, kind="plain")

end_y = outer_bottom + 36
sheet.code(OUTER_X + 20, end_y, "emit(AgentEnd{Messages: added})")

# Loop-back arrows just inside each box's right edge, and break run leaving both boxes.
inner_back = BOX_RIGHT - 46
sheet.line(inner_back, inner_bottom - 8, inner_back, inner_top + 30, tone="pencil", weight=1.4)
sheet.arrow(inner_back, inner_top + 30, inner_back - 22, inner_top + 30, tone="pencil", weight=1.4)
outer_back = BOX_RIGHT - 14
sheet.line(outer_back, outer_bottom - 8, outer_back, outer_top + 22, tone="pencil", weight=1.4)
sheet.arrow(outer_back, outer_top + 22, outer_back - 22, outer_top + 22, tone="pencil", weight=1.4)
sheet.line(INNER_X + 30, break_y - 4, OUTER_X - 14, break_y - 4, tone="pencil", weight=1.3, dashed=True)
sheet.line(OUTER_X - 14, break_y - 4, OUTER_X - 14, end_y - 4, tone="pencil", weight=1.3, dashed=True)
sheet.arrow(OUTER_X - 14, end_y - 4, OUTER_X + 12, end_y - 4, tone="pencil", weight=1.3, dashed=True)

sheet.tietou(950, 98, 120, pose="pointing-left")

sheet.label(30, 696, "队列只在这三处被读；每次 take 都把整个队列取空。", size=13, tone="grey")
sheet.save("chapters/05-agent/diagram/two-loops.svg")
