package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/blazeisclone/chamilion-platform/internal/billing/domain"
	"github.com/blazeisclone/chamilion-platform/internal/platform/audit"
)

// Directory is what billing needs from other contexts. cmd/api implements it over the
// clients, catalog and identity services, so billing never reads their tables.
type Directory interface {
	Client(ctx context.Context, id uuid.UUID) (ClientInfo, error)
	Item(ctx context.Context, id uuid.UUID) (ItemInfo, error)
	Workspace(ctx context.Context) (WorkspaceInfo, error)
}

type ClientInfo struct {
	Name, Email, Phone, Address string
	Archived                    bool
}

type ItemInfo struct {
	Name, Description, Unit string
	UnitPrice               int64
	DefaultWarrantyMonths   *int
	Archived                bool
}

type WorkspaceInfo struct {
	Currency, InvoicePrefix string
	TrackSerialsWarranties  bool
}

type Store interface {
	Tenant(ctx context.Context, fn func(Repo) error) error
}

type ListFilter struct {
	Status   *domain.Status
	ClientID *uuid.UUID
	Overdue  bool
	Today    time.Time
}

type InvoiceSummary struct {
	ID        uuid.UUID
	Number    string
	Status    domain.Status
	ClientID  *uuid.UUID
	Currency  string
	IssueDate *time.Time
	DueDate   *time.Time
	Total     int64
	Paid      int64
	CreatedAt time.Time
}

// Summary amounts are per currency: invoices keep the currency they were created in, so a
// workspace that changes currency must never have its amounts added together.
type Summary struct {
	Drafts       int
	OverdueCount int
	Totals       []CurrencyTotals
}

type CurrencyTotals struct {
	Currency      string
	Outstanding   int64
	Overdue       int64
	PaidThisMonth int64
}

type Issued struct {
	Number    string
	Seq       int64
	IssueDate time.Time
	BillTo    domain.BillTo
}

type Repo interface {
	List(ctx context.Context, f ListFilter) ([]InvoiceSummary, error)
	Summary(ctx context.Context, today time.Time) (Summary, error)
	// Get loads the invoice with its lines, payments and history. forUpdate locks the
	// invoice row, serializing every change to one invoice.
	Get(ctx context.Context, id uuid.UUID, forUpdate bool) (domain.Invoice, error)
	InsertDraft(ctx context.Context, currency string, d domain.Draft) (uuid.UUID, error)
	UpdateDraft(ctx context.Context, id uuid.UUID, d domain.Draft) error
	ReplaceLines(ctx context.Context, id uuid.UUID, lines []domain.Line) error
	DeleteDraft(ctx context.Context, id uuid.UUID) error
	NextNumber(ctx context.Context) (int64, error)
	MarkIssued(ctx context.Context, id uuid.UUID, is Issued) error
	SetStatus(ctx context.Context, id uuid.UUID, s domain.Status) error
	InsertPayment(ctx context.Context, invoiceID uuid.UUID, p domain.Payment) (domain.Payment, error)
	DeletePayment(ctx context.Context, invoiceID, paymentID uuid.UUID) (bool, error)
	AddHistory(ctx context.Context, invoiceID uuid.UUID, from *domain.Status, to domain.Status, note string) error
	Audit(ctx context.Context, e audit.Entry) error
}
