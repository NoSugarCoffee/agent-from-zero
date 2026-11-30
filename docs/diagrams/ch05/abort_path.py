"""Chapter 5: how one Abort reaches both the tool and the HTTP request.

Top to bottom: Abort calls the stored cancel, which cancels runCtx; runCtx is RunAgentLoop's first
argument, and the loop hands it to every tool call and every model request. Lines are copied from
agent/agent.go, agent/tool.go and ai/openai.go; `is_error=true` from experiment 6's output.

The accent marks runCtx, the one context both branches hold: the line in Prompt that creates it
together with its cancel. Tietou points at it.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch05/abort_path.py
"""
from sketch import Sheet

CHAIN_X = 60
NOTE_X = 560
TRUNK = 84
BRANCH_X = 120

sheet = Sheet(1100, 610, title="一次 Abort 传到了哪儿",
              subtitle="试验 6：工具没去读文件，模型请求一开始就以 aborted 结束")


def step(y: float, width: float, line: str, kind: str, note: str, note_tone: str) -> None:
    """One link of the chain: a box holding a copied line, with what happens written to its right."""
    sheet.box(CHAIN_X, y, width, 42, kind=kind)
    sheet.code(CHAIN_X + 16, y + 26, line, bold=kind == "accent")
    sheet.label(NOTE_X, y + 26, note, size=14.5, tone=note_tone, bold=note_tone == "accent")


step(100, 260, "a.cancel()", "wash", "1. Abort 在锁里调用存下来的 cancel", "ink")
sheet.arrow(CHAIN_X + 40, 144, CHAIN_X + 40, 172, tone="ink", weight=1.5)
step(174, 360, "runCtx, cancel := context.WithCancel(ctx)", "accent", "2. 和它成对的 runCtx 被取消", "accent")
sheet.label(NOTE_X, 222, "（Prompt 里派生的那个）", size=13.5, tone="grey")
sheet.arrow(CHAIN_X + 40, 218, CHAIN_X + 40, 246, tone="ink", weight=1.5)
step(248, 470, "RunAgentLoop(runCtx, messages, agentCtx, cfg, a.handle)", "wash",
     "循环把它原样传给每一次模型请求和每一个工具调用", "grey")

sheet.line(TRUNK, 292, TRUNK, 476, tone="ink", weight=1.5)

tool_y = 326
sheet.arrow(TRUNK, tool_y + 40, BRANCH_X - 4, tool_y + 40, tone="ink", weight=1.5)
sheet.box(BRANCH_X, tool_y, 420, 84, kind="plain")
sheet.label(BRANCH_X + 16, tool_y + 24, "3. 工具：RunToolCall（agent/tool.go）进门先查", size=14.5)
sheet.code(BRANCH_X + 16, tool_y + 50, "if ctx.Err() != nil {")
sheet.code(BRANCH_X + 48, tool_y + 72, 'result.Text = "Operation aborted"')
sheet.arrow(BRANCH_X + 432, tool_y + 66, BRANCH_X + 474, tool_y + 66, tone="ink", weight=1.4)
sheet.code(BRANCH_X + 486, tool_y + 70, "is_error=true")
sheet.label(BRANCH_X + 600, tool_y + 70, "read 根本没去读文件", size=13.5, tone="grey")

model_y = 436
sheet.arrow(TRUNK, model_y + 40, BRANCH_X - 4, model_y + 40, tone="ink", weight=1.5)
sheet.box(BRANCH_X, model_y, 930, 104, kind="plain")
sheet.label(BRANCH_X + 16, model_y + 24, "4. 模型：OpenAI 客户端拿它发 HTTP 请求（ai/openai.go）", size=14.5)
sheet.code(BRANCH_X + 16, model_y + 52,
           'httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL+"/chat/completions", '
           'bytes.NewReader(payload))', size=12)
sheet.label(BRANCH_X + 16, model_y + 84, "ctx 一取消，HTTP 客户端断开连接，交出一条 aborted 的助手消息，装着到这一刻收到的内容",
            size=13.5, tone="grey")

sheet.tietou(930, 128, 120, pose="pointing-left")

sheet.label(30, 586, "工具和模型请求拿的是同一个 runCtx，所以一次 cancel 两边都听到。", size=13, tone="grey")
sheet.save("chapters/05-agent/diagram/abort-path.svg")
