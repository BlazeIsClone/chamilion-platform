package app

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/blazeisclone/chamilion-platform/internal/billing/domain"
	"github.com/blazeisclone/chamilion-platform/internal/identity"
	"github.com/blazeisclone/chamilion-platform/internal/platform/audit"
	"github.com/blazeisclone/chamilion-platform/internal/platform/errs"
)

type Service struct {
	store Store
	dir   Directory
	today func() time.Time
}

// today returns the current date in the deployment's time zone, so "issued today" and
// "overdue" match the calendar the business sees.
func NewService(store Store, dir Directory, today func() time.Time) *Service {
	return &Service{store: store, dir: dir, today: today}
}

func (s *Service) Today() time.Time { return s.today() }

func domainErr(err error) error {
	switch {
	case errors.Is(err, domain.ErrNotDraft):
		return errs.Conflict("invoice_not_draft", err.Error())
	case errors.Is(err, domain.ErrNotIssued):
		return errs.Conflict("invoice_not_issued", err.Error())
	case errors.Is(err, domain.ErrIncomplete):
		return errs.Conflict("invoice_incomplete", err.Error())
	case errors.Is(err, domain.ErrHasPayments):
		return errs.Conflict("invoice_has_payments", err.Error())
	case errors.Is(err, domain.ErrOverpayment):
		return errs.Conflict("overpayment", err.Error())
	case errors.Is(err, domain.ErrDueBeforeIssue):
		return errs.Validation(map[string]string{"due_date": "must not be before the issue date"})
	}
	return err
}

func (s *Service) List(ctx context.Context, f ListFilter) ([]InvoiceSummary, error) {
	if err := identity.Require(ctx, identity.PermBillingRead); err != nil {
		return nil, err
	}
	f.Today = s.today()
	var out []InvoiceSummary
	err := s.store.Tenant(ctx, func(r Repo) error {
		var err error
		out, err = r.List(ctx, f)
		return err
	})
	return out, errs.Normalize(err)
}

func (s *Service) Summary(ctx context.Context) (Summary, error) {
	if err := identity.Require(ctx, identity.PermBillingRead); err != nil {
		return Summary{}, err
	}
	var out Summary
	err := s.store.Tenant(ctx, func(r Repo) error {
		var err error
		out, err = r.Summary(ctx, s.today())
		return err
	})
	return out, errs.Normalize(err)
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (domain.Invoice, error) {
	if err := identity.Require(ctx, identity.PermBillingRead); err != nil {
		return domain.Invoice{}, err
	}
	var inv domain.Invoice
	err := s.store.Tenant(ctx, func(r Repo) error {
		var err error
		inv, err = r.Get(ctx, id, false)
		return err
	})
	return inv, errs.Normalize(err)
}

// DraftInput is a draft as submitted. A line's UnitPrice is optional only when it
// references an item, whose price is then copied.
type DraftInput struct {
	ClientID  *uuid.UUID
	IssueDate *time.Time
	DueDate   *time.Time
	Notes     string
	Reference string
	Lines     []LineInput
}

type LineInput struct {
	ItemID         *uuid.UUID
	Name           string
	Description    string
	Quantity       domain.Quantity
	Unit           string
	UnitPrice      *int64
	SerialNumber   string
	WarrantyMonths *int
}

// prepareDraft resolves catalog defaults and checks the client and items before any
// transaction opens: the directory calls run in their own transactions.
func (s *Service) prepareDraft(ctx context.Context, in DraftInput) (domain.Draft, WorkspaceInfo, error) {
	d := domain.Draft{ClientID: in.ClientID, IssueDate: in.IssueDate, DueDate: in.DueDate, Notes: in.Notes,
		Reference: in.Reference}
	ws, err := s.dir.Workspace(ctx)
	if err != nil {
		return d, ws, errs.Normalize(err)
	}
	if d.ClientID != nil {
		c, err := s.dir.Client(ctx, *d.ClientID)
		if err != nil {
			return d, ws, notFoundAs(err, "client_id", "unknown client")
		}
		if c.Archived {
			return d, ws, errs.Validation(map[string]string{"client_id": "the client is archived"})
		}
	}
	d.Lines = make([]domain.Line, len(in.Lines))
	for i, li := range in.Lines {
		key := "lines[" + strconv.Itoa(i) + "]."
		l := domain.Line{ItemID: li.ItemID, Name: strings.TrimSpace(li.Name), Description: li.Description,
			Quantity: li.Quantity, Unit: li.Unit, SerialNumber: li.SerialNumber, WarrantyMonths: li.WarrantyMonths}
		// The workspace setting is enforced here, not only hidden in the UI, so every
		// channel (API, AI tools) agrees on what a business records.
		if !ws.TrackSerialsWarranties && l.HasSerialOrWarranty() {
			return d, ws, errs.Validation(map[string]string{key + "serial_number": "serial numbers and warranties are turned off for this business"})
		}
		if li.UnitPrice != nil {
			l.UnitPrice = *li.UnitPrice
		}
		if li.ItemID != nil {
			it, err := s.dir.Item(ctx, *li.ItemID)
			if err != nil {
				return d, ws, notFoundAs(err, key+"item_id", "unknown item")
			}
			if it.Archived {
				return d, ws, errs.Validation(map[string]string{key + "item_id": "the item is archived"})
			}
			if l.Name == "" {
				l.Name = it.Name
			}
			if strings.TrimSpace(l.Description) == "" {
				l.Description = it.Description
			}
			if li.UnitPrice == nil {
				l.UnitPrice = it.UnitPrice
			}
			if strings.TrimSpace(l.Unit) == "" {
				l.Unit = it.Unit
			}
			if l.WarrantyMonths == nil && ws.TrackSerialsWarranties {
				l.WarrantyMonths = it.DefaultWarrantyMonths
			}
		} else if li.UnitPrice == nil {
			return d, ws, errs.Validation(map[string]string{key + "unit_price": "is required for a line without an item"})
		}
		d.Lines[i] = l
	}
	d.Normalize()
	if f := d.Validate(); len(f) > 0 {
		return d, ws, errs.Validation(f)
	}
	return d, ws, nil
}

func notFoundAs(err error, field, msg string) error {
	if e := errs.From(err); e.Kind == errs.KindNotFound {
		return errs.Validation(map[string]string{field: msg})
	}
	return err
}

func (s *Service) CreateDraft(ctx context.Context, in DraftInput) (domain.Invoice, error) {
	if err := identity.Require(ctx, identity.PermBillingWrite); err != nil {
		return domain.Invoice{}, err
	}
	d, ws, err := s.prepareDraft(ctx, in)
	if err != nil {
		return domain.Invoice{}, err
	}
	var inv domain.Invoice
	err = s.store.Tenant(ctx, func(r Repo) error {
		id, err := r.InsertDraft(ctx, ws.Currency, d)
		if err != nil {
			return err
		}
		if err := r.ReplaceLines(ctx, id, d.Lines); err != nil {
			return err
		}
		if err := r.AddHistory(ctx, id, nil, domain.StatusDraft, ""); err != nil {
			return err
		}
		if err := r.Audit(ctx, audit.Entry{Action: "invoice.created", TargetType: "invoice", TargetID: id.String()}); err != nil {
			return err
		}
		inv, err = r.Get(ctx, id, false)
		return err
	})
	return inv, errs.Normalize(err)
}

func (s *Service) UpdateDraft(ctx context.Context, id uuid.UUID, in DraftInput) (domain.Invoice, error) {
	if err := identity.Require(ctx, identity.PermBillingWrite); err != nil {
		return domain.Invoice{}, err
	}
	d, _, err := s.prepareDraft(ctx, in)
	if err != nil {
		return domain.Invoice{}, err
	}
	var inv domain.Invoice
	err = s.store.Tenant(ctx, func(r Repo) error {
		cur, err := r.Get(ctx, id, true)
		if err != nil {
			return err
		}
		if cur.Status != domain.StatusDraft {
			return domainErr(domain.ErrNotDraft)
		}
		if err := r.UpdateDraft(ctx, id, d); err != nil {
			return err
		}
		if err := r.ReplaceLines(ctx, id, d.Lines); err != nil {
			return err
		}
		if err := r.Audit(ctx, audit.Entry{Action: "invoice.updated", TargetType: "invoice", TargetID: id.String()}); err != nil {
			return err
		}
		inv, err = r.Get(ctx, id, false)
		return err
	})
	return inv, errs.Normalize(err)
}

func (s *Service) DeleteDraft(ctx context.Context, id uuid.UUID) error {
	if err := identity.Require(ctx, identity.PermBillingWrite); err != nil {
		return err
	}
	err := s.store.Tenant(ctx, func(r Repo) error {
		cur, err := r.Get(ctx, id, true)
		if err != nil {
			return err
		}
		if cur.Status != domain.StatusDraft {
			return domainErr(domain.ErrNotDraft)
		}
		if err := r.DeleteDraft(ctx, id); err != nil {
			return err
		}
		return r.Audit(ctx, audit.Entry{Action: "invoice.deleted", TargetType: "invoice", TargetID: id.String()})
	})
	return errs.Normalize(err)
}

func (s *Service) Issue(ctx context.Context, id uuid.UUID, issueDate *time.Time) (domain.Invoice, error) {
	if err := identity.Require(ctx, identity.PermBillingWrite); err != nil {
		return domain.Invoice{}, err
	}
	pre, err := s.Get(ctx, id)
	if err != nil {
		return domain.Invoice{}, err
	}
	if pre.Status != domain.StatusDraft {
		return domain.Invoice{}, domainErr(domain.ErrNotDraft)
	}
	if pre.ClientID == nil || len(pre.Lines) == 0 {
		return domain.Invoice{}, domainErr(domain.ErrIncomplete)
	}
	client, err := s.dir.Client(ctx, *pre.ClientID)
	if err != nil {
		return domain.Invoice{}, errs.Normalize(err)
	}
	if client.Archived {
		return domain.Invoice{}, errs.Validation(map[string]string{"client_id": "the client is archived"})
	}
	ws, err := s.dir.Workspace(ctx)
	if err != nil {
		return domain.Invoice{}, errs.Normalize(err)
	}
	day := s.today()
	if issueDate != nil {
		day = *issueDate
	} else if pre.IssueDate != nil {
		day = *pre.IssueDate
	}
	billTo := domain.BillTo{Name: client.Name, Email: client.Email, Phone: client.Phone, Address: client.Address}

	var inv domain.Invoice
	err = s.store.Tenant(ctx, func(r Repo) error {
		cur, err := r.Get(ctx, id, true)
		if err != nil {
			return err
		}
		// The client was read outside this transaction; a concurrent edit could have changed it.
		if cur.ClientID == nil || *cur.ClientID != *pre.ClientID {
			return errs.Conflict("invoice_changed", "the invoice changed while issuing; try again")
		}
		issued, err := cur.Issue(day, billTo)
		if err != nil {
			return domainErr(err)
		}
		if err := r.ReplaceLines(ctx, id, issued.Lines); err != nil {
			return err
		}
		seq, err := r.NextNumber(ctx)
		if err != nil {
			return err
		}
		number := domain.FormatNumber(ws.InvoicePrefix, seq)
		if err := r.MarkIssued(ctx, id, Issued{Number: number, Seq: seq, IssueDate: day, BillTo: billTo}); err != nil {
			return err
		}
		from := domain.StatusDraft
		if err := r.AddHistory(ctx, id, &from, domain.StatusSent, ""); err != nil {
			return err
		}
		if err := r.Audit(ctx, audit.Entry{Action: "invoice.issued", TargetType: "invoice", TargetID: id.String(),
			Metadata: map[string]any{"number": number}}); err != nil {
			return err
		}
		inv, err = r.Get(ctx, id, false)
		return err
	})
	return inv, errs.Normalize(err)
}

func (s *Service) Void(ctx context.Context, id uuid.UUID, reason string) (domain.Invoice, error) {
	if err := identity.Require(ctx, identity.PermBillingWrite); err != nil {
		return domain.Invoice{}, err
	}
	reason = strings.TrimSpace(reason)
	if len(reason) > 500 {
		return domain.Invoice{}, errs.Validation(map[string]string{"reason": "must be at most 500 characters"})
	}
	var inv domain.Invoice
	err := s.store.Tenant(ctx, func(r Repo) error {
		cur, err := r.Get(ctx, id, true)
		if err != nil {
			return err
		}
		if err := cur.CheckVoid(); err != nil {
			return domainErr(err)
		}
		if err := r.SetStatus(ctx, id, domain.StatusVoid); err != nil {
			return err
		}
		from := cur.Status
		if err := r.AddHistory(ctx, id, &from, domain.StatusVoid, reason); err != nil {
			return err
		}
		if err := r.Audit(ctx, audit.Entry{Action: "invoice.voided", TargetType: "invoice", TargetID: id.String(),
			Metadata: map[string]any{"reason": reason}}); err != nil {
			return err
		}
		inv, err = r.Get(ctx, id, false)
		return err
	})
	return inv, errs.Normalize(err)
}

func (s *Service) RecordPayment(ctx context.Context, invoiceID uuid.UUID, p domain.Payment) (domain.Invoice, error) {
	if err := identity.Require(ctx, identity.PermPaymentsRecord); err != nil {
		return domain.Invoice{}, err
	}
	p.Normalize()
	if f := p.Validate(); len(f) > 0 {
		return domain.Invoice{}, errs.Validation(f)
	}
	var inv domain.Invoice
	err := s.store.Tenant(ctx, func(r Repo) error {
		cur, err := r.Get(ctx, invoiceID, true)
		if err != nil {
			return err
		}
		if err := cur.CheckPayment(p.Amount); err != nil {
			return domainErr(err)
		}
		saved, err := r.InsertPayment(ctx, invoiceID, p)
		if err != nil {
			return err
		}
		cur.Payments = append(cur.Payments, saved)
		if err := s.syncStatus(ctx, r, invoiceID, cur); err != nil {
			return err
		}
		if err := r.Audit(ctx, audit.Entry{Action: "payment.recorded", TargetType: "invoice", TargetID: invoiceID.String(),
			Metadata: map[string]any{"payment_id": saved.ID, "amount": saved.Amount}}); err != nil {
			return err
		}
		inv, err = r.Get(ctx, invoiceID, false)
		return err
	})
	return inv, errs.Normalize(err)
}

func (s *Service) DeletePayment(ctx context.Context, invoiceID, paymentID uuid.UUID) (domain.Invoice, error) {
	if err := identity.Require(ctx, identity.PermPaymentsRecord); err != nil {
		return domain.Invoice{}, err
	}
	var inv domain.Invoice
	err := s.store.Tenant(ctx, func(r Repo) error {
		cur, err := r.Get(ctx, invoiceID, true)
		if err != nil {
			return err
		}
		ok, err := r.DeletePayment(ctx, invoiceID, paymentID)
		if err != nil {
			return err
		}
		if !ok {
			return errs.NotFound("payment")
		}
		var deleted domain.Payment
		kept := cur.Payments[:0:0]
		for _, p := range cur.Payments {
			if p.ID == paymentID {
				deleted = p
				continue
			}
			kept = append(kept, p)
		}
		cur.Payments = kept
		if err := s.syncStatus(ctx, r, invoiceID, cur); err != nil {
			return err
		}
		if err := r.Audit(ctx, audit.Entry{Action: "payment.deleted", TargetType: "invoice", TargetID: invoiceID.String(),
			Metadata: map[string]any{"payment_id": paymentID, "amount": deleted.Amount}}); err != nil {
			return err
		}
		inv, err = r.Get(ctx, invoiceID, false)
		return err
	})
	return inv, errs.Normalize(err)
}

func (s *Service) syncStatus(ctx context.Context, r Repo, id uuid.UUID, inv domain.Invoice) error {
	next := inv.StatusAfterPayments()
	if next == inv.Status {
		return nil
	}
	if err := r.SetStatus(ctx, id, next); err != nil {
		return err
	}
	from := inv.Status
	return r.AddHistory(ctx, id, &from, next, "")
}
