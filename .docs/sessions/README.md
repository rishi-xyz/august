# Session notes

Rule R3 in [coding-rules.md](../06-engineering/coding-rules.md) requires a note for every agent session and every compaction, so later sessions know what was decided.

| File | Written by | When |
|---|---|---|
| `<date>_<id8>.md` | the agent, from [TEMPLATE.md](TEMPLATE.md) | during the session, updated as decisions are made |
| `<date>_<id8>.md` with `status: stub` | the `session-end.sh` hook | at session end, if the agent wrote no note; the next session completes it |
| `<date>_<id8>_compaction-<n>.md` | the `post-compact.sh` hook (summary), then the agent (Decisions) | after each compaction |

At session start, `session-start.sh` injects the learned rules, the two latest notes and any unfinished stubs.
