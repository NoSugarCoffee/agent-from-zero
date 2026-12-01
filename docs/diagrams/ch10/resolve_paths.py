"""Chapter 10: three paths walked through (*Local).resolve in chapters/10-sandbox/env/local.go.

One row per path, one column per step of resolve. The first and last rows are demo calls from part one,
read ../secret.txt and read link; the middle one is a file that does not exist yet, notes.txt,
the README's example for realPath. Paths are written the way the demo prints them: the working
directory is /work and the temp directory above it is /. Cells a path never reaches are dashed.

The accent marks one thing: the step that stops link, where realPath follows the symlink to
/secret.txt and the second inside check finds it outside. Tietou points at it.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch10/resolve_paths.py
"""
from sketch import Sheet

PATH_X, ABS_X, LEX_X, REAL_X, ROOT_X, END_X = 40, 200, 410, 770, 1000, 1210
HEAD_Y = 128
ROWS = {"secret": 236, "notes": 316, "link": 396}
CELL_H = 40

sheet = Sheet(1400, 580, title="三条路径走过 resolve",
              subtitle="按 demo 的写法，工作目录记作 /work，它的上一级记作 /；先看字面，字面在里面的再看解析完符号链接的真实位置")

# Column heads: what each step is called in env/local.go.
sheet.label(PATH_X, HEAD_Y, "模型给的 path", size=14, tone="grey")
sheet.label(ABS_X, HEAD_Y, "接上 l.cwd，再 Clean", size=14, tone="grey")
sheet.code(ABS_X, HEAD_Y + 24, "abs = filepath.Clean(abs)", size=12)
sheet.label(LEX_X, HEAD_Y, "前半段：只看字面", size=14, tone="grey")
sheet.code(LEX_X, HEAD_Y + 24, "!inside(l.cwd, abs) && !inside(l.root, abs)", size=12)
sheet.label(REAL_X, HEAD_Y, "后半段：真实位置", size=14, tone="grey")
sheet.code(REAL_X, HEAD_Y + 24, "real, err := realPath(abs)", size=12)
sheet.label(ROOT_X, HEAD_Y, "真实位置在不在里面", size=14, tone="grey")
sheet.code(ROOT_X, HEAD_Y + 24, "!inside(l.root, real)", size=12)
sheet.label(END_X, HEAD_Y, "resolve 返回", size=14, tone="grey")
sheet.line(PATH_X, HEAD_Y + 44, 1360, HEAD_Y + 44, tone="pencil", weight=1.2)


def cell(x: float, row: str, w: float, kind: str) -> float:
    """A cell box; returns the baseline for its text."""
    y = ROWS[row]
    sheet.box(x, y - 26, w, CELL_H, kind=kind)
    return y


def step(x1: float, x2: float, row: str, tone: str = "pencil") -> None:
    """The arrow from one cell to the next."""
    y = ROWS[row] - 6
    sheet.arrow(x1 + 4, y, x2 - 8, y, tone=tone, weight=1.8 if tone == "accent" else 1.3)


def not_reached(x: float, row: str, w: float) -> None:
    sheet.box(x, ROWS[row] - 26, w, CELL_H, kind="todo")


# Row 1: ../secret.txt is outside by its letters alone.
y = ROWS["secret"]
sheet.code(PATH_X, y, '"../secret.txt"', bold=True)
cell(ABS_X, "secret", 150, "wash")
sheet.code(ABS_X + 12, y, "/secret.txt")
step(PATH_X + 128, ABS_X, "secret")
step(ABS_X + 150, LEX_X, "secret")
sheet.label(LEX_X, y, "在外面，不去碰磁盘", size=14.5, bold=True)
not_reached(REAL_X, "secret", 200)
not_reached(ROOT_X, "secret", 170)
sheet.code(END_X, y, "*OutsideRootError")

# Row 2: notes.txt does not exist yet; realPath resolves /work and appends the rest.
y = ROWS["notes"]
sheet.code(PATH_X, y, '"notes.txt"', bold=True)
cell(ABS_X, "notes", 150, "wash")
sheet.code(ABS_X + 12, y, "/work/notes.txt")
step(PATH_X + 96, ABS_X, "notes")
step(ABS_X + 150, LEX_X, "notes")
sheet.label(LEX_X, y, "在里面，往下走", size=14.5)
step(LEX_X + 120, REAL_X, "notes")
cell(REAL_X, "notes", 200, "wash")
sheet.code(REAL_X + 12, y, "/work/notes.txt")
step(REAL_X + 200, ROOT_X, "notes")
sheet.label(ROOT_X, y, "在里面", size=14.5)
sheet.code(END_X, y, "return real, nil")
sheet.label(REAL_X, y + 36, "还不存在：解析上一级 /work，再接回 notes.txt", size=13, tone="grey")

# Row 3: link is inside by its letters; its real location is not.
y = ROWS["link"]
sheet.code(PATH_X, y, '"link"', bold=True)
cell(ABS_X, "link", 150, "wash")
sheet.code(ABS_X + 12, y, "/work/link")
step(PATH_X + 56, ABS_X, "link")
step(ABS_X + 150, LEX_X, "link")
sheet.label(LEX_X, y, "在里面，往下走", size=14.5)
step(LEX_X + 120, REAL_X, "link")
cell(REAL_X, "link", 200, "accent")
sheet.code(REAL_X + 12, y, "/secret.txt", tone="accent", bold=True)
step(REAL_X + 200, ROOT_X, "link", tone="accent")
sheet.label(ROOT_X, y, "在外面，拒绝", size=14.5, tone="accent", bold=True)
sheet.code(END_X, y, "*OutsideRootError")
sheet.label(REAL_X, y + 36, "EvalSymlinks 顺着链接走到了外面", size=13, tone="accent")

sheet.tietou(REAL_X - 150, ROWS["link"] + 8, 100, pose="pointing-right")

sheet.label(30, 556, "返回的是解析好的 real，读写都打开它：检查的和打开的是同一个字符串。", size=13, tone="grey")
sheet.save("chapters/10-sandbox/diagram/resolve-paths.svg")
