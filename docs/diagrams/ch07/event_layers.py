"""Chapter 7: line 14 of the demo's JSON output, split into the three layers that write it.

The line is the message_end event of the assistant message that calls read, copied from the output of
chapters/07-modes/demo. Each nested box is the part one encoder writes: the outer one is the
messageWire that eventWire (chapters/07-modes/agent/json.go) picks for MessageEnd, the middle one is
AssistantMessage's MarshalJSON and the inner one ToolCall's MarshalJSON (both in
chapters/07-modes/ai/json.go). Read top to bottom and left to right, the pieces join into the line.

The accent marks one thing: "arguments", a string that holds the model's JSON as text, and the
string(c.Arguments) that makes it one. Tietou points at it.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch07/event_layers.py
"""
from sketch import Sheet

CODE = 12.5
RIGHT_X = 850

sheet = Sheet(1310, 540, title="demo 输出的第 14 行，是三层一起写的",
              subtitle="一个 message_end 事件，里面是一条助手消息，消息的 content 里是一个工具调用；每一层只写自己那几个键")

# Outer layer: the event.
sheet.box(40, 110, 760, 256, kind="plain")
sheet.code(54, 138, '{"type":"message_end","message":', size=CODE, bold=True)
sheet.code(54, 352, "}", size=CODE, bold=True)

# Middle layer: the assistant message.
sheet.box(60, 166, 720, 158, kind="plain")
sheet.code(74, 194, '{"role":"assistant","content":[', size=CODE)
sheet.code(74, 310, '],"stopReason":"toolUse","usage":{"input":235,"output":5}}', size=CODE)

# Inner layer: the tool call.
sheet.box(80, 222, 680, 56, kind="wash")
sheet.code(94, 255, [
    ('{"type":"toolCall","id":"call_1","name":"read",', "ink", False),
    ('"arguments":"{\\"path\\":\\"hello.sh\\"}"', "accent", True),
    ("}", "ink", False),
], size=CODE)

# Who writes each layer.
sheet.arrow(RIGHT_X - 12, 134, 806, 134, tone="pencil", weight=1.4)
sheet.label(RIGHT_X, 132, "agent/json.go 的 eventWire，case MessageEnd：", size=13.5, tone="grey")
sheet.code(RIGHT_X, 154, "messageWire{Type: e.Type(), Message: e.Message}", size=CODE)

sheet.arrow(RIGHT_X - 12, 190, 786, 190, tone="pencil", weight=1.4)
sheet.label(RIGHT_X, 188, "ai/json.go，AssistantMessage 的 MarshalJSON：", size=13.5, tone="grey")
sheet.code(RIGHT_X, 210, "marshalUnescaped(assistantWire{", size=CODE)

sheet.arrow(RIGHT_X - 12, 250, 766, 250, tone="accent", weight=1.8)
sheet.label(RIGHT_X, 248, "ai/json.go，ToolCall 的 MarshalJSON：", size=13.5, tone="grey")
sheet.code(RIGHT_X, 270, [("Arguments: ", "ink", False), ("string(c.Arguments)", "accent", True)], size=CODE)
sheet.label(RIGHT_X, 292, "字符串里装着一段 JSON，所以引号前有反斜杠", size=14, tone="accent", bold=True)

sheet.tietou(1185, 196, 110, pose="pointing-left")

# How json.Marshal gets from one layer to the next.
sheet.label(40, 404, "每一层怎么交给下一层：", size=15, bold=True)
sheet.label(40, 430, "messageWire 的 Message 字段是接口 ai.Message，里面实际装的是 AssistantMessage，json.Marshal 就调它的 MarshalJSON。", size=14)
sheet.label(40, 454, "assistantWire 的 Content 是 []AssistantContent，这一格实际装的是 ToolCall，就调 ToolCall 的 MarshalJSON。", size=14)
sheet.label(40, 500, "三层从上往下、从左往右接起来，就是原来那一整行。", size=13, tone="grey")
sheet.save("chapters/07-modes/diagram/event-layers.svg")
