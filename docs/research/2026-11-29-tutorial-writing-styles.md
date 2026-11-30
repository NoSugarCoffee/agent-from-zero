# “从零构建”类教程的写法：十五个来源的一手阅读记录

这份文件回答一个问题：写得好的“从零构建”教程，作者在页面上到底做了什么。它给改写本教程各章的人用。每条发现都写成可以照做的样子：第一屏放什么，新术语出现前的那句话怎么写，代码块多大，读者什么时候运行、运行后看到什么。

最后一节拿第 1 章（`chapters/01-messages/README.md`）的八段原文对照这些做法。那一章的行文被否决，理由是“太干了”和“读不懂”。

## 0. 怎么读这份文件

**来源都是一手的。** 每个来源都是 2026-11-29 用 `curl` 抓下页面、转成文本后读的。没读的部分明确写出，没有凭记忆补。

**每条发现前有一个标记：**

| 标记 | 含义 |
| --- | --- |
| 【原文】 | 逐字引用，或页面上直接看得到的事实（标题、图片、代码块说明文字） |
| 【计数】 | 用脚本在下载的页面上数出来的数字。它属于“原文”一类，单列是为了说明数字的来历 |
| 【自述】 | 作者谈自己的写法 |
| 【推断】 | 我的判断 |

**引文的写法。** 英文引文用直引号 `"…"` 或引用块，保留原文的拼写错误。中文来源的引文用「…」。第 1 章的引文只放在引用块里（那一章自己用「」做强调）。引文里的 `[...]` 是我省略的部分。

**出处。** 第 2 节每个小节的标题下给出 URL，该小节的所有条目都出自这个 URL，另有出处的条目会单独给链接。第 4 节以后提到来源时都带链接。

**计数方法。** “代码块行数”是页面里每个 `<pre>` 块的行数，命令输出也算一个块。“正文词数”是去掉代码块后的英文词数。“句长”是中文正文按 `。！？` 切开后每句的汉字数，表格不计。

## 1. 来源清单和阅读范围

| 编号 | 来源 | 读了多少 | 类型 |
| --- | --- | --- | --- |
| S1 | Thorsten Ball, [How to Build an Agent][Ball] | 全文 | 跟着敲的教程，Go |
| S2 | Bob Nystrom, Crafting Interpreters [第 4 章 Scanning][Nystrom] | 整章 | 书的一章 |
| S2m | Bob Nystrom, [Crafting “Crafting Interpreters”][NystromM] | 全文 | 作者自述写法 |
| S3 | Thomas Ptacek, [You Should Write An Agent][Ptacek] | 全文 | 劝说文，带一段小构建 |
| S4 | Mario Zechner, [What I learned building an opinionated and minimal coding agent][Zechner] | 全文 | 设计回顾，不是跟着敲的教程 |
| S5 | snaptoken, Build Your Own Text Editor [第 2 章 Entering raw mode][Kilo] | 整章 | 跟着敲的教程，C |
| S6 | cstack, Let's Build a Simple Database [Part 1][Cstack] | 全文 | 跟着敲的教程，C |
| S7 | Philipp Oppermann, [A Minimal Rust Kernel][PhilOpp] | 全文 | 跟着敲的教程，Rust |
| S8 | Chris James, Learn Go with Tests [Hello, World][Quii] | 整章 | 跟着敲的教程，Go |
| S9 | Julia Evans, [Behind "Hello World" on Linux][EvansHello] | 全文 | 讲解文 |
| S9m | Julia Evans, [Patterns in confusing explanations][EvansConfusing] 和 [Write good examples by starting with real code][EvansExamples] | 两篇全文 | 作者自述写法 |
| S10 | Dan Abramov, [A Complete Guide to useEffect][Abramov] | 前半篇逐句读（到 “Don’t Lie to React About Dependencies” 一节开头），后半篇只读了全部标题、图片说明和最后两节 | 讲解文 |
| S11 | Sam Rose, [Load Balancing][Rose] | 文字全文。页面上的交互模拟没有运行，只在 HTML 里看到它们的位置和 `description` 属性 | 可视化讲解 |
| S12 | Beej's Guide to Network Programming：[第 1 章][BeejIntro]、[第 2 章][BeejSocket] 全文，[第 5 章][BeejSyscalls] 读了 5.1 到 5.3 | 见左 | 指南 |
| S13 | 阮一峰，[Server-Sent Events 教程][Ruan] | 全文 | 中文原生，参考式教程 |
| S14 | 《动手学深度学习》中文版 [3.2 线性回归的从零开始实现][D2L]，另读了[前言][D2LPreface]的“关于本书”部分 | 整节 | 中文，译自英文版 |
| S15 | 廖雪峰，Git 教程 [版本回退][Liao] | 整节 | 中文原生，跟着敲的教程 |

**URL 的变动。** Ball 的文章从 `ampcode.com/how-to-build-an-agent` 跳转到了 `ampcode.com/notes/how-to-build-an-agent`。Beej 的指南读的是分页版（`/html/split/`）。

**没有抓取失败的来源。** 没读的只有两处：Abramov 的后半篇正文和 Beej 第 5 章 5.4 以后。

**关于来源选择的三点说明。**

1. S14 不是中文原生文本。【原文】它的[首页][D2LIndex]有一节标题是「中文版译者」。所以第 6 节只把它当作“译文读起来什么样”的证据。
2. S15 用来补一个空缺：S13 是参考式的（列 API 和字段），S14 是译文，两篇都不能说明中文原生的、一步一步带读者操作的教程怎么写。
3. S4 和 S3 不是分步教程。S4 整篇在讲设计取舍，适合对照我们的“对照 pi”一节，不适合对照分步讲解。

## 2. 逐个来源

每个来源按同样的八项记录：第一屏、术语怎么出场、代码、语气、“为什么”放哪、图、篇章形状、省略和推迟。

### S1 Ball：How to Build an Agent

<https://ampcode.com/notes/how-to-build-an-agent>

和我们的题目最接近：Go，从零写一个会调用工具的 agent。

**1. 第一屏**

【原文】

> It’s not that hard to build a fully functioning, code-editing agent. It seems like it would be. When you look at an agent editing files, running commands, wriggling itself out of errors, retrying different strategies - it seems like there has to be a secret behind it. There isn’t. It’s an LLM, a loop, and enough tokens. [...] You can do it in less than 400 lines of code, most of which is boilerplate. I’m going to show you how, right now. We’re going to write some code together and go from zero lines of code to “oh wow, this is… a game changer.”

- 【推断】讲解开始前它做了四件事：说出读者心里的误解（“一定有秘密”），否定它，给一个带数字的承诺（不到 400 行），要求读者动手并说明理由。
- 【原文】要求动手的理由是让读者亲身感受代码量："I need you to feel how little code it is and I want you to see this with your own eyes in your own terminal in your own folders."
- 【原文】前置条件只有两条：Go，和一个 API key。然后是小标题 "Pencils out!"，四条 shell 命令。
- 【计数】第一个代码块之前的正文约 240 词。

**2. 术语怎么出场**

- 【原文】“agent”。读者先写出聊天循环并运行，和模型聊了两轮，然后才是定义："Okay, let’s move on, because the nicknames suck and this is not an agent yet. What’s an agent? Here’s my definition: an LLM with access to tools, giving it the ability to modify something outside the context window."
- 【原文】“tool”。先替读者发问，再用大白话说机制，再给一个生活比方："An LLM with access to tools? What’s a tool? The basic idea is this: you send a prompt to the model that says it should reply in a certain way if it wants to use “a tool”." 比方是："Imagine you’re talking to a friend and you tell them: “in the following conversation, wink if you want me to raise my arm”."
- 【原文】接着不改一行代码，在已经跑起来的聊天程序里手工演一遍（让模型回复 `get_weather(Munich)`，人来回答天气）："We can already try it without changing any of our code." 之后才介绍厂商的工具 API。
- 【原文】“stateless”。读者先看到模型记得上一轮的名字，然后才点破："Notice how we kept the same conversation going over multiple turns. [...] The server — Anthropic’s server — is stateless. It only sees what’s in the `conversation` slice."
- 【推断】三处都是先让读者看见现象，再给名字。“眨眼”这个比方后面反复当把手用，例如 "When Claude winks, we ignore it."

**3. 代码**

- 【计数】22 个代码块，行数中位数 16.5，最大 68，超过 30 行的有 6 个。是这批来源里代码块最大的。
- 【原文】每个代码块第一行是注释 `// main.go`。改动处用注释标出：`// And here:`、`// Add this:`、`// [... previous code ...]`。
- 【原文】大块代码之后告诉读者哪部分才重要："Squint and you’ll see that it’s 90% boilerplate and 10% that matter:"
- 【计数】全文有 11 段 `$ go run main.go` 的终端对话记录和 3 段 `$ node …` 的运行输出。每加一个能力就跑一次，输出原样贴出。
- 【原文】故意先给不完整的代码。骨架代码之后："Yes, this doesn’t compile yet." 工具定义好但还没有执行逻辑时，先让读者运行，看到模型说“我来读一下”然后什么都没发生："Wait, what? Ho, ho, ho, it wants to use the tool! [...] The problem is that we don’t listen! When Claude winks, we ignore it. We need to fix that." 然后整段替换 `Run` 方法。
- 【原文】用累计行数当进度条："90 lines"，"We’re at around 190 lines of code now. Let that sink in."，"300 lines of code and three tools"。
- 【原文】不讲的语言细节直接说不讲："There’s a bunch of type shenanigans going on and I’m not too good in Go-with-generics yet so I’m not going to try to explain `anthropic.String` and `ToolUnionParam` to you."

**4. 语气**

- 【原文】人称是 I、we、you 混用。句子短，多反问。有粗口。
- 【原文】三句有代表性的："It’s not a lot, is it?"；"Let’s take a deep breath and say it together. Ready? Here we go: holy shit."；"(Yes, there is a loop in a loop, but it doesn’t matter.)"

**5. “为什么”放哪**

- 【原文】放在代码后面，一小段，并且说明这只是一种选择："One thing to note: we return a list of strings and we denote directories with a trailing slash. That’s not required, it’s just something I just decided to do. There’s no fixed format."
- 【原文】选择的标准一句话说完："Here, we just want to create a small `list_files` tool and the easiest option wins."
- 【推断】没有边栏，没有单独的“设计讨论”一节，也不比较没选的方案。

**6. 图**

- 【计数】0 张。
- 【推断】11 段终端对话记录起了截图的作用：读者看到的是程序真实跑出来的样子。

**7. 篇章形状**

- 【原文】标题："Pencils out!"，"A First Tool"，"The `read_file` tool"，"The `list_files` tool"，"Let it `edit_file`"，"Isn’t this amazing?"
- 【计数】正文约 4,300 词（含终端对话记录，不含代码块）。
- 【原文】结尾没有回顾清单，没有练习，是一段感想，最后一句："That’s why we think everything’s changing."

**8. 省略和推迟**

- 【原文】"There’s a thousand optimizations we could (and probably should) make if this were a serious effort, but since I just want to show you what’s in the wizard’s hat, this is fine."
- 【原文】解释不精确时当场承认："(Of course that’s not precisely what’s going on, but it’s good enough an explanation for now.)"
- 【原文】结尾列出没做的东西："Sure, integrating it into your editor, tweaking the system prompt, giving it the right feedback at the right time, a nice UI around it, better tooling around the tools, support for multiple agents, and so on"

### S2 Nystrom：Crafting Interpreters 第 4 章 Scanning

<https://craftinginterpreters.com/scanning.html>

**1. 第一屏**

【原文】先是一句题词，然后：

> The first step in any compiler or interpreter is scanning. The scanner takes in raw source code as a series of characters and groups it into a series of chunks we call tokens. These are the meaningful “words” and “punctuation” that make up the language’s grammar.

隔一个边注后：

> Scanning is a good starting point for us too because the code isn’t very hard—pretty much a `switch` statement with delusions of grandeur. It will help us warm up before we tackle some of the more interesting material later. By the end of this chapter, we’ll have a full-featured, fast scanner that can take any string of Lox source code and produce the tokens that we’ll feed into the parser in the next chapter.

- 【推断】三件事：用日常词（“单词”“标点”）说这一步做什么；告诉读者不难，顺带一个玩笑；承诺本章结束时手里有什么。没有全书地图，没有文件清单。
- 【原文】第三段就开始写第一个文件。

**2. 术语怎么出场**

- 【原文】“lexeme”。先给一行代码 `var language = "lox";`，再对比“有意义”和“没意义”的字符串："That three-character sequence “v-a-r” means something. But if we yank three letters out of the middle of `language`, like “g-u-a”, those don’t mean anything on their own." 然后才命名："Each of these blobs of characters is called a lexeme." 命名之后紧跟一张图，把那行代码切成五块。
- 【原文】“lookahead”。先给 `peek()` 的四行代码，再用读者已经认识的函数作比，最后命名："It’s sort of like `advance()`, but doesn’t consume the character. This is called lookahead."
- 【原文】“maximal munch”。先写一段错的做法（用 `match('r')` 认 `or` 关键字），再让它出错："Consider what would happen if a user named a variable `orchid`. The scanner would see the first two letters, `or`, and immediately emit an `or` keyword token. This gets us to an important principle called maximal munch."
- 【推断】固定句式是“东西在前，`This is called X` 在后”。命名前常用一个口语词垫一下（“blobs of characters”）。

**3. 代码**

- 【计数】带位置说明的代码片段 33 个，行数中位数 8，最大 22。
- 【原文】每个片段有一行位置说明，形式是“文件，位置”："lox/Scanner.java, add after scanTokens()"，"lox/Scanner.java, in scanToken()"，"lox/Lox.java, create new file"，"lox/Scanner.java, in scanToken(), replace 1 line"。插入类的片段前后各带一两行已有代码作定位。
- 【计数】33 个里 4 个是新建文件，16 个是 “add after”，13 个是 “in …”，其中 2 个是替换。
- 【原文】本章明确叫读者动手的只有两处。开头："Stick that in a text file, and go get your IDE or Makefile or whatever set up. I’ll be right here when you’re ready. Good? OK!" 结尾："Fire up the REPL and type in some valid and invalid code. Does it produce the tokens you expect?" 两处都没有贴输出。
- 【原文】主程序一开始就能打印结果，为的是随时看得见进展："It’s not super useful yet since we haven’t written the interpreter, but baby steps, you know? Right now, it prints out the tokens our forthcoming scanner will emit so that we can see if we’re making progress."
- 【原文】错的做法（`case 'o':` 那段）没有位置说明，读者不会把它敲进文件。

**4. 语气**

- 【原文】主语多是 we（作者和读者一起）。作者自己的决定用 I。
- 【原文】三句有代表性的："It keeps doing that, eating characters and occasionally, uh, excreting tokens, until it reaches the end of the input."；"Syntax error Whac-A-Mole is no fun."；"In your own interpreters, please do as I say and not as I do."
- 【推断】句子长短交替。玩笑多数放在边注里，正文里的玩笑通常同时是一个记忆点。

**5. “为什么”放哪**

三层，正文始终走构建这一条路：

- 【原文】正文里，紧跟代码的一句话："That isn’t strictly needed, but it makes our parser a little cleaner."
- 【计数】边注，本章 19 条。【原文】边注装的是历史、没选的方案和作者的坦白，例如："I could have made `peek()` take a parameter for the number of characters ahead to look instead of defining two functions, but that would allow arbitrarily far lookahead. Providing these two functions makes it clearer to a reader of the code that our scanner looks ahead at most two characters."
- 【原文】章末的 "Design Note: Implicit Semicolons"，讨论和本章代码无关的语言设计问题。

**6. 图**

- 【计数】2 张，都是手绘。
- 【原文】第一张把例子那行代码切成 lexeme，图的说明文字是 `'var', 'language', '=', 'lox', ';'`。第二张是一条鳄鱼吃字符，边注写 "Lexical analygator."
- 【推断】第一张让“切在哪”一眼可见，文字要说五遍边界。第二张不承载信息，是个玩笑。

**7. 篇章形状**

- 【原文】标题："The Interpreter Framework"，"Lexemes and Tokens"，"Regular Languages and Expressions"，"The Scanner Class"，"Recognizing Lexemes"，"Longer Lexemes"，"Reserved Words and Identifiers"。
- 【计数】正文约 5,750 词。七个带编号的小节。
- 【原文】结尾三段式：一句收束（"And with that, we now have a complete scanner for the entire Lox lexical grammar."）加动手提示，然后是 "Challenges"（4 题），然后是 Design Note。

**8. 省略和推迟**

- 【原文】"I’d love to implement something like that in this book but the honest truth is that it’s a lot of grungy string manipulation code. Very useful for users, but not super fun to read in a book and not very technically interesting. So we’ll stick with just a line number."
- 【原文】"It pains me to gloss over the theory so much [...] But the honest truth is other books cover this better than I could."
- 【原文】预告而不展开："Wondering why `/` isn’t in here? Don’t worry, we’ll get to it."

### S3 Ptacek：You Should Write An Agent

<https://fly.io/blog/everyone-write-an-agent/>

一篇劝说文，前三分之一是一段小构建。

**1. 第一屏**

【原文】

> Some concepts are easy to grasp in the abstract. Boiling water: apply heat and wait. Others you really need to try. You only think you understand how a bicycle works, until you learn to ride one.

- 【推断】用一对生活里的例子（烧水和骑车）立起全文的论点：agent 属于要亲手试的那一类。
- 【原文】进入代码前明说跳过定义："I’m about to rob you of a dopaminergic experience, because agents are so simple we might as well just jump into the code. I’m not even going to bother explaining what an agent is."
- 【计数】第一个代码块之前约 250 词。

**2. 术语怎么出场**

- 【原文】“context window”。先给 13 行代码，里面有一个叫 `context` 的 Python 列表，然后："Already we’re seeing important things. For one, the dreaded “context window” is just a list of strings."
- 【原文】“agent”。读者看完能运行的聊天循环后才出现定义，并且指出现在只满足一半："An According To Simon “agent” is (1) an LLM running in a loop that (2) uses tools. We’ve only satisfied one predicate."
- 【原文】“sub-agents”。用前面已经写出的东西来说："you can see now how trivial they are to implement: just a new context array, another `call` to the model."
- 【推断】每个听起来吓人的词都被还原成读者刚看过的那几行代码里的一个东西。

**3. 代码**

- 【计数】8 个代码块（5 个代码，3 个输出），行数中位数 11，最大 28。
- 【原文】不说代码放哪个文件。改动靠注释和一句话："noting that only 3 of these functions are new; the last is re-included only because I added a single clause to it"，代码里有 `# now takes an arg`、`# new code: resolve tool calls`。
- 【原文】每段代码后问一句 "Did it work?"，下面贴输出。全文两次。
- 【原文】第二次运行后只加一行日志，再贴一次输出，让读者看见模型自己发起了三次 `ping`。然后："Did you notice where I wrote the loop in this agent to go find and ping multiple Google properties? Yeah, neither did I."

**4. 语气**

- 【原文】I 和 you。短句，粗口，自嘲。
- 【原文】三句："This is fucking nuts. Do you see how nuts this is?"；"Your wackiest idea will probably (1) work and (2) take 30 minutes to code."；"It’s programming."

**5. “为什么”放哪**

- 【原文】构建完之后，用几节议论文字讲取舍，结论是试了才知道："You don’t know what works best until you try to write the agent."
- 【计数】页面右侧有 6 条边注，装俏皮话和旁白。

**6. 图**

- 【计数】1 张题图，装饰用。没有示意图。

**7. 篇章形状**

- 【原文】只有四个小标题："It’s Incredibly Easy"，"Real-World Agents"，"Context Engineering Is Real"，"Nobody Knows Anything Yet And It Rules"。
- 【计数】正文约 1,900 词。页面自己标的阅读时间是 13 分钟。
- 【原文】结尾回到开头的骑车比方："Get on this bike and push the pedals."

**8. 省略和推迟**

- 【原文】"Clearly, this is a toy example. But hold on: what’s it missing?"
- 【原文】"Security for LLMs is complicated and I’m not pretending otherwise."

### S4 Zechner：What I learned building an opinionated and minimal coding agent

<https://mariozechner.at/posts/2025-11-30-pi-coding-agent/>

pi 是我们的参考实现。这篇是设计回顾：读者不跟着敲，作者逐项说明做了什么、没做什么、为什么。

**1. 第一屏**

【原文】标题下是一张终端截图和目录，然后：

> In the past three years, I've been using LLMs for assisted coding. If you read this, you probably went through the same evolution: from copying and pasting code into ChatGPT, to Copilot auto-completions (which never worked for me), to Cursor, and finally the new breed of coding agent harnesses like Claude Code, Codex, Amp, Droid, and opencode that became our daily drivers in 2025.

- 【原文】第二段说痛处："Over the past few months, Claude Code has turned into a spaceship with 80% of functionality I have no use for. [...] I hate that. Also, it flickers."
- 【推断】讲任何设计之前，先讲个人经历和不满，把读者拉到同一边（“你大概也是这么过来的”）。
- 【原文】四个包各用一句话列出，然后一句总原则："My philosophy in all of this was: if I don't need it, it won't be built."

**2. 术语怎么出场**

- 【原文】首次使用时在括号里解释："take ownership of the terminal viewport (the portion of the terminal contents you can actually see) and treat it like a pixel buffer"。
- 【原文】先描述做法，再起名，再点出谁在用："I call these full screen TUIs. Amp and opencode use this approach."
- 【原文】自己起的名字就说是自己起的："Then it only redraws what changed, using a method I call differential rendering. I'm very bad with names, and this likely has an official name."

**3. 代码**

- 【计数】10 个代码块，行数中位数 19，最大 36。
- 【原文】代码是 API 用法示例和原样贴出的实物。系统提示词全文贴出，前后各一句："Here's the system prompt:" 和 "That's it."
- 【推断】没有位置说明，没有运行指令，因为不是跟着敲的教程。

**4. 语气**

- 【原文】通篇 I。有立场，有粗口，会自嘲。
- 【原文】三句："I hate that. Also, it flickers."；"Special shout out to Google who to this date seem to not support tool call streaming which is extremely Google."；"I'm not claiming my solutions are the best, but they've been working pretty well throughout various agentic and non-agentic LLM projects."

**5. “为什么”放哪**

“为什么”就是正文。

- 【原文】每个取舍一节，小标题直接是决定："No built-in to-dos"，"No plan mode"，"No MCP support"。
- 【原文】每节的顺序是：不做什么，为什么，改用什么。例如："pi does not and will not support built-in to-dos. In my experience, to-do lists generally confuse models more than they help." 接着给出替代做法（一个 `TODO.md` 文件的全文）。
- 【原文】理由带数字："Popular MCP servers like Playwright MCP (21 tools, 13.7k tokens) or Chrome DevTools MCP (26 tools, 18k tokens) dump their entire tool descriptions into your context on every session."
- 【原文】用自问自答引出代价："How wasteful is this approach?"

**6. 图**

- 【计数】5 张图（1 张题图截图，1 张运行截图，3 张基准测试结果图），3 段录屏，1 个页内演示（HTML 里是一个模拟终端的区块）。
- 【原文】这个演示出现在算法文字之前："Here's a simplified demo that illustrates what exactly gets redrawn."
- 【推断】录屏的用处是证明：文字说“可以这样用”，录屏让读者看到它确实这样跑。

**7. 篇章形状**

- 【原文】标题："There. Are. Four. Ligh... APIs"，"Two kinds of TUIs"，"Minimal system prompt"，"YOLO by default"，"No built-in to-dos"，"No sub-agents"。
- 【计数】正文约 5,900 词。
- 【原文】结尾是 "In summary"：现状、还想加什么、欢迎 fork。

**8. 省略和推迟**

- 【原文】"I'm not going to bore you with the API specifics of this package. You can read it all in the README.md. Instead, I want to document the problems I ran into while creating a unified LLM API and how I resolved them."
- 【原文】简化时当场承认："It's not exactly that simple, but you get the idea."

### S5 snaptoken：Build Your Own Text Editor 第 2 章

<https://viewsourcecode.org/snaptoken/kilo/02.enteringRawMode.html>

**1. 第一屏**

【原文】整个开头只有一句目标和一句阅读约定，然后直接是代码：

> Let’s try and read keypresses from the user. (The lines you need to add are highlighted and marked with arrows.)

**2. 术语怎么出场**

- 【原文】“canonical mode”。读者先运行了程序，然后正文从读者刚做的事说起："When you run `./kilo`, your terminal gets hooked up to the standard input, and so your keyboard input gets read into the `c` variable. However, by default your terminal starts in canonical mode, also called cooked mode. In this mode, keyboard input is only sent to your program when the user presses Enter."
- 【原文】“escape sequence”。先让读者运行一个打印按键字节的程序，自己去按方向键，再给名字："Arrow keys, Page Up, Page Down, Home, and End all input 3 or 4 bytes to the terminal: `27`, `'['`, and then one or two other characters. This is known as an escape sequence."
- 【推断】第二个例子里，名字出现时读者已经在自己的终端上见过它。

**3. 代码**

- 【计数】本章 17 步（Step 3 到 Step 19）。每一步高亮的新增或修改行（含空行），中位数是 2 行。各步分别是 3, 1, 11, 9, 1, 9, 1, 1, 1, 1, 1, 2, 2, 6, 4, 6, 4。
- 【原文】每一步显示整个文件，没变的函数折叠成 `{ … }`。块的抬头是文件名、步骤号和步骤名。
- 【原文】每一步下面有一个状态标记："compiles"，或者 "compiles, but with no observable effects"。【计数】17 步里有 3 步是后者。
- 【原文】每一步之后说运行时该看到什么："Now the program will quit as soon as you press q."，"If you run the program now, you’ll see that the newline characters we’re printing are only moving the cursor down, and not to the left side of the screen."
- 【原文】新出现的符号用一句话交代来历。【计数】这种 “comes from” 句子本章有 16 处。例如："`ICANON` comes from `<termios.h>`."
- 【原文】专门写一个只用来观察的临时程序："This is a very useful program. It shows us how various keypresses translate into the bytes we read."
- 【原文】上一步留下的毛病明说，下一步修："We’ll fix this whole problem in the next step."

**4. 语气**

- 【原文】we 和 you。平实，几乎不开玩笑。不确定的地方直说。
- 【原文】三句："Let’s be nice to the user and restore their terminal’s original attributes when our program exits."；"Ctrl-A is `1`, Ctrl-B is `2`, Ctrl-C is… oh, that terminates the program, right."；"So that’s confusing."

**5. “为什么”放哪**

- 【原文】每步之后一段，就地说完。历史背景一句话带过："This originates in the days when you might want to pause the transmission of data to let a device like a printer catch up."
- 【推断】不讨论没选的方案。

**6. 图**

- 【计数】0 张。

**7. 篇章形状**

- 【原文】标题都是动作："Press q to quit?"，"Turn off echoing"，"Disable raw mode at exit"，"Turn off canonical mode"，"Display keypresses"，"Fix Ctrl-M"。
- 【计数】正文约 3,150 词，14 个小节，平均每节两百多词。
- 【原文】结尾只有一句预告："In the next chapter, we’ll do some more low-level terminal input/output handling, and use that to draw to the screen and allow the user to move the cursor around."

**8. 省略和推迟**

- 【原文】"Raw mode is achieved by turning off a great many flags in the terminal, which we will do gradually over the course of this chapter."
- 【原文】没有可见效果的步骤事先说明："This step probably won’t have any observable effect for you, because these flags are either already turned off, or they don’t really apply to modern terminal emulators."

### S6 cstack：Let's Build a Simple Database, Part 1

<https://cstack.github.io/db_tutorial/parts/part1.html>

这批构建教程里篇幅最短、行文手法最少的一篇。可取的是开头和结尾。

**1. 第一屏**

【原文】

> As a web developer, I use relational databases every day at my job, but they’re a black box to me. Some questions I have:

后面是七个问题，例如 "What format is data saved in? (in memory and on disk)"，"How does rolling back a transaction work?"，然后："In other words, how does a database work?"

- 【推断】作者以学习者的身份出场，用一串读者自己也答不上来的问题说明为什么要做这件事。

**2. 术语怎么出场**

- 【原文】架构部分是名字在前：先放一张 sqlite 的架构图，再逐个说组件。难词用括号解释："the output is sqlite virtual machine bytecode (essentially a compiled program that can operate on the database)"。
- 【原文】“REPL” 是和实物一起出现的：先是这句 "Sqlite starts a read-execute-print loop when you start it from the command line:"，紧跟一段真实的 `sqlite3` 会话。
- 【推断】架构那一段一口气引入 tokenizer、parser、code generator、virtual machine、B-tree、pager、os interface 七个名字，读者此时都还没见过。这是本批来源里少见的“先给全图”的做法。

**3. 代码**

- 【计数】10 个代码块，行数中位数 8，最大 55（最大的是文末的完整程序）。
- 【原文】先给目标程序的真实会话，再写 `main`，再逐个补 `main` 调用的函数。
- 【原文】全文只运行一次，在最后："Let’s try it out!" 下面贴会话记录。
- 【原文】文末给完整代码："Meanwhile, here’s the entire program from this part:"

**4. 语气**

- 【原文】I（学习者）和 we。平实。
- 【原文】三句："The entire database is stored in a single file!"；"A journey of a thousand miles begins with a single step, so let’s start with something a little more straightforward: the REPL."；"Alright, we’ve got a working REPL."

**5. “为什么”放哪**

- 【原文】只有一处，说为什么照着 sqlite 做："It’s modeled off sqlite because it is designed to be small with fewer features than MySQL or PostgreSQL, so I have a better hope of understanding it."

**6. 图**

- 【计数】1 张，借用 sqlite 文档的架构图。
- 【推断】它是整个系列的地图。

**7. 篇章形状**

- 【原文】只有三个标题："Part 1 - Introduction and Setting up the REPL"，"Sqlite"，"Making a Simple REPL"。
- 【计数】正文约 770 词。
- 【原文】结尾是一句预告加完整代码。

**8. 省略和推迟**

- 【原文】"In this tutorial, I’m not going to support multiple platforms."
- 【原文】"(More on that in a minute)"

### S7 Oppermann：A Minimal Rust Kernel

<https://os.phil-opp.com/minimal-rust-kernel/>

**1. 第一屏**

【原文】

> In this post, we create a minimal 64-bit Rust kernel for the x86 architecture. We build upon the freestanding Rust binary from the previous post to create a bootable disk image that prints something to the screen.

- 【推断】两句话说完：本篇做出什么，接着上一篇的什么，最后在屏幕上看到什么。
- 【原文】接着是 "The Boot Process" 一节的背景知识，之后才有代码。

**2. 术语怎么出场**

- 【原文】描述在前，名字在后："the CPU is put into a 16-bit compatibility mode called real mode before booting so that archaic bootloaders from the 1980s would still work."
- 【原文】名字在前，但同一句里拆开讲，下一句给实例："The target is described by a so-called target triple, which describes the CPU architecture, the vendor, the operating system, and the ABI. For example, the `x86_64-unknown-linux-gnu` target triple describes a system with an `x86_64` CPU, no clear vendor, and a Linux operating system with the GNU ABI."
- 【原文】只需要知道一句话的概念，给一句话，深入的另给链接："we have to disable a certain stack pointer optimization called the “red zone”, because it would cause stack corruption otherwise. For more information, see our separate post about disabling the red zone."

**3. 代码**

- 【计数】23 个代码块，行数中位数 4，最大 19。
- 【原文】位置写在代码块第一行的注释里：`// src/main.rs`，`# in .cargo/config.toml`，`# in Cargo.toml`。
- 【原文】配置文件是一个字段一个字段加的，每加一两行就解释这一两行，最后在 "Putting it Together" 给出完整文件。
- 【原文】构建命令和它的报错一起贴出，报错引出下一节。第一次："It fails! The error tells us that custom JSON target specifications are an unstable feature that requires explicit opt-in." 第二次："It still fails, but with a new error."
- 【原文】最后一次运行贴的是 QEMU 窗口的截图："We see that our “Hello World!” is visible on the screen."

**4. 语气**

- 【原文】we。正式但友好，不开玩笑。
- 【原文】三句："It fails!"；"It still fails, but with a new error."；"I want to emphasize that this is not the way we want to do things in Rust!"

**5. “为什么”放哪**

- 【原文】每一行配置之后立刻给理由，以 "The reason is that" 起头，例如："The reason is that the kernel needs to restore all registers to their original state before continuing an interrupted program."
- 【原文】没选的方案点名并列出缺点（GRUB 和 Multiboot，四条），一句话收尾："Because of these drawbacks, we decided to not use GRUB or the Multiboot standard."
- 【推断】更深的“为什么”一律链接到单独的文章。

**6. 图**

- 【计数】2 张。
- 【原文】一张是 VGA 文本模式的字符表（图的说明文字是 "screen output for common ASCII characters"），一张是 QEMU 截图。
- 【推断】截图是结果的证明：读者拿自己的窗口和它比。

**7. 篇章形状**

- 【原文】标题："The Boot Process"，"A Minimal Kernel"，"Target Specification"，"Building our Kernel"，"Printing to Screen"，"Running our Kernel"，"What’s next?"
- 【计数】正文约 4,200 词。
- 【原文】结尾是两句预告。

**8. 省略和推迟**

- 【原文】"Therefore, we don’t cover bootloader creation in this post and instead provide a tool named bootimage that automatically prepends a bootloader to your kernel."
- 【原文】只给这一步够用的那一点："For printing “Hello World!”, we just need to know that the buffer is located at address `0xb8000` and that each character cell consists of an ASCII byte and a color byte."

### S8 Chris James：Learn Go with Tests, Hello, World

<https://quii.gitbook.io/learn-go-with-tests/go-fundamentals/hello-world>

抓下来的页面把代码块排在了正文之后，下面的先后顺序是按代码块出现的次序对回正文的。

**1. 第一屏**

- 【原文】第一句："It is traditional for your first program in a new language to be Hello, World"。然后两步操作、7 行代码，接着："To run it, type `go run hello.go`."
- 【计数】读者在前 60 词之内就运行了第一个程序。

**2. 术语怎么出场**

- 【原文】报错在前，名字在后。先贴出 `go: cannot find main module; see 'go help modules'`，然后："What's the problem? In a word, modules"。
- 【原文】代码在前，名字在后："Here, we are introducing another tool in our testing arsenal: subtests."
- 【原文】用到才教："There's not a lot to refactor here, but we can introduce another language feature, constants."
- 【原文】提前冒出来的词，告诉读者现在不用懂：

> (don't worry if words like "interface" mean nothing to you right now, it will be covered later)

**3. 代码**

- 【计数】27 个代码块，行数中位数 6，最大 28。
- 【原文】位置写在正文里："Now create a new file called `hello_test.go`"，"Edit the `Hello` function to accept an argument of type string"。
- 【计数】叫读者运行测试的句子有 13 处。
- 【原文】编译错误和测试失败原样贴出，并说明怎么读："In this case the compiler is telling you what you need to do to continue."
- 【原文】先写后改是方法本身。第一轮先写代码后写测试，并说明这是例外："In the last example, we wrote the test after the code had been written so that you could get an example of how to write a test and declare a function. From this point on, we will be writing tests first."
- 【原文】不懂的地方叫读者自己弄坏了看："If you still don't understand, comment it out, make a test fail and observe the test output."

**4. 语气**

- 【原文】you 和 we，多祈使句。
- 【原文】三句："Goodness me, we have more requirements."；"Remember not to cheat! Test first."；"Who knew you could get so much out of `Hello, world`?"

**5. “为什么”放哪**

- 【原文】放在专门的短节里，例如 "Discipline" 一节："Seeing the test fail is an important check because it also lets you see what the error message looks like."

**6. 图**

- 【计数】0 张。

**7. 篇章形状**

- 【原文】标题："How it works"，"How to test"，"Hello, YOU"，"Hello, world... again"，"Keep going! More requirements"，"one...last...refactor?"，"Wrapping up"。
- 【计数】正文约 3,100 词。
- 【原文】结尾 "Wrapping up" 是一份清单，列出读者现在应该懂的语法点和 TDD 的三步。

**8. 省略和推迟**

- 【原文】"We will later explore the difference between methods and functions."
- 【原文】只给当前够用的解释：

> For now, it's enough to know that your `t` of type `*testing.T` is your "hook" into the testing framework so you can do things like `t.Fail()` when you want to fail.

### S9 Evans：Behind "Hello World" on Linux

<https://jvns.ca/blog/2023/08/03/behind--hello-world/>

**1. 第一屏**

【原文】

> Today I was thinking about – what happens when you run a simple “Hello World” Python program on Linux, like this one?

后面是一行代码 `print("hello world")` 和两行命令行输出，然后：

> But behind the scenes, there’s a lot more going on. I’ll describe some of what happens, and (much much more importantly!) explain some tools you can use to see what’s going on behind the scenes yourself.

- 【推断】一个小到不能再小的具体例子，一个问题，一个承诺：读者能亲手验证。然后是十个步骤的目录。

**2. 术语怎么出场**

- 【原文】“magic number”。读者先看到十六进制输出里的 `.ELF`，然后："This file starts with `ELF`, which is a “magic number”, or a byte sequence that tells us that this is an ELF file."
- 【原文】“dynamic linker”。先看到 `readelf` 输出里那一行路径，然后："it’s telling the kernel to run `/lib64/ld-linux-x86-64.so.2` to start this program. This is called the dynamic linker and we’ll talk about it next"。
- 【原文】“inode”。先替读者问，再答："Now you might be wondering – Julia, what is `stat` doing? Well, when your OS opens a file, it’s split into 2 steps."

**3. 代码**

- 【计数】25 个代码块，行数中位数 5，最大 14。几乎全是命令和它的真实输出。
- 【计数】固定的提示语 "See for yourself" 出现 10 次，每次后面跟一条读者可以照敲的命令。
- 【原文】输出长的时候告诉读者只看哪一处："This all looks a bit intimidating at first, but the part I want you to pay attention to is `openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libpthread.so.0"`."
- 【原文】预料到读者那边跑不通，给备用办法："(if this doesn’t work for you, instead try `strace -o out bash`, and then `grep stat out`."

**4. 语气**

- 【原文】I 和 you。多感叹号。不懂的地方直说。
- 【原文】三句："Neat! There’s our inode!"；"I have no idea how `debugfs` is figuring out the location of the inode for that filename, but we’re going to leave that alone."；"I’m honestly still a little confused about dynamic linking. Some things I know:"

**5. “为什么”放哪**

- 【原文】用读者的口气提问，再回答："You might be wondering – why does it matter that Python calls the libc `write` and then libc calls the `write` system call?"
- 【原文】岔开的内容用标题标明是岔路："an aside on magic numbers"，"a little detour into stdout and terminals"。

**6. 图**

- 【计数】0 张。

**7. 篇章形状**

- 【原文】主线的标题是带编号的完整句子，读标题就能复述过程："2: The shell figures out the full path to `python3`"，"4: Time to fork"，"5: The shell calls `execve`"，"7: find the interpreter"，"10: write a string"。
- 【计数】正文约 3,000 词。
- 【原文】结尾是 "that’s all for now!"，然后列出她自己还没弄明白的东西和延伸阅读。

**8. 省略和推迟**

- 【原文】"I won’t talk about the Python-specific parts at all – just what happens when you run any dynamically linked executable."
- 【原文】"Okay, that’s enough about dynamic linking."

### S10 Abramov：A Complete Guide to useEffect

<https://overreacted.io/a-complete-guide-to-useeffect/>

只逐句读了前半篇。下面的引文都出自读过的部分；涉及后半篇的条目注明了依据。

**1. 第一屏**

【原文】

> You wrote a few components with Hooks. Maybe even a small app. You’re mostly satisfied. You’re comfortable with the API and picked up a few tricks along the way. You even made some custom Hooks to extract repetitive logic (300 lines gone!) and showed it off to your colleagues. “Great job”, they said.

> But sometimes when you `useEffect`, the pieces don’t quite fit together. You have a nagging feeling that you’re missing something.

- 【推断】用第二人称画出读者现在的处境，再把困惑写成读者自己会问的五个问题（每个前面有一个 🤔）。
- 【原文】承诺："This deep dive will make the answers to these questions look obvious to you."
- 【原文】老实交代篇幅，并给赶时间的人一个出口："It’s also really long. It’s like a mini-book. That’s just my preferred format. But I wrote a TLDR just below if you’re in a rush or don’t really care."

**2. 术语怎么出场**

- 【原文】“capture”。先给一个带三秒延迟弹窗的计数器，列出三步操作，问读者："What do you expect the alert to show?" 隔一行 "spoilers ahead" 后给答案，然后才出现这个词："The alert will “capture” the state at the time I clicked the button."
- 【原文】“deps”。先说明 React 没法比较两个函数，再引出："This is why if you want to avoid re-running effects unnecessarily, you can provide a dependency array (also known as “deps”) argument to `useEffect`:"
- 【原文】核心说法用加引号的日常动词，而不是术语：“sees”、“belongs”、“remembers”。例如："each render “sees” its own `count` value that’s isolated between renders."

**3. 代码**

- 【计数】全文 62 个代码块，行数中位数 14，最大 38。
- 【原文】同一个组件按“第一次渲染、点击之后、再点击之后”印三遍，把变量换成当时的值（`const count = 0; // Returned by useState()`）。
- 【推断】这是把“时间上的先后”摊开成“页面上的并排”。读者不用在脑子里模拟。
- 【原文】错的理解先写出来，随即标明是错的："(This is not quite the case.)" 以及 "It’s easy to make the mistake of thinking that this class implementation is equivalent:"
- 【原文】不要求读者跟着敲，但要求先猜再看："Go ahead and try it yourself!"

**4. 语气**

- 【原文】you、we、I 混用。会有一个词的段落。有流行文化的梗。
- 【原文】三句："Nope."；"This was supposed to be a post about effects but we still haven’t talked about effects yet!"；"Kingdoms will rise and turn into ashes, the Sun will shed its outer layers to be a white dwarf, and the last civilization will end."

**5. “为什么”放哪**

- 【推断】全文的主体就是“为什么”（一个心智模型）。
- 【原文】不严谨之处放进括号或 “Side note”，并说明为什么先这么讲："Strictly saying, they’re not (in order to allow Hook composition without clumsy syntax or runtime overhead). But in the mental model we’re building up, effect functions belong to a particular render in the same way that event handlers do."
- 【原文】先后顺序写成角色对话："React: Give me the UI when the state is `0`."

**6. 图**

- 【计数】12 张。按图的说明文字分：2 张玩笑图（Yoda、《黑客帝国》），4 张演示录屏，5 张示意图（gif），1 张 lint 规则的录屏。后 6 张在我没逐句读的后半篇，只看了说明文字。
- 【原文】录屏的说明文字就是结论，例如 "Screen recording of 5, 5, 5, 5, 5 logged in order"。
- 【推断】录屏给“先猜再看”提供答案：读者看到真的打印了什么。

**7. 篇章形状**

- 【原文】标题是完整的论断："Each Render Has Its Own Props and State"，"Each Render Has Its Own Event Handlers"，"Each Render Has Its Own Effects"，"Swimming Against the Tide"，"Synchronization, Not Lifecycle"，"Don’t Lie to React About Dependencies"。
- 【计数】正文约 7,900 词。
- 【原文】结尾回到开头的问题："Now that you know pretty much everything I know about using effects, check out the TLDR in the beginning. Does it make sense?"

**8. 省略和推迟**

- 【原文】"(There are ways to implement the other behavior too but I’ll be focusing on the default case for now. When building a mental model, it’s important that we distinguish the “path of least resistance” from the opt-in escape hatches.)"

### S11 Sam Rose：Load Balancing

<https://samwho.dev/load-balancing/>

只读了文字。交互模拟没有运行；下面关于模拟的条目依据的是 HTML 里的元素和它们的 `description` 属性。

**1. 第一屏**

【原文】

> Past a certain point, web applications outgrow a single server deployment. Companies either want to increase their availability, scalability, or both! To do this, they deploy their application across multiple servers with a load balancer in front to distribute incoming requests.

- 【原文】然后一句话划范围，一句话说路线："We'll start from the bottom and work our way up to modern load balancing algorithms."
- 【原文】第一个场景是能想到的最简单的情况，带具体数字："I'm going to send the server 1 request per second (rps), and each request takes the server half a second to process."

**2. 术语怎么出场**

- 【原文】“round robin”。读者先看到两台服务器轮流收请求的模拟，然后：

> The way our load balancer is behaving here, sending a request to each server in turn, is called "round robin" load balancing.

- 【原文】“least connections”。先叫读者看："Watch this next simulation for a little while and see how well it distributes requests." 模拟之后才是：

> This is an algorithm called "least connections".

- 【原文】拗口的名字先承认拗口，再拆开，每一截用大白话说：

> It doesn't use an average latency, it uses an "exponentially weighted moving average" (EWMA), which just means more recent data gets a higher weight.

**3. 代码**

- 【计数】0 个代码块。
- 【原文】“运行”换成了操作模拟："When you're ready, press play."
- 【原文】每个模拟只比上一个改一个条件。模拟的 `description` 属性依次是："One server processing one request per second with no queue."，"One server receiving three requests per second; overlapping requests are dropped."，"Round robin across two equal servers at three requests per second, preventing overload."
- 【原文】模拟之后的段落说读者应该已经看到了什么："Did you notice that the leftmost server stops receiving requests?"
- 【原文】作者承认演示是调过的："I set the parameters for this simulation very carefully in order to show you something."

**4. 语气**

- 【原文】we、I、you。平静，很少开玩笑。
- 【原文】三句："No more dropped requests!"；"But what if I told you we could do even better, and with a simpler algorithm?"；"It's a mouthful, isn't it?"

**5. “为什么”放哪**

- 【原文】取舍紧跟在让读者看到它的那个模拟后面："Queues help us deal with uncertainty, but it's a trade-off. We will drop fewer requests, but at the cost of some requests having a higher latency."
- 【原文】算法之间的比较用实测图表，不用论述："I ran 3 simulations with identical parameters for 60 seconds and took a variety of measurements every second."

**6. 图**

- 【计数】15 个交互模拟（含文末的 Playground），7 张图表，1 个可拖动的 EWMA 演示，1 个题头元素（`<s-load-balancing-hero>`）。没有 `<img>` 插图。
- 【计数】正文里的 load balancer、requests、server、dropped 等词每次出现都包在一个自定义标签 `<t->` 里。
- 【推断】这个标签多半是把正文里的名词和模拟里的图形用同一种颜色或样式对上。我没有渲染页面，这一点没有验证。
- 【推断】模拟展示的是“随时间变化的行为”（排队、丢弃、失衡），这是文字只能断言、不能呈现的东西。

**7. 篇章形状**

- 【原文】标题："Visualising the problem"，"When round robin doesn't cut it"，"Improving on round robin"，"Moving away from round robin"，"Optimizing for latency"，"One last algorithm"。
- 【计数】正文约 3,100 词。
- 【推断】节奏是固定的：两到四句话，一个模拟，再两到四句话。
- 【原文】结尾是结论、一段免责说明，和一个所有参数都能调的 Playground："To round this out, I leave you with a version of the simulation that lets you tweak most of the parameters in real time. Have fun!"

**8. 省略和推迟**

- 【原文】"My simulations here ignore some real life constraints (server slow start, network latency), and are set up to display specific properties of each algorithm."

### S12 Beej's Guide to Network Programming

第 1 章 <https://beej.us/guide/bgnet/html/split/intro.html>，第 2 章 <https://beej.us/guide/bgnet/html/split/what-is-a-socket.html>，第 5 章 <https://beej.us/guide/bgnet/html/split/system-calls-or-bust.html>（读了 5.1 到 5.3）。

**1. 第一屏**

【原文】全书开头：

> Hey! Socket programming got you down? Is this stuff just a little too difficult to figure out from the `man` pages? You want to do cool Internet programming, but you don’t have time to wade through a gob of `struct`s trying to figure out if you have to call `bind()` before you `connect()`, etc., etc.

> Well, guess what! I’ve already done this nasty business, and I’m dying to share the information with everyone!

- 【推断】痛处说得很具体（`bind()` 和 `connect()` 谁先谁后），然后许诺。

【原文】第 2 章开头先给一句定义，马上替读者喊出 “What?”，再拆开讲：

> You hear talk of “sockets” all the time, and perhaps you are wondering just what they are exactly. Well, they’re this: a way to speak to other programs using standard Unix file descriptors.

> What?

**2. 术语怎么出场**

- 【原文】名字在前，下一句就是一句大白话定义："A file descriptor is simply an integer associated with an open file."
- 【原文】定义之后给一个小到能心算的例子："Stream sockets are reliable two-way connected communication streams. If you output two items into the socket in the order “1, 2”, they will arrive in the order “1, 2” at the opposite end."
- 【原文】再接读者用过的东西："What uses stream sockets? Well, you may have heard of the `telnet` or `ssh` applications, yes?"
- 【原文】缩写放在括号里，跟在人话后面："the recipient has to send back a packet that says, “I got it!” (an “ACK” packet)"。
- 【推断】Beej 不是“先看见再命名”，而是“名字出现后，同一段里给完大白话、小例子和熟悉的实例”。术语不会单独站着。

**3. 代码**

- 【计数】第 5 章 26 个代码块，行数中位数 4.5，最大 63（最大的是完整程序 `showip.c`）。
- 【原文】每个系统调用的讲法固定：函数原型，逐个参数一句话，带行尾注释的调用片段（例如 `// fill in my IP for me`），有时再给完整程序和运行结果（"Sample run! Everyone loves screenshots:"）。
- 【原文】小节的顺序就是调用的顺序："I’ve tried to lay out the system calls in the following sections in exactly (approximately) the same order that you’ll need to call them in your programs."
- 【原文】旧写法照样给，但在代码里标明：`// !!! THIS IS THE OLD WAY !!!`

**4. 语气**

- 【原文】I 和 you。非常口语，玩笑密集，替读者把话说出来。
- 【计数】第 2 章约 1,700 词里有 20 个问号。
- 【原文】三句："“Where do I get this file descriptor for network communication, Mr. Smarty-Pants?” is probably the last question on your mind right now, but I’m going to answer it anyway"；"Why would you use an unreliable underlying protocol? Two reasons: speed and speed."；"Whew. That’s a bit to absorb in one chunk. Let’s have an example"

**5. “为什么”放哪**

- 【原文】写成问答，就地回答："Why are they connectionless? Well, basically, it’s because you don’t have to maintain an open connection as you do with stream sockets."
- 【原文】历史放进一小段，开头标明："A tiny bit of history:"

**6. 图**

- 【计数】第 2 章 1 张，标题是 "Data Encapsulation."，画的是一层套一层的协议头。第 5 章读过的部分 0 张。
- 【推断】“套”是空间关系，画出来比说出来省事。

**7. 篇章形状**

- 【原文】标题："What is a socket?"，"Two Types of Internet Sockets"，"Low level Nonsense and Network Theory"，"`getaddrinfo()`—Prepare to launch!"，"`socket()`—Get the File Descriptor!"，"`bind()`—What port am I on?"
- 【原文】小节结尾常是一句拉着读者往下读的话："Keep reading!"，以及 "Fine, fine, fine, but what good is this socket? The answer is that it’s really no good by itself, and you need to read on and make more system calls for it to make any sense."
- 【推断】没有回顾，没有练习。

**8. 省略和推迟**

- 【原文】全书定位："This document has been written as a tutorial, not a complete reference."
- 【原文】可以跳过的小节事先说："Practically, you can probably skip this section. It’s good background, however."
- 【原文】省掉的东西集中声明一次："(Please note that for brevity, many code snippets below do not include necessary error checking."

### S13 阮一峰：Server-Sent Events 教程

<https://www.ruanyifeng.com/blog/2017/05/server-sent_events.html>

参考式教程：按“本质、特点、客户端 API、服务器实现、实例”排列，不是带着读者一步步做。读它是为了看中文句子怎么承载技术内容。

**1. 第一屏**

- 【原文】全文开头只有两句：「服务器向浏览器推送信息，除了 WebSocket，还有一种方法：Server-Sent Events（以下简称 SSE）。本文介绍它的用法。」
- 【推断】第一句用读者已经知道的东西（WebSocket）给新东西定位，第二句划范围。

**2. 术语怎么出场**

- 【原文】中文名在前，英文放括号：「有一种变通方法，就是服务器向客户端声明，接下来要发送的是流信息（streaming）。」
- 【原文】紧接着用「也就是说」换一种说法，再给生活里的例子，再用一句话点出本质：「也就是说，发送的不是一次性的数据包，而是一个数据流，会连续不断地发送过来。这时，客户端不会关闭连接，会一直等着服务器发过来的新的数据流，视频播放就是这样的例子。本质上，这种通信就是以流信息的方式，完成一次用时很长的下载。」
- 【原文】生词在同一句里就解释掉：「因为它是全双工通道，可以双向通信；SSE 是单向通道，只能服务器向浏览器发送，因为流信息本质上就是下载。」

**3. 代码**

- 【计数】21 个代码块，行数中位数 3，最大 26。
- 【原文】每个代码块前一句话说它是什么（「下面的代码可以检测浏览器是否支持 SSE。」），后一句话以「上面代码中」起头做解释（「上面代码中，事件对象的`data`属性就是服务器端传回的数据（文本格式）。」）。
- 【原文】全文只在最后运行一次，没有贴输出：「请将上面的代码保存为`server.js`，然后执行下面的命令。」

**4. 语气**

- 【计数】正文里「我们」0 次，「你」0 次，问号 0 个。句长中位数 19 个汉字。
- 【原文】三句：「严格地说，HTTP 协议无法做到服务器主动推送信息。」；「因此，两者各有特点，适合不同的场合。」；「下面是一个例子。」
- 【推断】没有人称，没有玩笑。靠的是短的陈述句和连接词（但是、因此、也就是说、这时）。

**5. “为什么”放哪**

- 【原文】只有「二、SSE 的特点」一节拿 WebSocket 作比较，列了五条。其余：无。

**6. 图**

- 【计数】2 张：一张题图，一张在 SSE 和 WebSocket 的比较处。

**7. 篇章形状**

- 【原文】标题：「一、SSE 的本质」「二、SSE 的特点」「三、客户端 API」「四、服务器实现」「五、Node 服务器实例」。
- 【计数】正文约 1,500 个汉字。
- 【原文】结尾是参考链接和「（完）」。

**8. 省略和推迟**

- 无。

### S14 《动手学深度学习》中文版 3.2 节

<https://zh.d2l.ai/chapter_linear-networks/linear-regression-scratch.html>

中文版是译文（见第 1 节）。结构值得看，句子是“译文读起来什么样”的样本。

**1. 第一屏**

- 【原文】「在了解线性回归的关键思想之后，我们可以开始通过代码来动手实现线性回归了。 在这一节中，我们将从零开始实现整个方法， 包括数据流水线、模型、损失函数和小批量随机梯度下降优化器。」
- 【原文】接着说为什么要从零写：「虽然现代的深度学习框架几乎可以自动化地进行所有这些工作，但从零开始实现可以确保我们真正知道自己在做什么。」
- 【推断】三件事：接上一节，列出本节要做的四样东西，说明为什么不用现成的。

**2. 术语怎么出场**

- 【原文】中文名在前，英文放括号，出现在一个正在描述它的句子里：「在每个迭代周期（epoch）中，我们使用`data_iter`函数遍历整个数据集」。
- 【原文】先有两个具体的旋钮，再给类别名：「这里的迭代周期个数`num_epochs`和学习率`lr`都是超参数，分别设为3和0.03。」

**3. 代码**

- 【计数】每个框架页签下的代码块 1 到 15 行，中位数 4。
- 【原文】固定节奏是：定义一个小函数，立刻用它算一个小例子并打印，再说该注意什么。例如打印一个样本后：「注意，`features`中的每一行都包含一个二维数据样本， `labels`中的每一行都包含一维标签值（一个标量）。」
- 【原文】只为教学写的代码明说：「上面实现的迭代对教学来说很好，但它的执行效率很低，可能会在实际问题上陷入麻烦。」
- 【原文】结尾有一步验证，而且能验证是事先安排好的：「因为我们使用的是自己合成的数据集，所以我们知道真正的参数是什么。」

**4. 语气**

- 【计数】本节「我们」58 次，「你」0 次。句长中位数 28 个汉字。
- 【原文】三句：「因为手动计算梯度很枯燥而且容易出错，所以没有人会手动计算梯度。」；「理解这段代码至关重要，因为从事深度学习后， 相同的训练过程几乎一遍又一遍地出现。」；「设置超参数很棘手，需要通过反复试验进行调整。」
- 【推断】没有玩笑。连接词带着英文的影子：「回想一下」「幸运的是」「为了简单起见」。

**5. “为什么”放哪**

- 【原文】就地一句，用“因为……所以”的句式：「因为我们计算的损失是一个批量样本的总和，所以我们用批量大小（`batch_size`） 来规范化步长，这样步长大小就不会取决于我们对批量大小的选择。」

**6. 图**

- 【计数】每个页签 1 张散点图，是代码的输出。
- 【原文】图前一句说看什么：「通过生成第二个特征`features[:, 1]`和`labels`的散点图， 可以直观观察到两者之间的线性关系。」

**7. 篇章形状**

- 【原文】标题：「生成数据集」「读取数据集」「初始化模型参数」「定义模型」「定义损失函数」「定义优化算法」「训练」「小结」「练习」。
- 【计数】正文约 2,400 个汉字。
- 【原文】结尾是「小结」（2 条）和「练习」（7 题）。

**8. 省略和推迟**

- 【原文】「我们现在忽略这些细节，以后会在 11节中详细介绍。」
- 【原文】「在之后的章节中，我们会充分利用深度学习框架的优势，介绍更简洁的实现方式。」

### S15 廖雪峰：Git 教程，版本回退

<https://liaoxuefeng.com/books/git/time-travel/reset/index.html>

中文原生，带读者一条命令一条命令地做。

**1. 第一屏**

- 【原文】第一句从读者已经会的东西说起，同一句里就布置了下一步操作：「现在，你已经学会了修改文件，然后把修改提交到Git版本库，现在，再练习一次，修改readme.txt文件如下：」
- 【推断】没有概述。读者在第一屏就动手。

**2. 术语怎么出场**

- 【原文】`commit`。读者先提交了两次，然后是一个生活里的比方，再是一个中文日常词（快照），最后才是 Git 的叫法：「就好比玩RPG游戏时，每通过一关就会自动把游戏状态存盘」；「每当你觉得文件修改到一定程度的时候，就可以“保存一个快照”，这个快照在Git中被称为`commit`。」
- 【原文】`commit id`。指着读者屏幕上的东西说它叫什么，括号里给中文：「你看到的一大串类似`1094adb...`的是`commit id`（版本号）」。
- 【原文】`HEAD`。先说需要什么，再给名字：「首先，Git必须知道当前版本是哪个版本，在Git中，用`HEAD`表示当前版本」。

**3. 代码**

- 【计数】15 个代码块，行数中位数 3，最大 18。全部是命令和它的真实输出。
- 【原文】每次运行后有一句反应：「果然被还原了。」
- 【原文】先让读者掉进坑里。回退之后再看日志，最新的提交不见了：「最新的那个版本`append GPL`已经看不到了！好比你从21世纪坐时光穿梭机来到了19世纪，想再回去已经回不去了，肿么办？」然后才给办法。
- 【原文】预料到读者屏幕上的内容和作者的不一样：「你看到的`commit id`和我的肯定不一样，以你自己的为准。」

**4. 语气**

- 【计数】「你」19 次，「我们」10 次，问号 6 个。句长中位数 34 个汉字。
- 【原文】三句：「果然，我胡汉三又回来了。」；「在Git中，总是有后悔药可以吃的。」；「当然往上100个版本写100个`^`比较容易数不过来，所以写成`HEAD~100`。」
- 【推断】句子是说话的句子：用逗号一路接下去，夹着「当然了」「好了」「果然」「不过且慢」这样的口头语。玩笑用的是中文读者自己的梗（电影台词、后悔药、网络用语）。

**5. “为什么”放哪**

- 【原文】自问自答，就地说完：「为什么`commit id`需要用这么一大串数字表示呢？因为Git是分布式的版本控制系统，后面我们还要研究多人在同一个版本库里工作，如果大家都用1，2，3……作为版本号，那肯定就冲突了。」

**6. 图**

- 【计数】1 张截图（图形工具里的提交时间线），2 幅用字符画的示意图，1 段视频。
- 【原文】两幅字符画是同一张图的前后两个状态，中间只隔一句「改为指向`add distributed`：」。
- 【推断】前后两幅并排，读者自己能看出只有 `HEAD` 这个指针动了。

**7. 篇章形状**

- 【原文】只有两个标题：「版本回退」和「小结」。
- 【计数】正文约 1,400 个汉字。
- 【原文】结尾的小结有三条，每条是一个命令加什么时候用它，例如：「要重返未来，用`git reflog`查看命令历史，以便确定要回到未来的哪个版本。」

**8. 省略和推迟**

- 【原文】先用着，以后再讲：「`--hard`参数有啥意义？」，简单说了三个参数的区别之后是「现在，先放心使用`--hard`。」

## 3. 作者谈自己的写法

### Nystrom

<https://journal.stuffwithstuff.com/2020/04/05/crafting-crafting-interpreters/>

- 【自述】全书的目标是让读者觉得里面没有魔法，办法是书里出现每一行代码："My main overarching goal of the book is to pass on that feeling, to get readers to understand there’s no magic in there and nothing keeping them out. To nail that conceit, I wanted to include every single line of code used by the interpreters in the book. No parser generators, nothing left as an exercise for the reader."
- 【自述】每章结束时程序必须能运行，并且用工具保证："I wanted a hard guarantee that at the end of each chapter, you had a program that you could type in, compile, run, and do something with. I knew I wouldn’t be able to verify this manually, so it was time to create some tools."
- 【自述】不让读者等很久才能运行："I didn’t want readers to have to slog through ten chapters before they could even run `main()`."
- 【自述】代码片段不是手抄进书稿的，是从真实源码里按标记抽出来的；构建脚本再把每一章“读者到此为止见过的代码”拼成一个独立的程序去编译和测试："it produces a separate interpreter, one for each chapter, containing only the code that readers have seen so far."
- 【自述】先把全部代码和章节划分定下来，再动笔写字："I didn’t want to put down any prose until I knew the code was solid."
- 【自述】为了讲解顺序，可以改被讲的东西本身。函数要靠递归来展示，递归要有控制流，控制流要有输出才看得出走了哪条分支，输出又要函数，成了环。他的解法："Sometimes I had to change the language itself to break cycles. The above example is why Lox has a built in print statement instead of a print function."
- 【自述】划分章节的标准："each chapter had a reasonably coherent concept and a roughly similar amount of code."
- 【自述】替换已有代码的情况尽量少："Some changes don’t just add code to the interpreter. I try to minimize it, but often you need to replace some existing code."
- 【自述】静态类型是给读者看的："People reading code in a book don’t get the luxury of seeing the code in a debugger where they can see what values are in various variables. Static type annotations in the code help."
- 【自述】插图的理由："I wanted even more illustrations for this book to make the concepts less abstract, less opaque. Unlike a videogame, you can’t see a garbage collector doing its thing. Visual metaphors really help."
- 【自述】手绘的理由："I liked the hand-drawn look. It furthered my meta-goal of making the material more approachable, more human."
- 【自述】图分两种："There are two kinds of illustrations in the books: diagram-like ones that show meaningful information, and drawings that are for metaphors or just to be silly jokes."
- 【自述】每章的写作流程，包括朗读一遍："For each chapter, I wrote an outline and then a first draft. I did an editing pass over that to fix all the major problems. Then a second pass where I read the whole chapter out loud to fix cadence and other stuff."
- 【自述】每章上线后留一天修读者发现的问题："I posted each chapter online, and then spent a day fixing bugs that readers noticed."

### Evans

<https://jvns.ca/blog/confusing-explanations/>

她列了 13 种让讲解难懂的写法，每种配一个替代做法。和我们最相关的：

- 【自述】一次引入太多概念。她举的例子是一段讲链接器的话，一段里有五个概念，评语是 "It’s too much!"。替代做法的小标题是 "instead: give each concept some space to breathe"。
- 【自述】读不懂时该怪谁："“oh, I’m not confused by this explanation because I’m stupid, I’m confused because it’s introduced 6 new-to-me concepts and it hasn’t explained what any of them is yet!”"
- 【自述】从抽象开始。替代做法是 "instead: start out concrete"，她自己的例子："I start out by relating signals to the reader’s experience (“have you used `kill`? you’ve used signals!”) before explaining how they work."
- 【自述】对读者的预期前后不一。她的例子是教程解释了 for 循环，随后却默认读者懂 malloc。替代做法："instead: pick 1 specific person and write for them!"
- 【自述】比方拉得太长。替代做法："I prefer to explain the analogy in one or two sentences to make a specific point and then leave the analogy behind."
- 【自述】给干巴巴的讲解配俏皮插图。替代做法："instead: make the design reflect the style of the explanation"。她同时说干的写法本身没有错："On the other hand, dry explanations are useful too! Nobody expects the Intel instruction-set reference to be light reading!"
- 【自述】没有意义的术语。替代做法："A lot of the time I find I can communicate what I need to without using any jargon at all!"
- 【自述】没有依据的断言。替代做法是给一个读者能自己跑的例子："This example program lets the reader actually run that program themselves and verify that it doesn’t compile if they want – they don’t have to take my word for it!"
- 【自述】讲错的做法却不说它是错的。四个替代做法里的第一个："Frame the “wrong” thing as an experiment (“what if we try doing it X way?”)"。总的要求："Talking about mistakes is very important, just say up front that the thing is a mistake!"
- 【自述】只讲“是什么”不讲“为什么”："But as a reader, I find that a weak “why” is much better than no “why”."
- 【自述】找不了解这个概念的人试读："So running an explanation by a few people who don’t already know the concept helps to catch incorrect assumptions I’ve made."

<https://jvns.ca/blog/2021/07/08/writing-great-examples/>

- 【自述】例子从真实代码里来："The basic idea here is to start with real code that you wrote and then remove irrelevant details to make it into a self-contained example instead of coming up with examples out of thin air."
- 【自述】值得花时间："But I think it’s worth it to take the time to make examples really clear and minimal – if hundreds of people are reading your example, you’re saving them all so much time!"

### 《动手学深度学习》前言

<https://zh.d2l.ai/chapter_preface/index.html>

- 【自述】概念在用到的那一刻才教：「在这本书中，我们将适时教授大部分概念。」
- 【自述】先让读者尝到做成的滋味：「我们希望你在思考更深奥的概率分布之前，先体会一下训练模型的满足感。」
- 【自述】一节一个能跑的例子：「坚持“一个工作例子一节”的策略有一个很大的好处：这使你可以通过利用我们的代码尽可能轻松地启动你自己的研究项目。」
- 【自述】先给工具，后补解释，并承认这要读者先信一回：「例如，在充分解释随机梯度下降为什么有用或为什么有效之前，我们可以使用它。这有助于给从业者提供快速解决问题所需的弹药，同时需要读者相信我们的一些决定。」
- 【自述】同一个东西讲两遍，一遍从零写，一遍用现成的：「我们通常会提供两个版本的示例：一个是我们从零开始实现一切，仅依赖张量操作和自动微分；另一个是更实际的示例，我们使用深度学习框架的高级API编写简洁的代码。」

## 4. 多数来源共有的做法

每条分三部分：照着做的指令；哪些来源这样做（引文见第 2 节对应小节）；作者给过理由的，列出理由。

### 做法 1：第一屏给一个理由和一个终点，不给全图

**指令。** 开头 60 到 250 个英文词（中文两三句到一小段）之内做三件事里的至少两件：说出读者的痛处或误解；承诺读完手里有什么（最好带数字或能看见的结果）；给出第一个能看、能跑的东西。然后直接开始。不列全书各层，不列本章文件。

**来源。**

- [Ball] 先否定“一定有秘密”，再承诺不到 400 行。（S1 第 1 项）
- [Beej][BeejIntro] 的痛处具体到 `bind()` 和 `connect()` 的先后。（S12 第 1 项）
- [Abramov] 和 [cstack][Cstack] 把困惑写成读者自己的问题，分别是五个和七个。（S10、S6 第 1 项）
- [Nystrom] 承诺本章结束时有一个完整的扫描器。（S2 第 1 项）
- [Kilo] 一句话后就是代码；[Quii] 前 60 词内读者已经运行了程序。（S5、S8 第 1 项）
- [Evans][EvansHello] 用一行程序和一个问题开头。（S9 第 1 项）
- [Oppermann][PhilOpp] 用两句话说本篇做出什么、屏幕上会看到什么。（S7 第 1 项）
- 【推断】例外是 [cstack][Cstack]：问题清单之后放了一张七个组件的架构图。但那是读者天天在用的 sqlite 的图，而且紧接着的代码只碰其中最简单的一块。

**理由。**

- 【自述】[Evans][EvansConfusing]："instead: start out concrete"。
- 【原文】[Ptacek]："agents are so simple we might as well just jump into the code."
- 【自述】[D2L 前言][D2LPreface]：「我们希望你在思考更深奥的概率分布之前，先体会一下训练模型的满足感。」

### 做法 2：术语不单独出场

**指令。** 新术语出现时，读者要么已经看见了它指的东西，要么在同一句或下一句里拿到一句大白话。两种句式：

- 先看后叫：例子或输出在前，然后一句 “This is called X”。
- 先叫马上解释：名字后面紧跟一句不含其他术语的定义，再跟一个小到能心算的例子或读者用过的东西。

一段里只立一个新名字。

**来源。**

- 先看后叫：[Nystrom]（lexeme、lookahead、maximal munch），[Rose]（round robin、least connections），[Ball]（agent、tool），[Ptacek]（context window），[Kilo]（escape sequence），[Evans][EvansHello]（magic number、dynamic linker），[廖雪峰][Liao]（commit），[Abramov]（capture）。
- 先叫马上解释：[Beej][BeejSocket]（file descriptor、stream sockets），[Oppermann][PhilOpp]（target triple），[阮一峰][Ruan]（流信息、全双工通道），[Zechner]（viewport）。
- 【推断】先看后叫的来源更多，而且集中在跟着敲的教程里，因为那里读者手边正好有刚跑出来的东西可指。

**理由。**

- 【自述】[Evans][EvansConfusing]："instead: give each concept some space to breathe"。
- 【自述】[Evans][EvansConfusing] 说术语可以少用："A lot of the time I find I can communicate what I need to without using any jargon at all!"

### 做法 3：小步，改完就跑，跑完看输出

**指令。** 每加一个能力就让读者运行一次。运行之后贴出真实输出，并用一两句话说该看哪里、它说明什么。读者那边可能不一样的地方事先说。

**来源。**

- [Kilo]：17 步，每步改动中位数 2 行，每步有编译状态，每步之后说运行时会看到什么。（S5 第 3 项）
- [Quii]：13 处叫读者跑测试，编译错误原样贴出。（S8 第 3 项）
- [Ball]：11 段运行记录。（S1 第 3 项）
- [Evans][EvansHello]：10 处 “See for yourself”。（S9 第 3 项）
- [Oppermann][PhilOpp]：构建命令连同报错。（S7 第 3 项）
- [D2L]：每个代码格后面是它的输出。（S14 第 3 项）
- [廖雪峰][Liao]：每条命令带输出和一句反应。（S15 第 3 项）
- [Rose]：每个模拟只比上一个改一个条件。（S11 第 3 项）
- 【推断】例外是 [Nystrom]：一章只在开头和结尾各叫读者动手一次。他靠工具保证每章结束时程序能跑，章内靠“主程序先打印 token”让进展看得见。[cstack][Cstack] 和[阮一峰][Ruan]只在最后运行一次。

**理由。**

- 【自述】[Nystrom][NystromM]："I didn’t want readers to have to slog through ten chapters before they could even run `main()`."
- 【自述】[Evans][EvansConfusing]："they don’t have to take my word for it!"
- 【原文】[Quii]："Seeing the test fail is an important check because it also lets you see what the error message looks like."
- 【原文】[Ball]："I need you to feel how little code it is and I want you to see this with your own eyes in your own terminal in your own folders."

### 做法 4：让问题先发生，再给解法

**指令。** 要引入一个机制，先让读者在自己手里的程序上看到缺了它会怎样：一条报错，一段不对的输出，一个没反应的程序。然后才写解法。先写出来的错做法要当场标明是试验或是错的。

**来源。**

- [Ball]：工具定义了但没人执行，运行后模型说要读文件，然后什么都没发生。（S1 第 3 项）
- [Oppermann][PhilOpp]："It fails!" 两次，每次的报错引出下一节。（S7 第 3 项）
- [Quii]：编译器的报错就是下一步该做什么。（S8 第 3 项）
- [Kilo]：程序退出后终端不回显了，下一步修。（S5 第 3 项）
- [Nystrom]：`orchid` 被错认成 `or`。（S2 第 2 项）
- [Abramov]：类组件版本打印出 5, 5, 5, 5, 5。（S10 第 6 项）
- [Rose]：每秒 3 个请求时开始丢请求，再加第二台服务器。（S11 第 3 项）
- [廖雪峰][Liao]：回退后最新的提交看不到了。（S15 第 3 项）

**理由。**

- 【自述】[Evans][EvansConfusing]："Frame the “wrong” thing as an experiment (“what if we try doing it X way?”)"；"Talking about mistakes is very important, just say up front that the thing is a mistake!"

### 做法 5：代码块小，说清放哪，前后各有一句话

**指令。** 一个代码块控制在十行上下。每块说明它进哪个文件的哪个位置。块前一句说接下来要做成什么，块后一句说该注意哪一行。超过三十行的块，后面要告诉读者哪部分是主体、哪部分是样板。

**来源。**

| 来源 | 代码块行数中位数 | 最大 | 位置怎么说 |
| --- | --- | --- | --- |
| [Kilo] | 每步改 2 行 | 11 | 抬头写文件名和步骤号，改动行高亮 |
| [阮一峰][Ruan] | 3 | 26 | 无（参考式） |
| [廖雪峰][Liao] | 3 | 18 | 全是命令 |
| [Oppermann][PhilOpp] | 4 | 19 | 块内第一行注释写路径 |
| [Beej][BeejSyscalls] | 4.5 | 63 | 片段不写；完整程序给文件名 |
| [Evans][EvansHello] | 5 | 14 | 全是命令 |
| [Quii] | 6 | 28 | 正文里写文件名 |
| [Nystrom] | 8 | 22 | 每块一行“文件，位置” |
| [Ptacek] | 11 | 28 | 无；用注释标改动 |
| [Abramov] | 14 | 38 | 无（不跟着敲） |
| [Ball] | 16.5 | 68 | 每块第一行 `// main.go`，注释标改动 |

- 【计数】表里的数字见第 2 节各来源的第 3 项。
- 【原文】块大的 [Ball] 会补一句哪部分重要："Squint and you’ll see that it’s 90% boilerplate and 10% that matter:"
- 【原文】前后各一句的固定句式，[阮一峰][Ruan]最整齐：前面一句以「下面的代码」起头，后面一句以「上面代码中」起头。

**理由。**

- 【自述】[Nystrom][NystromM] 说明了为什么每一行都要出现在书里："nothing left as an exercise for the reader"。
- 【推断】位置说明是“每一行都出现”的另一半：读者得知道这一行放哪，敲出来的程序才和作者的一样。

### 做法 6：正文只走一条路，岔路放到旁边

**指令。** 正文只写读者照着做就能到终点的那条路。设计取舍在做决定的地方用一两句话说完。没选的方案、历史、更深的原理，放进边注、标明的旁白、章末的专节，或者链接出去。

**来源。**

- [Nystrom]：正文一句话；19 条边注；章末 Design Note。（S2 第 5 项）
- [Ptacek]：6 条边注。（S3 第 5 项）
- [Evans][EvansHello]：小标题直接写 “an aside on …”。（S9 第 5 项）
- [Abramov]：括号和 “Side note”。（S10 第 5 项）
- [Beej][BeejSocket]：整节标明可以跳过。（S12 第 8 项）
- [Oppermann][PhilOpp]：深入的内容链接到单独的文章。（S7 第 5 项）
- [廖雪峰][Liao]：「现在，先放心使用`--hard`。」（S15 第 8 项）
- 【推断】[Zechner] 是另一种文体：取舍就是正文。它的每节有固定顺序（不做什么，为什么，改用什么），理由带数字。（S4 第 5 项）

**理由。**

- 【自述】[Evans][EvansConfusing]：弱的“为什么”也比没有好（"a weak “why” is much better than no “why”"）。所以是挪位置和压短，不是删掉。

### 做法 7：跳过了什么，用一句话说出来

**指令。** 凡是没讲、讲得不精确、留到后面的，当场用一句话告诉读者，并说现在知道到哪一步就够了。

**来源。**

- [Quii]："For now, it's enough to know"（S8 第 8 项）
- [Oppermann][PhilOpp]："we just need to know that the buffer is located at address `0xb8000`"（S7 第 8 项）
- [Nystrom]："Don’t worry, we’ll get to it."（S2 第 8 项）
- [Ball]："(Of course that’s not precisely what’s going on, but it’s good enough an explanation for now.)"（S1 第 8 项）
- [Abramov]："I’ll be focusing on the default case for now."（S10 第 8 项）
- [D2L]：「我们现在忽略这些细节，以后会在 11节中详细介绍。」（S14 第 8 项）
- [Beej][BeejSocket]、[Evans][EvansHello]、[Kilo]、[Ptacek]、[Zechner]、[Rose]、[廖雪峰][Liao]、[cstack][Cstack]：见各自第 8 项。
- 【推断】十五个带讲解的来源里，只有[阮一峰][Ruan]没有这类句子。

**理由。**

- 【自述】[D2L 前言][D2LPreface]：先用后讲「需要读者相信我们的一些决定」。说出来是在换取这份信任。

### 做法 8：一个贯穿的小例子，句子里放具体的值

**指令。** 全篇用同一个小例子。句子里写具体的值，不写类别。比方只用一两句，说明一个点就放下；要是好用，就当把手反复用同一个，不换新的。

**来源。**

- [Nystrom]：`var language = "lox";` 和 `orchid`。
- [Abramov]：一个计数器，点到 3，再点到 5；`{id: 10}` 和 `{id: 20}`。
- [Rose]：每秒 1 个请求，每个请求处理半秒。
- [Beej][BeejSocket]：发 “1, 2” 到 “1, 2”。
- [廖雪峰][Liao]：`readme.txt` 的三个版本。
- [D2L]：真实参数 2、-3.4 和 4.2，最后拿学到的参数来比。
- [Evans][EvansHello]：`python3 hello.py`。
- [Ball]：“眨眼”的比方，全文出现四次。

**理由。**

- 【自述】[Evans][EvansConfusing]：比方只用一两句（"then leave the analogy behind"）。
- 【自述】[Evans][EvansExamples]：例子从真实代码里删减出来，不凭空编。

### 做法 9：作者在场，替读者把话问出来

**指令。** 用“我”“我们”“你”。在读者会卡住的地方，把读者心里的那句话写出来，再回答。自己不确定或者没弄懂的，照实说。

**来源。**

- 替读者发问：[Beej][BeejSocket]（"What?"），[Ball]（"What’s a tool?"），[Evans][EvansHello]（"Now you might be wondering – Julia, what is `stat` doing?"），[Abramov]（"But how does it work?"），[廖雪峰][Liao]（「肿么办？」）。
- 【计数】问号的密度：[Beej][BeejSocket] 第 2 章约 1,700 词里 20 个；[廖雪峰][Liao] 约 1,400 个汉字里 6 个；[阮一峰][Ruan] 0 个。
- 承认不懂：[Evans][EvansHello]（"I’m honestly still a little confused about dynamic linking."），[Ball]（"I’m not too good in Go-with-generics yet"），[Kilo]（"So that’s confusing."），[Zechner]（"I'm very bad with names, and this likely has an official name."）。
- 【推断】例外是[阮一峰][Ruan]和 [D2L]：前者没有人称，后者只有「我们」。

**理由。**

- 【自述】[Nystrom][NystromM] 谈手绘时说的目标同样适用于语气："more approachable, more human"。
- 【推断】替读者发问还有一个功能：它是段落之间的连接。上一段的结论引出一个疑问，下一段回答它，读者知道为什么要读下一段。

## 5. 好来源之间的分歧

### 长叙述，还是短步骤

- 短步骤：[Kilo]（14 节，每节两百多词）、[Quii]、[廖雪峰][Liao]。
- 长叙述：[Nystrom]（一章约 5,750 词）、[Abramov]（约 7,900 词）、[Beej][BeejSocket]。
- 【推断】取决于读者是不是每一步都在键盘上。短步骤的来源每一步都要读者敲、跑、看。长叙述的来源要么不要求跟着敲（Abramov），要么以章为单位保证能跑（Nystrom）。还取决于内容：要立一个心智模型就需要成段的话；要关掉一个终端标志，一段就够。

### 开玩笑，还是不开

- 开：[Beej][BeejSocket]、[Nystrom]、[Ball]、[Ptacek]、[廖雪峰][Liao]。
- 不开：[Kilo]、[Oppermann][PhilOpp]、[Rose]、[阮一峰][Ruan]、[D2L]。
- 【自述】[Evans][EvansConfusing] 的看法是形式要和讲解的风格一致，给干的讲解贴俏皮插图会让读者觉得被误导。
- 【自述】[Nystrom][NystromM] 说自己后面的章节没有前面俏皮："When I read the earlier chapters, they have a whimsy and light-heartedness that later chapters lack."
- 【推断】玩笑不是必需的。不开玩笑的三个英文来源同样有人在场：Kilo 说 "So that’s confusing."，Oppermann 说 "It fails!"，Rose 说 "No more dropped requests!"。共同点是作者对刚发生的事有反应。

### 配图，还是不配

- 图是主体：[Rose]（15 个模拟）。
- 手绘图加玩笑图：[Nystrom]（本章 2 张）。
- 录屏：[Abramov]、[Zechner]。
- 没有图：[Ball]、[Kilo]、[Quii]、[Evans][EvansHello]。
- 【自述】[Nystrom][NystromM] 的理由是有些东西本来看不见："Unlike a videogame, you can’t see a garbage collector doing its thing."
- 【推断】取决于被讲的东西能不能在终端里直接看到。能看到的（聊天记录、按键字节、命令输出），来源就贴真实输出，不画图。看不到的（随时间变化的排队、切分的边界、指针的移动），才画。画的图多是“同一个例子的前后两个状态”或“例子上标出边界”，不是架构图。

### 代码块大，还是小

- 大：[Ball]（最大 68 行）。
- 小：其余跟着敲的教程（见做法 5 的表）。
- 【推断】Ball 的全部代码在一个文件里，不到 400 行，读者一口气写完，大块里多数是他明说的样板。分章的书用小块，因为每一块都要读者定位到已有文件里的某个位置。

### 开头要不要先讲背景

- 讲：[Oppermann][PhilOpp]（代码之前有一整节 “The Boot Process”），[cstack][Cstack]（架构图）。
- 不讲：[Kilo]、[Quii]、[Ball]、[廖雪峰][Liao]。
- 【推断】取决于第一段代码离开背景能不能看懂。Oppermann 的第一个文件是目标平台的配置，不知道启动过程就不知道为什么需要它。Kilo 的第一个程序是读一个字节，不需要任何背景。讲背景的来源，背景也只限于本篇马上要用到的那一部分。

### 结尾放什么

- 回顾清单：[Quii]、[D2L]（小结）、[廖雪峰][Liao]（小结）。
- 练习：[Nystrom]（Challenges）、[D2L]。
- 只有一两句预告：[Kilo]、[Oppermann][PhilOpp]、[cstack][Cstack]。
- 回扣开头：[Ptacek]、[Abramov]。
- 感想：[Ball]。
- 【推断】成系列的书用回顾和练习，单篇文章用回扣或感想。[廖雪峰][Liao]的小结每条是“什么时候用哪条命令”，是给读者以后查的。

### 错误处理什么时候写

- 明说省略：[Beej][BeejSyscalls]、[Ball]。
- 先跑通，再单独加：[Kilo]（"It’s time to clean up the code by adding some error handling."）。
- 一开始就当成原则讲：[Nystrom]（第 4.1.1 节）。
- 【推断】取决于错误处理是不是被讲的对象的一部分。Nystrom 在做一门语言，报错是语言的用户界面，所以早讲。Kilo 和 Beej 讲的是别的东西，错误处理只是卫生。

## 6. 哪些东西搬不进中文

依据是 [阮一峰][Ruan]、[廖雪峰][Liao] 两篇原生中文，和 [D2L] 这篇译文。

### 人称

- 【计数】[阮一峰][Ruan]：「我们」0 次，「你」0 次。[D2L] 3.2 节：「我们」58 次，「你」0 次。[廖雪峰][Liao]：「你」19 次，「我们」10 次。
- 【原文】[廖雪峰][Liao]用「你」的场合有两种。一是布置操作和设想读者的处境：「现在，你回退到了某个版本，关掉了电脑，第二天早上就后悔了，想恢复到新版本怎么办？」二是指读者屏幕上的东西：「你看到的`commit id`和我的肯定不一样，以你自己的为准。」
- 【原文】[廖雪峰][Liao]用「我们」的场合是一起做的动作：「现在，我们要把当前版本`append GPL`回退到上一个版本`add distributed`」。
- 【推断】中文原生教程里「你」是自然的，但和动作、和读者的屏幕绑在一起。英文里泛指的 you（“you can do X” 表示“可以做 X”）在[阮一峰][Ruan]那里一律是无主语句：「可以在`onopen`属性定义回调函数。」
- 【推断】通篇「我们」而没有「你」，是译文的特征，不是中文教程的特征：三篇里只有 [D2L] 这样。

### 玩笑和习语

- 【原文】英文来源的玩笑靠习语：[Ball] 的 "pulls the rabbit out of the hat"，[Nystrom] 的 "Whac-A-Mole"，[Beej][BeejSyscalls] 的 "get some milk and cookies"。
- 【原文】[廖雪峰][Liao]的玩笑用的是中文读者自己的东西：电影台词（「果然，我胡汉三又回来了。」）、俗语（「后悔药」）、网络用语（「肿么办」）、打游戏存盘。
- 【推断】能搬的是玩笑的功能，不能搬的是字面。功能有两个：一步做成之后松一口气（[Ball] 的 "It does!"，[廖雪峰][Liao]的「果然被还原了。」）；替读者把担心说出来（[Beej][BeejSocket] 的 "What?"，[廖雪峰][Liao]的「肿么办？」）。
- 【推断】不开玩笑也成立：[阮一峰][Ruan]通篇没有一句。

### 英文术语怎么引入

三篇里有三种写法，各有适用的对象：

- 【原文】全称加简称，之后只用简称。[阮一峰][Ruan]：「Server-Sent Events（以下简称 SSE）」。
- 【原文】中文名在前，英文放括号，只在第一次出现时给。[阮一峰][Ruan]：「流信息（streaming）」。[D2L]：「迭代周期（epoch）」。
- 【原文】英文原样留着，用代码字体，旁边配一个中文日常词。[廖雪峰][Liao]：「这个快照在Git中被称为`commit`」；「`commit id`（版本号）」；「用`HEAD`表示当前版本」。
- 【推断】分界线是读者会不会在屏幕上看到、在键盘上敲这个词。会的（`commit`、`HEAD`、`EventSource`），保留英文，不翻译，用一个中文日常词说它是什么。不会的（streaming、epoch），用中文名，英文只在括号里出现一次。
- 【推断】[廖雪峰][Liao]给 `commit` 配的词是「快照」，是日常词，不是“提交对象”这样的直译。

### 句子的样子

- 【计数】句长中位数：[阮一峰][Ruan] 19 个汉字，[D2L] 28，[廖雪峰][Liao] 34。
- 【原文】[阮一峰][Ruan]是短的陈述句加连接词：「但是，SSE 也有自己的优点。」「因此，两者各有特点，适合不同的场合。」
- 【原文】[廖雪峰][Liao]是口语的长句，逗号一路接下去：「当然了，在实际工作中，我们脑子里怎么可能记得一个几千行的文件每次都改了什么内容，不然要版本控制系统干什么。」
- 【推断】两种都好读。短句靠连接词把逻辑接上，长句靠说话的语气把逻辑接上。读者需要的是句子之间的那层关系有人说出来。
- 【原文】[阮一峰][Ruan]换说法的固定词是「也就是说」和「本质上」，起的作用相当于英文来源里的 "In other words" 和 [Ball] 的 "That’s it."。

### 译文腔

- 【原文】[D2L] 的连接词：「回想一下」「幸运的是」「为了简单起见」。
- 【原文】[D2L 前言][D2LPreface]里的几处：「你将在实现某些实际目的所需的非常时刻学习概念」；「我们常常会在提供工具这一方面犯错误」；「提供快速解决问题所需的弹药」。
- 【推断】这些句子每个词都是中文，合起来不是中文的说法，要在脑子里译回英文才懂。原生的两篇里没有这样的句子。
- 【推断】英文来源的句式直接搬过来就会变成这样。“先看后叫”搬成中文，[廖雪峰][Liao]的写法是「这个快照在Git中被称为`commit`」，[阮一峰][Ruan]的写法是以「也就是说」起头换一种说法，都不是 “This is called X” 的逐字翻译。

## 7. 第 1 章对照这些做法

对象是 `chapters/01-messages/README.md`。先给全章的几个数字，再看八段原文。本节只摆证据，不改写。

**全章的数字。**

- 【计数】第一条运行指令（`go run ./demo`）在第 467 行，全文 564 行。在它之前有 23 个 Go 代码块和约 3,500 个汉字。
- 【计数】23 个代码块的行数中位数是 6，最大 24。
- 【计数】句长中位数 18 个汉字，和[阮一峰][Ruan]（19）几乎一样，约为[廖雪峰][Liao]（34）的一半。
- 【计数】正文里「本章」23 次，「我们」0 次。称呼读者的「你」只在第 1 节的标题里出现 1 次。问号 1 个。
- 【计数】各节的汉字数：第 4 节“做法”约 2,480，第 6 节“对照 pi”约 1,100（带 39 个链接），第 5 节“运行”约 180。
- 【推断】代码块的大小和句子的长度都在好来源的范围之内。问题不在这两项上。下面八段指向的是顺序、密度和有没有人在场。

### 段落 1：第一屏是全系列的地图

> 本章在最底下的模型层，做其中两格：统一消息格式和流式事件。

- 【计数】这句话上面是一张四层加一行的图，里面有 26 个名词（如“上下文压缩”“provider 适配”“消息排队”），读者此时一个都还没见过。
- **对照做法 1**（第一屏给理由和终点，不给全图）。
- 【原文】[Ball] 的第一屏是一个被否定的误解和一个数字。[Kilo] 的第一屏是一句话加代码。[Nystrom] 的第一屏承诺的是本章的成品："By the end of this chapter, we’ll have a full-featured, fast scanner"。
- 【自述】[Evans][EvansConfusing] 把这种情况叫 "introducing too many concepts at a time"。
- 【推断】唯一在开头放架构图的 [cstack][Cstack]，图在七个问题之后，画的是读者每天在用的 sqlite。

### 段落 2：问题是讲出来的，不是遇到的

> agent 的核心是一个循环：把对话发给模型，读模型的回答，执行回答里的工具调用，再把结果发回去。这个循环要读懂模型的回答。这里有三个问题。

- 【推断】读到这里，读者还没有见过一条模型的回答长什么样。三个问题都靠作者的陈述成立。
- **对照做法 4**（让问题先发生）。
- 【原文】[Ball] 先让读者把聊天循环跑起来，看到真实的回答，然后才说 "this is not an agent yet"。[Oppermann][PhilOpp] 让构建先失败："It fails!" [Rose] 先让读者看到请求被丢弃，再加服务器。
- 【推断】这一章有具体例子（第 3 节的 `notes.txt`），但排在问题陈述之后。

### 段落 3：被点名的那一句

> **第二，回答是分片到达的。** 一段长回答可能要几十秒才生成完。用户不想盯着空白等，所以模型接口会一边生成一边发送，每次发一小段（一个分片）。工具调用的参数也是分片到达的，中途的片段往往不是合法的 JSON。连接还可能在任何一个分片之后断开，用户也可能中途按下取消。

- 【推断】“分片”是这句话的主语，但它的解释（“每次发一小段”）在三句之后的括号里。
- 【推断】这一段连着给了五件事：生成慢；边生成边发；工具参数也分片；中间的片段不是合法 JSON；连接会断，用户会取消。每件事一句，没有一件有例子。
- **对照做法 2**（术语不单独出场），以及 [Evans][EvansConfusing] 的 "give each concept some space to breathe"。
- 【原文】[Nystrom] 命名 lexeme 之前先给了一行代码和 “v-a-r” 与 “g-u-a” 的对比。[Rose] 的写法是先模拟，再说：

> This is an algorithm called "least connections".

- 【原文】[阮一峰][Ruan]讲同一类东西（流）时，名字后面紧跟一句换说法和一个生活例子：「也就是说，发送的不是一次性的数据包，而是一个数据流，会连续不断地发送过来。」「视频播放就是这样的例子。」
- 【推断】能让读者“先看见”的材料这一章已经有了：第 3 节的事件列表里有 `{"pa` 这样的半截参数。它排在这段话的后面。

### 段落 4：正文按文件走，读者到最后才运行

> 按阅读顺序，本章的文件是：

- 【计数】这句话下面是一张五个文件的表，之后的 4.1 到 4.5 各讲一个文件。第一次运行在全文的 83% 处（第 467 行，共 564 行）。
- **对照做法 3**（小步，改完就跑）。
- 【原文】[Kilo] 的 17 步每一步都有编译状态，并说运行时该看到什么。[Quii] 有 13 处叫读者跑测试。[Nystrom] 在第一个主程序里就先打印结果："so that we can see if we’re making progress"。
- 【自述】[Nystrom][NystromM]："I didn’t want readers to have to slog through ten chapters before they could even run `main()`."
- 【推断】这一章运行之后的讲解做对了：“怎么读这段输出”下面逐个解释了数字的来历，这正是做法 3 的后半句。只是全章只有这一次。
- 【推断】这一章的练习 1（把 `ChunkRunes` 改成 1 再运行）和练习 2（多调用一次，看脚本用完时的输出），是好来源放在正文里的东西。[Kilo] 在正文里写："But try seeing what happens when you press the arrow keys"。[Evans][EvansHello] 的 “See for yourself” 也在正文里。

### 段落 5：Go 的语法课和本章的概念挤在一起

> `Message` 是一个**接口**（interface）。Go 的接口只列出方法。一个类型只要有这些方法，就自动满足这个接口，不需要写 `implements`。

> **接口加类型分支。** 「内容块是文字或工具调用二者之一」，TypeScript 会写成联合类型 `TextContent | ToolCall`。Go 没有联合类型，常用的写法是：

- 【计数】4.1 一节里加粗引入的词有：接口、内容块、未导出、类型分支、类型断言。同一节里还第一次出现了 `json.RawMessage`、token、`rune`。
- 【推断】这一节同时在教两样东西：消息由什么组成，和 Go 的接口、类型分支、可见性规则。读者分不清哪句是本章要记住的。
- 【推断】对读者的预期前后不一：解释了 `type Role string`，却默认读者认识 TypeScript 的联合类型和 `AbortSignal`。
- **对照做法 2 和做法 7**，以及 [Evans][EvansConfusing] 的 "pick 1 specific person and write for them!"。
- 【原文】[Ball] 遇到同样的情况（Go 的泛型）时说不讲："I’m not going to try to explain `anthropic.String` and `ToolUnionParam` to you. But, really, I swear, it’s very simple:"
- 【原文】[Quii] 是专门教 Go 的，它一次只教一个语法点，在代码用到时才教，并且说明哪些先不管：

> (don't worry if words like "interface" mean nothing to you right now, it will be covered later)

- 【原文】[Kilo] 对新符号只给一句来历："`ICANON` comes from `<termios.h>`."

### 段落 6：没选的方案在正文里论证

> **为什么不用 channel。** channel 是 Go 里另一种「一边产生一边消费」的写法。用 channel 的话，生产方要跑在一个单独的 goroutine（Go 的轻量线程）里往 channel 发送，结束时要有人关闭 channel。

- 【推断】读者还没有运行选中的方案（`iter.Seq`），就先读了一段没选的方案的推演。这个方案不是读者提出来的，推演里又带进两个新词（channel、goroutine）。
- **对照做法 6**（正文只走一条路）。
- 【原文】[Nystrom] 把同类内容放在边注里，写成一句“我本可以……”："I could have made `peek()` take a parameter for the number of characters ahead to look instead of defining two functions"。
- 【原文】[Abramov] 不论证另一种写法为什么不行，他让读者看它的输出：录屏的说明文字是 "Screen recording of 5, 5, 5, 5, 5 logged in order"。
- 【推断】同一章里另一段“为什么”写得不一样：讲“失败为什么是流里的事件”时，用的是第 3 节的具体场景（连接在第二个分片之后断了，用户已经看到半句话）。那一段有做法 8 说的具体的值，是全章的“为什么”里最容易懂的一段。

### 段落 7：一千多字的源码对照排在练习之前

> pi 的模型层在 `packages/ai`。下面每一条都对照 `v1.7.0` 的源码。

- 【计数】第 6 节约 1,100 个汉字，39 个链接，排在第 7 节“练习”之前。
- **对照做法 6。**
- 【原文】[Nystrom] 把超出本章代码的讨论放在全章最后，标题标明性质："Design Note: Implicit Semicolons"，排在 Challenges 之后。
- 【推断】写这类内容的范本是 [Zechner] 那篇：每个取舍一节，小标题就是决定，顺序是“不做什么，为什么，改用什么”，理由带数字。第 6 节现在的每一条是“pi 有什么，本章没有什么”，是清单，没有“为什么”。
- 【自述】[Evans][EvansConfusing] 说只列特性不讲原因是一种难懂的写法（"“what” without “why”"）。

### 段落 8：没有人说话

> 本章的做法就是把这两种视角都变成类型：一条消息类型表示结果，一组事件类型表示过程；每个事件都带着到目前为止的消息；流一定以 `done` 或 `error` 结束。

- 【计数】全章的主语是「本章」（23 次）。没有「我们」，没有称呼读者的「你」（标题除外），正文只有 1 个问号。
- 【推断】这句话一口气给了四个结论，用分号隔开。读者此时没有问过任何问题，也没有人替读者问。
- **对照做法 9**（作者在场，替读者把话问出来）。
- 【原文】[Beej][BeejSocket] 给完定义就替读者喊 "What?"。[Ball] 写 "What’s a tool?"。[廖雪峰][Liao]写「怎么做呢？」和「肿么办？」，并且对结果有反应：「果然被还原了。」
- 【计数】问号的对比：[廖雪峰][Liao]约 1,400 个汉字里 6 个，这一章约 4,700 个汉字里 1 个。
- 【推断】“太干”和“读不懂”是两件事，证据是[阮一峰][Ruan]。他的文章同样没有人称，没有问号，句长也差不多，但读得懂。区别在于他每段只讲一件事，术语在同一句里解释掉，每个代码块前后各有一句话。这一章的“干”（没有人在场）可以对照做法 9，“读不懂”（顺序和密度）要对照做法 1 到 4。

[Ball]: https://ampcode.com/notes/how-to-build-an-agent
[Nystrom]: https://craftinginterpreters.com/scanning.html
[NystromM]: https://journal.stuffwithstuff.com/2020/04/05/crafting-crafting-interpreters/
[Ptacek]: https://fly.io/blog/everyone-write-an-agent/
[Zechner]: https://mariozechner.at/posts/2025-11-30-pi-coding-agent/
[Kilo]: https://viewsourcecode.org/snaptoken/kilo/02.enteringRawMode.html
[Cstack]: https://cstack.github.io/db_tutorial/parts/part1.html
[PhilOpp]: https://os.phil-opp.com/minimal-rust-kernel/
[Quii]: https://quii.gitbook.io/learn-go-with-tests/go-fundamentals/hello-world
[EvansHello]: https://jvns.ca/blog/2023/08/03/behind--hello-world/
[EvansConfusing]: https://jvns.ca/blog/confusing-explanations/
[EvansExamples]: https://jvns.ca/blog/2021/07/08/writing-great-examples/
[Abramov]: https://overreacted.io/a-complete-guide-to-useeffect/
[Rose]: https://samwho.dev/load-balancing/
[BeejIntro]: https://beej.us/guide/bgnet/html/split/intro.html
[BeejSocket]: https://beej.us/guide/bgnet/html/split/what-is-a-socket.html
[BeejSyscalls]: https://beej.us/guide/bgnet/html/split/system-calls-or-bust.html
[Ruan]: https://www.ruanyifeng.com/blog/2017/05/server-sent_events.html
[D2L]: https://zh.d2l.ai/chapter_linear-networks/linear-regression-scratch.html
[D2LPreface]: https://zh.d2l.ai/chapter_preface/index.html
[D2LIndex]: https://zh.d2l.ai/
[Liao]: https://liaoxuefeng.com/books/git/time-travel/reset/index.html
