---
name: memory-graph-range
version: 0.5.0
description: "Query Memory Graph nodes and edges for the current user or an authorized same-tenant colleague by name, email or current-app OpenID for an explicit time range of up to seven days. Use for time-window Graph history, not stable-root traversal or natural-language knowledge search."
metadata:
  requires:
    bins: ["lark-memory-cli"]
  cliHelp: "lark-memory-cli memory +graph-range --help"
---

# Memory Graph Range

Resolve the requested range to Unix seconds as the half-open interval `[start_time_sec, end_time_sec)`.
The range must be positive and no longer than seven days. If the user supplies no usable range, ask for
one rather than silently choosing a different period.

Run:

```bash
lark-memory-cli memory +graph-range \
  --start-time-sec '<start_unix_seconds>' \
  --end-time-sec '<end_unix_seconds>' \
  --as user \
  --format ndjson
```

The CLI splits the range into windows of at most 24 hours, executes them concurrently, and emits complete
lines in chronological order. Always check the process exit status: emitted lines before a failure are only
the valid continuous prefix. Parse both node and edge Detail, filter conclusions to the user's request, and
label partial output explicitly.

For an explicitly requested colleague on `jhn_trajectory`, use `--user_name "Full Name"` or `--user <email>`.
These lookups require `contact:user:search`. Only a single exact name on a complete page proceeds automatically.
On exit 10 with `error.action=select_user`, ask the user to choose from `error.candidates` by name, department
or email. If `error.has_more` is true, offer to narrow the search. After confirmation replace `--user_name`
and its value with `--user <open_id>` from that candidate, keeping the same profile. Never guess, choose the
first result by default, or fall back to self. Cross-user access requires operator authorization.

With either target flag, directory and Graph requests use the fixed Feishu PRE origin and
`ppe_trajectory_real_time` lane. Self queries without a target send no lane header by default. Only an explicitly set, nonblank
`LARKSUITE_CLI_MEMORY_TT_ENV` adds `x-tt-env`; do not select a lane unless the user requests one.

Read node and edge bodies only from `detail.markdown`. `detail.source[]` is provenance, not body text;
its `entity_id` and `entity_type` are strings and must not be substituted for RootID or SourceID.
Distinguish missing Detail, source-only Detail, and a nonempty Markdown body. Do not reconstruct missing
content or fall back to old fields or endpoints. Raw response fields remain available without conversion.

There is one Detail contract, Markdown plus sources. Output `--format` controls only the CLI envelope.
Detail-format and backend-version flags are not supported; requests preserve the server's data-version policy.

For login or `memory:hub` authorization failures, follow `../lark-shared/SKILL.md`.
