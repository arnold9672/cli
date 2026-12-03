---
name: work-map
description: "Read the user's work map to find their projects, responsibilities, workflows, and related source material."
metadata:
  version: "0.4.0"
  requires:
    bins: ["lark-work-map-cli"]
  cliHelp: "lark-work-map-cli memory +get --help"
---

# Read the work map

Read the root when the user asks for the map or a project overview, or when the conversation lacks the project or source needed to answer. For example, “Where is the design doc for the CLI project I worked on?” can start here. “Summarize this design doc” with a link goes straight to the document. Use facts already in the conversation when they suffice.

```bash
lark-work-map-cli memory +get --memory-key work_map --as user
lark-work-map-cli memory +get --memory-key work_map --as user \
  --sub-key projects/map-protocol --sub-key workflows/oncall
```

- Read the root Markdown in `data.payload`. Use the text next to each entry to decide what to read:

  | What the user needs | Next action |
  | --- | --- |
  | An answer already stated on this page | Answer from this page. |
  | Details held in a project or workflow | Copy its `node_id` verbatim to `--sub-key`. Older maps may supply the key in a project reference such as `[P1]`. Repeat the flag for up to 50 relevant subgraphs. |
  | Exact wording, evidence, or a cited decision | Look up the inline reference (e.g. `[D01]`) on this page. Use `lark-cli` with the row's type and identifier: `doc` → `token`, `chat` → `chat_id`, `meeting` → `meeting_id`. A source cited on the root can be opened directly. |

- Resolve each reference inside the Markdown that cites it. In a batch, each successful `data.items[].payload` has its own table. If the number has no unique row or the identifier is missing, report which source could not be verified. Never substitute an identifier from another page.
- Read subgraphs from `data.items`, including calls with one key. If the command exits nonzero and stdout contains `items`, use the entries with `ok: true` and inspect each failed entry's `error`.
- For `api/not_found` on a subgraph, read the root again once to verify the key. Retry only errors marked `retryable: true`, following `retry_after_seconds` when present.
- When reporting `internal/invalid_response`, include the error's `log_id` if present.

Work map root and subgraph requests default to `x-tt-env: ppe_memory_build_283`. A nonblank
`LARKSUITE_CLI_MEMORY_TT_ENV` overrides the lane. Use the same lane for the root and subgraphs.
For login or `memory:hub` authorization failures, follow `../lark-shared/SKILL.md` with user identity.
