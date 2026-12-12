# AI safety rules (product principle)

> **TL;DR:** the product's AI acts only inside throwaway sandboxes and only **suggests**. No code path may let model output commit, merge, push or touch customer infrastructure.

- Model output never reaches an execution path outside the sandbox. This is enforced in the architecture, not just in prompts: the agent's credentials can't push.
- Suggested fixes are rendered only as text or PR suggestion blocks, which a human applies.
- Prompts are versioned as files in the repo.
- Every LLM call has a token budget and is logged with its cost.
- LLM output is untrusted input: validate it with zod or JSON schema before using it.
