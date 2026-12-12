# R3: Session and compaction notes

> **TL;DR:** every agent session and every compaction leaves a Markdown note in [`agent/sessions/`](../../agent/sessions/README.md), so the next session knows what was decided. Hooks make this automatic.

| When | What happens | Who |
|---|---|---|
| Session start | The learned rules, the two latest notes and any unfinished stubs are injected into context, along with this session's note path | `.claude/hooks/session-start.sh` |
| During the session | `<YYYY-MM-DD>_<session-id-8>.md` is written from [TEMPLATE.md](../../agent/sessions/TEMPLATE.md) and updated **as decisions are made** | agent |
| After compaction | The summary is saved to `<date>_<id8>_compaction-<n>.md`. The agent then fills in its **Decisions** section before continuing. | `.claude/hooks/post-compact.sh`, then the agent |
| Session end | If no note exists, a `status: stub` note is written. The next session is asked to complete it. | `.claude/hooks/session-end.sh` |

A note holds: the goal, decisions **with reasons**, files changed, errors hit, open questions and next steps.

A decision that outlives the session (architecture, library, policy) also gets an ADR in [`decisions/`](../../decisions/README.md).
