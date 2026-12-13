package infra

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/blazeisclone/chamilion-platform/internal/billing/app"
	"github.com/blazeisclone/chamilion-platform/internal/billing/domain"
	"github.com/blazeisclone/chamilion-platform/internal/platform/audit"
	"github.com/blazeisclone/chamilion-platform/internal/platform/db"
	"github.com/blazeisclone/chamilion-platform/internal/platform/reqctx"
)

type Store struct{ db *db.DB }

func NewStore(d *db.DB) *Store { return &Store{db: d} }

var _ app.Store = (*Store)(nil)

func (s *Store) Tenant(ctx context.Context, fn func(app.Repo) error) error {
	return s.db.WithTenantTx(ctx, func(tx pgx.Tx) error { return fn(&repo{tx: tx}) })
}

type repo struct{ tx pgx.Tx }

// Totals here only feed list views; invoice detail totals always come from the domain.
// round() is half away from zero, which on these non-negative amounts is the domain's
// half-up rounding per line (Line.Amount). Capped so a list stays cheap until it pages.
const listInvoicesSQL = `
SELECT i.id, coalesce(i.number, ''), i.status, i.client_id, i.currency, i.issue_date, i.due_date,
  coalesce((SELECT sum(round(l.quantity * l.unit_price)) FROM invoice_lines l
            WHERE l.tenant_id = i.tenant_id AND l.invoice_id = i.id), 0)::bigint,
  coalesce((SELECT sum(p.amount) FROM payments p
            WHERE p.tenant_id = i.tenant_id AND p.invoice_id = i.id), 0)::bigint,
  i.created_at
FROM invoices i
WHERE i.tenant_id = app_current_tenant()
  AND (@status::text IS NULL OR i.status = @status)
  AND (@client_id::uuid IS NULL OR i.client_id = @client_id)
  AND (NOT @overdue OR (i.due_date < @today AND i.status IN ('sent', 'partially_paid')))
ORDER BY i.created_at DESC, i.id
LIMIT 500`

func (r *repo) List(ctx context.Context, f app.ListFilter) ([]app.InvoiceSummary, error) {
	var status *string
	if f.Status != nil {
		s := string(*f.Status)
		status = &s
	}
	rows, _ := r.tx.Query(ctx, listInvoicesSQL, pgx.NamedArgs{
		"status": status, "client_id": f.ClientID, "overdue": f.Overdue, "today": f.Today,
	})
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (app.InvoiceSummary, error) {
		var s app.InvoiceSummary
		err := row.Scan(&s.ID, &s.Number, &s.Status, &s.ClientID, &s.Currency, &s.IssueDate, &s.DueDate,
			&s.Total, &s.Paid, &s.CreatedAt)
		return s, err
	})
}

const summarySQL = `
WITH open AS (
  SELECT i.currency, i.status, i.due_date,
    coalesce((SELECT sum(round(l.quantity * l.unit_price)) FROM invoice_lines l
              WHERE l.tenant_id = i.tenant_id AND l.invoice_id = i.id), 0)
    - coalesce((SELECT sum(p.amount) FROM payments p
                WHERE p.tenant_id = i.tenant_id AND p.invoice_id = i.id), 0) AS balance
  FROM invoices i
  WHERE i.tenant_id = app_current_tenant() AND i.status IN ('sent', 'partially_paid')
), paid AS (
  SELECT i.currency, sum(p.amount) AS amount
  FROM payments p JOIN invoices i ON i.tenant_id = p.tenant_id AND i.id = p.invoice_id
  WHERE p.tenant_id = app_current_tenant() AND p.paid_on >= date_trunc('month', @today::date)
  GROUP BY i.currency
), owed AS (
  SELECT currency, sum(balance) AS outstanding,
    coalesce(sum(balance) FILTER (WHERE due_date < @today), 0) AS overdue
  FROM open GROUP BY currency
)
SELECT
  (SELECT count(*) FROM invoices WHERE tenant_id = app_current_tenant() AND status = 'draft')::int,
  (SELECT count(*) FROM open WHERE due_date < @today)::int,
  coalesce((SELECT jsonb_agg(jsonb_build_object(
      'Currency', c.currency,
      'Outstanding', coalesce(o.outstanding, 0),
      'Overdue', coalesce(o.overdue, 0),
      'PaidThisMonth', coalesce(p.amount, 0)) ORDER BY c.currency)
    FROM (SELECT currency FROM owed UNION SELECT currency FROM paid) c
    LEFT JOIN owed o ON o.currency = c.currency
    LEFT JOIN paid p ON p.currency = c.currency), '[]')`

func (r *repo) Summary(ctx context.Context, today time.Time) (app.Summary, error) {
	var s app.Summary
	err := r.tx.QueryRow(ctx, summarySQL, pgx.NamedArgs{"today": today}).Scan(&s.Drafts, &s.OverdueCount, &s.Totals)
	return s, err
}

const getInvoiceSQL = `
SELECT id, coalesce(number, ''), status, client_id, currency, issue_date, due_date, notes, reference,
  bill_to_name, bill_to_email, bill_to_phone, bill_to_address, issued_at, voided_at, created_at, updated_at
FROM invoices WHERE tenant_id = app_current_tenant() AND id = $1`

const getLinesSQL = `
SELECT id, item_id, name, description, (quantity * 1000)::bigint, unit, unit_price, serial_number,
  warranty_months, warranty_expires_on
FROM invoice_lines WHERE tenant_id = app_current_tenant() AND invoice_id = $1
ORDER BY position`

const getPaymentsSQL = `
SELECT id, amount, method, paid_on, reference, created_by, created_at
FROM payments WHERE tenant_id = app_current_tenant() AND invoice_id = $1
ORDER BY paid_on, created_at, id`

const getHistorySQL = `
SELECT from_status, to_status, actor_user_id, source, note, created_at
FROM status_history
WHERE tenant_id = app_current_tenant() AND entity_type = 'invoice' AND entity_id = $1
ORDER BY created_at, id`

func (r *repo) Get(ctx context.Context, id uuid.UUID, forUpdate bool) (domain.Invoice, error) {
	q := getInvoiceSQL
	if forUpdate {
		q += ` FOR UPDATE`
	}
	var (
		inv                                      domain.Invoice
		billName, billEmail, billPhone, billAddr *string
	)
	err := r.tx.QueryRow(ctx, q, id).Scan(&inv.ID, &inv.Number, &inv.Status, &inv.ClientID, &inv.Currency,
		&inv.IssueDate, &inv.DueDate, &inv.Notes, &inv.Reference, &billName, &billEmail, &billPhone, &billAddr,
		&inv.IssuedAt, &inv.VoidedAt, &inv.CreatedAt, &inv.UpdatedAt)
	if err != nil {
		return inv, err
	}
	if billName != nil {
		inv.BillTo = &domain.BillTo{Name: *billName, Email: deref(billEmail), Phone: deref(billPhone), Address: deref(billAddr)}
	}

	rows, _ := r.tx.Query(ctx, getLinesSQL, id)
	if inv.Lines, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Line, error) {
		var l domain.Line
		err := row.Scan(&l.ID, &l.ItemID, &l.Name, &l.Description, &l.Quantity, &l.Unit, &l.UnitPrice,
			&l.SerialNumber, &l.WarrantyMonths, &l.WarrantyExpiresOn)
		return l, err
	}); err != nil {
		return inv, err
	}

	rows, _ = r.tx.Query(ctx, getPaymentsSQL, id)
	if inv.Payments, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Payment, error) {
		var p domain.Payment
		err := row.Scan(&p.ID, &p.Amount, &p.Method, &p.PaidOn, &p.Reference, &p.CreatedBy, &p.CreatedAt)
		return p, err
	}); err != nil {
		return inv, err
	}

	rows, _ = r.tx.Query(ctx, getHistorySQL, id)
	inv.History, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.StatusChange, error) {
		var c domain.StatusChange
		err := row.Scan(&c.From, &c.To, &c.ActorID, &c.Source, &c.Note, &c.CreatedAt)
		return c, err
	})
	return inv, err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

const insertDraftSQL = `
INSERT INTO invoices (tenant_id, client_id, currency, issue_date, due_date, notes, reference, created_by, updated_by)
VALUES (app_current_tenant(), @client_id, @currency, @issue_date, @due_date, @notes, @reference, app_current_user(), app_current_user())
RETURNING id`

func (r *repo) InsertDraft(ctx context.Context, currency string, d domain.Draft) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.tx.QueryRow(ctx, insertDraftSQL, pgx.NamedArgs{
		"client_id": d.ClientID, "currency": currency, "issue_date": d.IssueDate, "due_date": d.DueDate, "notes": d.Notes,
		"reference": d.Reference,
	}).Scan(&id)
	return id, err
}

const updateDraftSQL = `
UPDATE invoices SET client_id = @client_id, issue_date = @issue_date, due_date = @due_date, notes = @notes,
  reference = @reference, updated_by = app_current_user()
WHERE tenant_id = app_current_tenant() AND id = @id AND status = 'draft'`

func (r *repo) UpdateDraft(ctx context.Context, id uuid.UUID, d domain.Draft) error {
	_, err := r.tx.Exec(ctx, updateDraftSQL, pgx.NamedArgs{
		"id": id, "client_id": d.ClientID, "issue_date": d.IssueDate, "due_date": d.DueDate, "notes": d.Notes,
		"reference": d.Reference,
	})
	return err
}

const deleteLinesSQL = `DELETE FROM invoice_lines WHERE tenant_id = app_current_tenant() AND invoice_id = $1`

const insertLineSQL = `
INSERT INTO invoice_lines (tenant_id, invoice_id, position, item_id, name, description, quantity, unit,
  unit_price, serial_number, warranty_months, warranty_expires_on)
VALUES (app_current_tenant(), @invoice_id, @position, @item_id, @name, @description, @quantity::bigint / 1000.0,
  @unit, @unit_price, @serial_number, @warranty_months, @warranty_expires_on)`

func (r *repo) ReplaceLines(ctx context.Context, id uuid.UUID, lines []domain.Line) error {
	b := &pgx.Batch{}
	b.Queue(deleteLinesSQL, id)
	for i, l := range lines {
		b.Queue(insertLineSQL, pgx.NamedArgs{
			"invoice_id": id, "position": i, "item_id": l.ItemID, "name": l.Name, "description": l.Description,
			"quantity": int64(l.Quantity), "unit": l.Unit, "unit_price": l.UnitPrice, "serial_number": l.SerialNumber,
			"warranty_months": l.WarrantyMonths, "warranty_expires_on": l.WarrantyExpiresOn,
		})
	}
	return r.tx.SendBatch(ctx, b).Close()
}

const deleteDraftSQL = `DELETE FROM invoices WHERE tenant_id = app_current_tenant() AND id = $1 AND status = 'draft'`

func (r *repo) DeleteDraft(ctx context.Context, id uuid.UUID) error {
	_, err := r.tx.Exec(ctx, deleteDraftSQL, id)
	return err
}

// The counter row lock serializes issuing per workspace, and a rollback also rolls the
// counter back, so numbers have no gaps (decision 0001).
const nextNumberSQL = `
UPDATE workspace_counters SET next_value = next_value + 1
WHERE tenant_id = app_current_tenant() AND kind = 'invoice'
RETURNING next_value - 1`

func (r *repo) NextNumber(ctx context.Context) (int64, error) {
	var n int64
	err := r.tx.QueryRow(ctx, nextNumberSQL).Scan(&n)
	return n, err
}

const markIssuedSQL = `
UPDATE invoices SET status = 'sent', number = @number, number_seq = @seq, issue_date = @issue_date,
  bill_to_name = @bill_to_name, bill_to_email = @bill_to_email, bill_to_phone = @bill_to_phone,
  bill_to_address = @bill_to_address, issued_at = now(), updated_by = app_current_user()
WHERE tenant_id = app_current_tenant() AND id = @id AND status = 'draft'`

func (r *repo) MarkIssued(ctx context.Context, id uuid.UUID, is app.Issued) error {
	_, err := r.tx.Exec(ctx, markIssuedSQL, pgx.NamedArgs{
		"id": id, "number": is.Number, "seq": is.Seq, "issue_date": is.IssueDate,
		"bill_to_name": is.BillTo.Name, "bill_to_email": is.BillTo.Email,
		"bill_to_phone": is.BillTo.Phone, "bill_to_address": is.BillTo.Address,
	})
	return err
}

const setStatusSQL = `
UPDATE invoices SET status = @status,
  voided_at = CASE WHEN @status = 'void' THEN now() ELSE voided_at END,
  updated_by = app_current_user()
WHERE tenant_id = app_current_tenant() AND id = @id`

func (r *repo) SetStatus(ctx context.Context, id uuid.UUID, s domain.Status) error {
	_, err := r.tx.Exec(ctx, setStatusSQL, pgx.NamedArgs{"id": id, "status": string(s)})
	return err
}

const insertPaymentSQL = `
INSERT INTO payments (tenant_id, invoice_id, amount, method, paid_on, reference, created_by)
VALUES (app_current_tenant(), @invoice_id, @amount, @method, @paid_on, @reference, app_current_user())
RETURNING id, created_by, created_at`

func (r *repo) InsertPayment(ctx context.Context, invoiceID uuid.UUID, p domain.Payment) (domain.Payment, error) {
	err := r.tx.QueryRow(ctx, insertPaymentSQL, pgx.NamedArgs{
		"invoice_id": invoiceID, "amount": p.Amount, "method": p.Method, "paid_on": p.PaidOn, "reference": p.Reference,
	}).Scan(&p.ID, &p.CreatedBy, &p.CreatedAt)
	return p, err
}

const deletePaymentSQL = `
DELETE FROM payments WHERE tenant_id = app_current_tenant() AND invoice_id = $1 AND id = $2`

func (r *repo) DeletePayment(ctx context.Context, invoiceID, paymentID uuid.UUID) (bool, error) {
	tag, err := r.tx.Exec(ctx, deletePaymentSQL, invoiceID, paymentID)
	return tag.RowsAffected() == 1, err
}

const addHistorySQL = `
INSERT INTO status_history (tenant_id, entity_type, entity_id, from_status, to_status, actor_user_id, source, note)
VALUES (app_current_tenant(), 'invoice', @id, @from, @to, app_current_user(), @source, @note)`

func (r *repo) AddHistory(ctx context.Context, invoiceID uuid.UUID, from *domain.Status, to domain.Status, note string) error {
	var fromStr *string
	if from != nil {
		s := string(*from)
		fromStr = &s
	}
	_, err := r.tx.Exec(ctx, addHistorySQL, pgx.NamedArgs{
		"id": invoiceID, "from": fromStr, "to": string(to), "source": string(reqctx.SourceOf(ctx)), "note": note,
	})
	return err
}

func (r *repo) Audit(ctx context.Context, e audit.Entry) error { return audit.Write(ctx, r.tx, e) }
