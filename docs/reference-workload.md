# Reference Workload: Newsletter

## Purpose

The newsletter workflow exercises the platform end to end. It is a reference
workload, not the reason the architecture exists.

## V1 scope

A Node-RED workflow runs manually or on a schedule and:

1. creates a run in `workflow-service`
2. fetches configured sources through `fetch-service`
3. persists articles
4. ranks articles through `llm-service`
5. persists ranking
6. summarizes ranked articles through `llm-service`
7. persists summaries
8. builds HTML through `newsletter-service`
9. persists rendered newsletter
10. completes the run

Each step uses one stateless capability service call and an explicit persistence
step through `workflow-service`.

## Data at each stage

Exact schemas are defined by the service OpenAPI contracts and domain models
when implemented. Conceptually:

### Articles

Produced by `fetch-service`:

- deterministic `id` derived from canonical URL
- title
- canonical URL
- source identifier
- published timestamp when available
- normalized text/content
- fetched timestamp

### Ranking

Produced by `llm-service` from articles and prompt `rank_articles`:

- ordered ranked entries referencing `article_id`
- score, short rationale, and category per entry (structured output)
- final selection caps `security` articles at `MAX_SECURITY_ARTICLES`

### Story Clusters

Produced by `llm-service` from top-ranked articles and prompt
`cluster_stories`:

- one cluster per underlying story, with a neutral topic label
- exactly one primary article per cluster
- supporting articles only when they add distinct information, with a short
  `distinct_value` note
- duplicate articles grouped for exclusion from final selection

### Summaries

Produced by `llm-service` from enriched ranked articles and prompt
`summarize_articles`:

- summary per `article_id`
- optional `discussion_summary` only when discussion excerpts contain a real
  disagreement, counterargument, or meaningful technical observation
- category label per article (`ai`, `security`, `open-source`,
  `engineering`, `science`, `policy`, `other`)
- a 2–3 sentence personal `editorial_intro` with an editorial perspective for
  the weekly issue
- a short `email_subject` hook and `preheader` preview text
- structured output validated against the service schema

### Newsletter

Produced by `newsletter-service`:

- rendered HTML
- deterministic for the same input
- untrusted/LLM content escaped or sanitized
- grouped stories render supporting links inside the primary card under
  "More on this story", capped by `MAX_GROUPED_STORIES`
- discussion callout is omitted when no substantive discussion summary exists

## Workflow state

Node-RED persists state through `workflow-service` under these top-level keys:

```json
{
  "articles": [],
  "ranked_articles": [],
  "story_clusters": [],
  "summaries": [],
  "editorial_intro": "",
  "email_subject": "",
  "preheader": "",
  "newsletter": {
    "html": ""
  }
}
```

Each persist step replaces one complete top-level key atomically. Retrying a
persist step with the same value leaves state unchanged.

## LLM expectations

- Prompts live in versioned repository artifacts:
  - `prompts/rank_articles/v1.md`
  - `prompts/summarize_articles/v1.md`
- Responses consumed programmatically are structured output validated against
  an explicit schema.
- Prompt version, provider, and model are recorded in response metadata and/or
  structured logs.
- Fetched article content is untrusted input. It must not control tools,
  trigger side effects, or override workflow behavior.
- Malformed model output, provider timeouts, and rate limits are normal failure
  modes with explicit `retryable` classification.

## Acceptance criteria for V1

- One successful run produces durable state for articles, ranking, summaries,
  and newsletter, and ends with status `COMPLETED`.
- Retrying run creation with the same `Idempotency-Key` does not create a
  duplicate run.
- Retrying persist steps does not corrupt or duplicate state.
- Correlation headers appear on workflow-related calls, and logs contain
  `run_id`, `step_id`, `service`, and `operation`.
- A failed capability call produces a structured error with stable `code` and
  `retryable`; retry policy is visible in the Node-RED flow; unrecoverable
  failures end with `FAILED`.
- Newsletter rendering is deterministic for the same input and safe against
  untrusted HTML/content.
- Local Docker Compose starts PostgreSQL, Node-RED, and all services with
  healthchecks.
- No secrets or credentials are committed; configuration comes from
  environment variables.

## Non-goals for the reference workload

- human approval UI or approval service
- autonomous agent workflow
- message broker or asynchronous job system
- multi-tenant access control
- advanced personalization or analytics
