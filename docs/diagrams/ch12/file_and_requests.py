"""Chapter 12: the lines of the session file after one run that fails twice, and what each request carried.

The run is the first part of chapters/12-retry/demo, 429, 503, then an answer, recorded against a local
OpenAI-compatible test server the way TestAgentSessionRetriesWithBackoff in harness/retry_test.go does,
with the demo's error bodies, and a session file instead of the demo's in-memory session. Left, the
session file, one line per row: the header and entry 1 in full, entries 2 to 4 from their start up to
parentId and then their stopReason. Right, on the same rows, the messages array of each of the three
requests, the system prompt left out; a row is filled only where that entry existed when the request
went out. Under each request, what came back and which entry it became.

The accent marks one thing: the answers that ended in "error". They are in the file, and every request
made after them leaves them out. Tietou points at the crosses.

Run from the repository root; <tietou-illustrations> is a clone of
https://github.com/NoSugarCoffee/tietou-illustrations:
    PYTHONPATH=<tietou-illustrations>/skills/tietou-illustrations/scripts python3 docs/diagrams/ch12/file_and_requests.py
"""
from sketch import Sheet

FILE_X = 40
REQUEST_X = [660, 895, 1130]
REQUEST_W = 222
HEAD_Y = 150
TOP, ROW = 196, 44
USER_MESSAGE = '{"role":"user","content":"你好"}'

# (id, parentId as written in the file, stopReason, whether it ended in error)
ENTRIES = [
    ("2", '"1"', "error"),
    ("3", '"2"', "error"),
    ("4", '"3"', "stop"),
]

sheet = Sheet(1500, 620, title="会话文件里的四条，和三次请求各带了哪几条",
              subtitle="demo 第一段：429、503，第三次才答上。左边是写进会话文件的行，右边是每次请求的 messages（省略 system），和文件逐行对齐")


def row_y(entry_id: str) -> float:
    """The baseline of an entry's row; the header takes the row above entry 1."""
    return TOP + int(entry_id) * ROW


sheet.label(FILE_X, HEAD_Y, "会话文件", size=14, tone="grey")
sheet.code(FILE_X, TOP, '{"type":"session","version":1}', size=12, tone="grey")
sheet.code(FILE_X, row_y("1"), '{"type":"message","id":"1","parentId":null,"message":{"role":"user","text":"你好"}}', size=12)
for entry_id, parent, stop in ENTRIES:
    failed = stop == "error"
    sheet.code(FILE_X, row_y(entry_id), [
        (f'{{"type":"message","id":"{entry_id}","parentId":{parent},', "ink", False),
        ("…", "grey", False),
        (f'"stopReason":"{stop}"', "accent" if failed else "ink", True),
        ("…", "grey", False),
    ], size=12)

# What came back from each request, and the entry it was saved as.
RESPONSES = ["openai: HTTP 429: …", "openai: HTTP 503: …", "你好！这次请求成功了。"]
HEADS = ["请求 1", "等 2s，请求 2", "等 4s，请求 3"]
response_y = row_y("4") + 62

for i, x in enumerate(REQUEST_X):
    sheet.label(x, HEAD_Y, HEADS[i], size=14, tone="grey")
    sheet.box(x - 8, row_y("1") - 26, REQUEST_W, ROW * i + 38, kind="plain")
    sheet.code(x, row_y("1"), USER_MESSAGE, size=11)
    # Request i+1 went out after entries 1..i+1 were saved; entries 2..i+1 are the failed answers.
    for skipped in range(2, i + 2):
        y = row_y(str(skipped))
        sheet.mark(x + 10, y - 4, "cross")
        sheet.label(x + 28, y, "跳过", size=13.5, tone="accent", bold=True)
    sheet.arrow(x + 40, row_y("4") + 18, x + 40, response_y - 22, tone="ink", weight=1.3)
    sheet.code(x, response_y, RESPONSES[i], size=11.5, tone="grey" if i < 2 else "ink")
    sheet.label(x, response_y + 26, f"存成第 {i + 2} 条", size=13, tone="grey")

sheet.tietou(1362, row_y("2") - 40, 112, pose="pointing-left")

bottom = response_y + 82
sheet.label(FILE_X, bottom, "两条以 error 结束的回答都写进了文件，路径是 用户、出错、出错、回答", size=14.5, tone="accent", bold=True)
sheet.label(FILE_X, bottom + 26, "发请求时模型层跳过它们：三次请求带的都只有这一句「你好」", size=14)
sheet.save("chapters/12-retry/diagram/file-and-requests.svg")
