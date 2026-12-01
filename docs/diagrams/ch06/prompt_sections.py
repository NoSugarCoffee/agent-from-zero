"""Chapter 6: the five sections of the system prompt and the line of BuildSystemPrompt each comes from.

Left, the prompt as chapters/06-harness/demo prints it, one box per section, with the middle lines
of the longer sections left out. Right, the expression in BuildSystemPrompt
(chapters/06-harness/harness/system_prompt.go) that produces the section, copied from the source.
The bracket on the far left splits the sections into the three that are the same for every project
and the two that differ.

The accent marks one section, <project_context>: the only one that comes from AGENTS.md and the
only one that is left out when no such file is found. Tietou points at it.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch06/prompt_sections.py
"""
from sketch import Sheet

BOX_X, BOX_W = 150, 430
CODE_X = 625
LINE, PAD, GAP = 20, 12, 14
TOP = 124

sheet = Sheet(1150, 690, title="系统提示词的五段，各自从哪来",
              subtitle="左边是 demo 打印的提示词，长的段省掉了中间几行；右边是 harness/system_prompt.go 的 BuildSystemPrompt 里拼出这一段的那一处")


def section(y: float, lines: list[str], kind: str, left_out: str | None) -> tuple[float, float]:
    """One section of the printed prompt; returns the y of its middle and of its bottom edge."""
    height = len(lines) * LINE + 2 * PAD - 4
    sheet.box(BOX_X, y, BOX_W, height, kind=kind)
    for i, text in enumerate(lines):
        sheet.code(BOX_X + 14, y + PAD + 12 + i * LINE, text)
    if left_out:
        sheet.label(BOX_X + BOX_W - 12, y + height - PAD + 2, left_out, size=13, tone="grey", anchor="end")
    return y + height / 2, y + height


def source(mid: float, kind: str) -> None:
    """The arrow from the code on the right to the section it produces."""
    tone, weight = ("accent", 1.8) if kind == "accent" else ("pencil", 1.4)
    sheet.arrow(CODE_X - 10, mid, BOX_X + BOX_W + 8, mid, tone=tone, weight=weight)


y = TOP
first_top = y
mid, bottom = section(y, ["You are a coding assistant running inside afz, a"], "wash", None)
sheet.label(BOX_X + BOX_W - 12, y + PAD + 12, "…", size=13, tone="grey", anchor="end")
source(mid, "wash")
sheet.code(CODE_X, mid - 4, "preamble,")
sheet.label(CODE_X, mid + 16, "一个常量，开头那句话", size=13.5, tone="grey")

y = bottom + GAP
mid, bottom = section(y, ["<tools>", "- read: Read the contents of a file. Output is", "</tools>"], "wash", "这一行没画完，后面还有三行")
source(mid, "wash")
sheet.code(CODE_X, mid - 4, 'tagged("tools", toolLines(opts.Tools)),')
sheet.label(CODE_X, mid + 16, "每个工具一行：名字加它的 Description", size=13.5, tone="grey")

y = bottom + GAP
mid, bottom = section(y, ["<rules>", "- Use read to examine files instead of cat or sed.", "</rules>"], "wash", "后面还有三行")
general_bottom = bottom
source(mid, "wash")
sheet.code(CODE_X, mid - 4, 'tagged("rules", ruleLines(opts.Tools)),')
sheet.label(CODE_X, mid + 16, "一条规矩提到的工具在场，才写进来", size=13.5, tone="grey")

y = bottom + GAP
specific_top = y
mid, bottom = section(y, [
    "<project_context>",
    "Project-specific instructions and guidelines:",
    '<project_instructions path="/work/AGENTS.md">',
    "用中文回答。",
    "</project_instructions>",
    "</project_context>",
], "accent", None)
source(mid, "accent")
sheet.code(CODE_X, mid - 36, "if len(opts.ContextFiles) > 0 {", tone="accent", bold=True)
sheet.code(CODE_X, mid - 14, 'tagged("project_context", projectContext(opts.ContextFiles))', tone="accent", bold=True)
sheet.label(CODE_X, mid + 12, "一份 AGENTS.md 都没找到，整段不出现", size=14.5, tone="accent", bold=True)
sheet.label(CODE_X, mid + 34, "找到几份，就有几个 project_instructions", size=13.5, tone="grey")
sheet.label(CODE_X, mid + 54, "外层的在前，离工作目录最近的在后", size=13.5, tone="grey")
sheet.tietou(960, mid + 14, 120, pose="pointing-left")

y = bottom + GAP
mid, bottom = section(y, ["<cwd>", "/work", "</cwd>"], "wash", None)
source(mid, "wash")
sheet.code(CODE_X, mid - 4, 'tagged("cwd", opts.Cwd)')
sheet.label(CODE_X, mid + 16, "工作目录", size=13.5, tone="grey")

# The split the README gives for the order: general first, specific last.
sheet.bracket(132, first_top + 4, general_bottom - 4, depth=-10)
for i, text in enumerate(["换一个项目", "也还是", "这几句"]):
    sheet.label(120, (first_top + general_bottom) / 2 - 16 + i * 20, text, size=13.5, tone="grey", anchor="end")
sheet.bracket(132, specific_top + 4, bottom - 4, depth=-10)
for i, text in enumerate(["每个项目、", "每个目录", "都不一样"]):
    sheet.label(120, (specific_top + bottom) / 2 - 16 + i * 20, text, size=13.5, tone="grey", anchor="end")

sheet.code(BOX_X, bottom + 40, 'return strings.Join(sections, "\\n\\n")')
sheet.label(BOX_X + 320, bottom + 40, "段与段之间空一行", size=13.5, tone="grey")

sheet.label(30, 666, "项目的规矩和工作目录排在最后，后面紧接着就是对话。", size=13, tone="grey")
sheet.save("chapters/06-harness/diagram/prompt-sections.svg")
