# 0005: Invoice lifecycle and money

Status: accepted (2026-12-13)

## Context
M1 builds invoices without quotes, tax or discounts (out of the MVP). The spec fixes the
statuses and numbering (0001) but not what may change after an invoice is issued.

## Decision
**Money.** Integer minor units (`bigint`, e.g. cents) everywhere: database, Go (`int64`) and
the API (`unit_price: 150000` is LKR 1,500.00). An invoice snapshots the workspace currency
when it is created. Quantities are whole numbers (1 to 1,000,000).

**Draft.** Fully editable: client, dates, notes and the whole set of lines (replaced, not
patched). Drafts have no number and can be deleted.

**Issue** (`draft -> sent`). Requires a client and at least one line. In one transaction:
assigns the next number (0001), sets the issue date (today unless given), checks the due
date is not before it, copies the client's details into `bill_to_*`, and computes each
line's warranty expiry (issue date + warranty months). The client must not be archived.

**Issued invoices are immutable.** Lines, client and dates never change after issue (a
database trigger backs this up). Mistakes are fixed by voiding and issuing a new invoice.

**Payments.** Only on issued, non-void invoices. Amount must be positive and at most the
balance. The status follows the money: no payments -> `sent`, some -> `partially_paid`,
fully paid -> `paid`. Deleting a payment (a recording mistake) moves the status back.

**Void.** Only issued invoices with no payments. A void invoice keeps its number (no gaps).
Delete any payments first if they were recorded by mistake.

**Lines from the catalog.** A line may reference an item; omitted name, description, price
and warranty months are copied from the item. The line keeps its own copy: later item
changes never alter existing invoices. Archived clients and items cannot be used on new
or edited drafts.

**History.** Every status change writes `status_history`; every change writes `audit_log`.

**Dates.** Issue, due, payment and warranty dates are calendar days. "Today" comes from
one deployment time zone (`APP_TIMEZONE`, default `Asia/Colombo`) until workspaces get
their own. Warranty months that land past the end of a month clamp to its last day
(31 Jan + 1 month = 28 Feb), never rolling into the next month.

**Other contexts.** Billing reads clients, items and workspace settings through a small
`Directory` port that `cmd/api` implements over those contexts' services, so their
permission checks and RLS apply and billing never touches their tables.

**Permissions.** `billing.read` to read; `billing.write` for clients, items and invoices
(create, edit, issue, void, delete drafts); `payments.record` for payments.

## Consequences
- No credit notes: voiding is the only correction for an issued invoice.
- Fractional quantities (e.g. 1.5 hours) need a later migration to `numeric` with a
  rounding rule.
