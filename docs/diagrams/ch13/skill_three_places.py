"""Chapter 13: one skill in three places, the system prompt, the model's read call and SKILL.md.

Top left, the <available_skills> part of the system prompt as chapters/13-skills/demo prints it in its
first section. Bottom left, the tool call the model makes in the demo's second section. Right, the
file that read returns, SKILL.md with its frontmatter and body, as printed in the [结果] lines.
Every code string is copied from that output.

The accent marks one thing: the path .afz/skills/release-notes/SKILL.md, which goes from <location>
into the read call unchanged and opens the file. Tietou, left of the read call, points at it. The brackets
on the right split the file into the frontmatter, whose name and description are all the prompt
carries, and the body, which reaches the model only through read.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch13/skill_three_places.py
"""
from sketch import Sheet

LINE, SIZE = 22, 12.5
LEFT_X, LEFT_W = 160, 545
RIGHT_X, RIGHT_W = 810, 470
TOP = 116
PATH = ".afz/skills/release-notes/SKILL.md"

sheet = Sheet(1420, 500, title="一个技能的三处：系统提示词、read 调用、SKILL.md",
              subtitle="左上是 demo 第一段打印的技能列表，左下是第二段里模型的工具调用，右边是 read 读到的文件")


def lines_at(x: float, top: float, lines: list[str | list]) -> list[float]:
    """Write code lines from the top of a box; returns each line's baseline."""
    baselines = []
    for i, text in enumerate(lines):
        y = top + 26 + i * LINE
        if text:
            sheet.code(x + 14, y, text, size=SIZE)
        baselines.append(y)
    return baselines


# The system prompt: only name, description and location.
prompt_lines = [
    "<available_skills>",
    "  <skill>",
    "    <name>release-notes</name>",
    "    <description>Write release notes from the git log.</description>",
    [("    <location>", "ink", False), (PATH, "accent", True), ("</location>", "ink", False)],
    "  </skill>",
    "</available_skills>",
]
prompt_h = len(prompt_lines) * LINE + 18
sheet.label(LEFT_X, TOP - 12, "系统提示词里", size=14, tone="grey")
sheet.box(LEFT_X, TOP, LEFT_W, prompt_h, kind="wash")
prompt_y = lines_at(LEFT_X, TOP, prompt_lines)

# The model's tool call, made with the path it found in <location>.
call_top = TOP + prompt_h + 74
sheet.label(LEFT_X, call_top - 12, "模型的工具调用", size=14, tone="grey")
sheet.box(LEFT_X, call_top, LEFT_W, 44, kind="plain")
sheet.code(LEFT_X + 14, call_top + 27,
           [('read {"path":"', "ink", False), (PATH, "accent", True), ('"}', "ink", False)], size=SIZE)
path_x = LEFT_X + 14 + 14 * SIZE * 0.6 + 17 * SIZE * 0.6
sheet.arrow(path_x, prompt_y[4] + 10, path_x, call_top - 6)
sheet.label(path_x + 14, (prompt_y[4] + call_top) / 2 + 8, "原样抄进 read 的参数", size=13.5, tone="grey")

# The file read opens: frontmatter, then the body.
file_lines = [
    "---",
    "name: release-notes",
    "description: Write release notes from the git log.",
    "---",
    "",
    "# 写发布说明",
    "",
    "1. 用 git log 列出上个版本以来的提交。",
    "2. 按「新功能」「修复」「文档」分组，每条一行。",
    "3. 不写内部重构。",
]
file_h = len(file_lines) * LINE + 18
sheet.code(RIGHT_X, TOP - 12, PATH, size=SIZE, tone="accent", bold=True)
sheet.box(RIGHT_X, TOP, RIGHT_W, file_h, kind="plain")
file_y = lines_at(RIGHT_X, TOP, file_lines)
sheet.arrow(LEFT_X + LEFT_W + 8, call_top + 22, RIGHT_X - 8, file_y[7])

# Name and description are copied from the frontmatter into the prompt.
for prompt_row, file_row in ((2, 1), (3, 2)):
    sheet.line(RIGHT_X - 6, file_y[file_row] - 4, LEFT_X + LEFT_W + 6, prompt_y[prompt_row] - 4,
               tone="pencil", weight=1.3, dashed=True)

bracket_x = RIGHT_X + RIGHT_W + 14
sheet.bracket(bracket_x, file_y[0] - 14, file_y[3] + 6, depth=10)
sheet.label(bracket_x + 12, file_y[1] + 4, "文件头", size=14)
sheet.label(bracket_x + 12, file_y[2] + 6, "名字和描述", size=13, tone="grey")
sheet.label(bracket_x + 12, file_y[3] + 6, "抄进提示词", size=13, tone="grey")
sheet.bracket(bracket_x, file_y[5] - 14, file_y[9] + 6, depth=10)
sheet.label(bracket_x + 12, file_y[6] + 4, "正文", size=14)
sheet.label(bracket_x + 12, file_y[7] + 6, "提示词里没有，", size=13, tone="grey")
sheet.label(bracket_x + 12, file_y[8] + 6, "read 了才进来", size=13, tone="grey")

sheet.tietou(28, call_top - 44, 112, pose="pointing-right")

sheet.label(30, 470, "正文写一百行，提示词里的这一段也还是这么长。", size=13, tone="grey")
sheet.save("chapters/13-skills/diagram/skill-three-places.svg")
