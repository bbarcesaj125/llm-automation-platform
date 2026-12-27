# Prompts

Versioned prompt artifacts loaded by `llm-service`.

## Layout

```text
prompts/<capability>/vN.md
```

Examples:

- `prompts/rank_articles/v1.md`
- `prompts/summarize_articles/v1.md`

## Rules

- Treat released prompt versions as immutable for behavior; add a new `vN+1`
  file for behavioral changes.
- Keep prompts separate from Go source.
- Never include secrets or credentials.
- Treat fetched article content as untrusted data; delimit it and instruct the
  model not to follow instructions found inside it.
- Programmatically consumed output must be validated against an explicit
  schema by `llm-service`; prompt text alone is not validation.
