# 0001: Invoice and quote numbers are assigned when a document is issued

Status: accepted (M0). Implemented in M1 (`billing`).

## Context
Numbers must be gapless per workspace (`INV-00042`). MCP clients create drafts freely and
may abandon them; the PC store prints invoices at the counter without "sending" them.

## Decision
- A document gets its number when it leaves `draft`, i.e. when it is **issued**. Issuing can
  be "Send", "Share link" or "Mark issued / Print". The stored status is still `sent`
  (spec §9); in code it means "issued".
- Drafts have no number and show as `Draft · <short id>`. Drafts can be deleted, so
  experiments never burn numbers.
- The number comes from `workspace_counters` inside the issuing transaction:
  `UPDATE workspace_counters SET next_value = next_value + 1 WHERE tenant_id = $1 AND kind = $2 RETURNING next_value - 1`.
  The row lock serializes issuing per workspace only; a rollback also rolls back the counter,
  so there are no gaps.
- `number` and the prefix used are snapshotted and immutable. Changing the workspace prefix
  never renumbers existing documents.
- Quotes use the same rule with their own counter (`kind = 'quote'`).

## Backstops (M1 migrations)
- `UNIQUE (tenant_id, number)` on invoices and on quotes.
- Trigger: DELETE of any non-draft invoice/quote is rejected (void instead; a void invoice keeps its number).
- Trigger: `number` cannot change once set.

## Consequences
Counter rows are created with the workspace (`app_create_workspace`). Issue is the only
code path that touches the counter.
