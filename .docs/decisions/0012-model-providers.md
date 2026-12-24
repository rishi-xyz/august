# 0012: Any model provider that serves the Messages API

- **Status:** accepted
- **Date:** 2026-12-24
- **Deciders:** project owner (asked for selectable, free, cheap and local models)

## Context
The LLM gateway called Anthropic only, with three Claude models and their prices compiled in. The owner wants to test without paying Claude prices, and users to choose their own models.

## Decision
The gateway calls any server of Anthropic's Messages API. `runner/llm` holds presets (anthropic, openrouter, deepseek, kimi, ollama, custom); a provider, key, model per purpose and price per model are configuration. Claude stays the default.

## Why
- DeepSeek, Kimi, OpenRouter and Ollama serve the Messages API themselves, and OpenRouter fronts most other vendors, free models included. So there is no translation layer to write or keep right.
- The agent, its prompts and both gateways stay as they are: one code path.

## Consequences
- **Good:** a new provider is a few lines in `presets`, or `custom` with none.
- **Trade-off:** a model whose price August does not know must be given one, because the run budget rests on it. Free and local models have no money budget; the caps on turns, flows and reply length still hold.
- **Trade-off:** most providers ignore structured outputs, so the schema goes into the prompt. Replies are checked the same way as before, and more of them may be refused.
- **Trade-off:** quality is not equal. `august models` proves that a model calls tools, not that it tests well.

## Alternatives considered
- An OpenAI-format adapter: reaches Gemini, Groq and OpenAI directly, but tool calls, thinking and errors all need translating, and OpenRouter reaches those vendors already. Worth it if someone needs one of them without OpenRouter.
- LiteLLM or another proxy: one more service that holds keys. Users can still put one behind `custom`.
