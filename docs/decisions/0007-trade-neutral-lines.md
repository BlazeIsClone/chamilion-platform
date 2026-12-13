# 0007: Invoice lines for any trade

Status: accepted (2026-12-13)

## Context
The MVP was shaped by two pilots, a PC parts store and a freelance designer, and the line
model followed the store: whole-number quantities, no unit, and serial number plus warranty
fields on every line. The product is meant for small businesses of any kind. Most trades
bill fractions (1.5 hours, 2.25 kg, 12.75 m²), need a unit printed on the invoice, and never
use serial numbers or warranties. Many need one reference per invoice: a customer's PO,
a job, project or vehicle number.

## Decision
**Quantity.** Up to three decimals, more than 0 and at most 1,000,000. The database stores
`numeric(10,3)`; Go holds thousandths in an `int64` (`domain.Quantity`), and the console
does the same, so no float ever touches it. The API carries it as a JSON number, read from
its text. A line's amount is quantity × unit price rounded half-up to the minor unit, per
line; totals are sums of rounded lines. SQL list and dashboard totals use `round()`, which
agrees on these non-negative values.

**Unit.** Free text up to 20 characters on lines and catalog items (`hrs`, `kg`, `pcs`),
copied from the item like the name and price. Not an enum: trades name units differently
and nothing computes with them.

**Reference.** One optional free-text field per invoice (100 characters), editable only in
draft and immutable once issued, like the other printed fields.

**Serial numbers and warranties are opt-in.** A workspace setting,
`track_serials_warranties`, off for new workspaces. While it is off the API rejects serial numbers and
warranties on lines and does not copy an item's default warranty; the rule sits in the
billing service, so every channel (UI, API, AI tools) agrees. Items get a
`tracks_serial` flag that only tells forms to ask for a serial number.

**Not now: custom fields.** Workspace-defined fields would cover any trade's extras
(batch numbers, mileage, dates) but cost definitions, validation, PDF layout and AI tool
arguments. They wait until a real customer needs a field none of the above covers.

## Consequences
- Turning tracking off keeps existing serials and warranties on invoices; the console still
  shows them on a draft so they can be cleared.
- "Warranties expiring soon" in the AI summary (spec §10) applies only to workspaces that
  track them.
