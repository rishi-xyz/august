# Agent memory

> **TL;DR:** the working memory that keeps agents consistent from one session to the next. These files aren't rules; the rules in [`../rules/`](../rules/README.md) say how to use them.

| Path | What | Rule |
|---|---|---|
| [code-index/index.md](code-index/index.md) | Every function: what it does, where it's defined, where it's used. Read it before writing code. | [R1](../rules/workflow/code-index.md) |
| [errors.md](errors.md) | Log of errors that took more than one attempt to fix. A second occurrence becomes a [learned rule](../rules/learned-rules.md). | [R4](../rules/workflow/errors-to-rules.md) |
| [sessions/](sessions/README.md) | One note per session and per compaction: decisions and reasons. Partly written by hooks. | [R3](../rules/workflow/sessions.md) |
