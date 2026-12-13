package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	billing "github.com/blazeisclone/chamilion-platform/internal/billing/app"
	"github.com/blazeisclone/chamilion-platform/internal/billing/domain"
	"github.com/blazeisclone/chamilion-platform/internal/platform/errs"
)

// Dates are calendar days without a time zone, so they travel as "YYYY-MM-DD".
func formatDate(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.DateOnly)
	return &s
}

func parseDate(field string, s *string) (*time.Time, error) {
	if s == nil || *s == "" {
		return nil, nil
	}
	t, err := time.Parse(time.DateOnly, *s)
	if err != nil {
		return nil, errs.Validation(map[string]string{field: "must be a date like 2026-03-31"})
	}
	return &t, nil
}

// Quantities travel as JSON numbers but are read from their text (json.Number), never
// through a float, so 0.1 stays exactly 0.1.
func parseQuantity(field string, n json.Number) (domain.Quantity, error) {
	q, ok := domain.ParseQuantity(n.String())
	if !ok {
		return 0, errs.Validation(map[string]string{field: "must be a number with at most 3 decimals, like 2 or 1.5"})
	}
	return q, nil
}

type totalsDTO struct {
	Total   int64 `json:"total"`
	Paid    int64 `json:"paid"`
	Balance int64 `json:"balance"`
}

type invoiceSummaryDTO struct {
	ID        uuid.UUID  `json:"id"`
	Number    string     `json:"number"`
	Status    string     `json:"status"`
	Overdue   bool       `json:"overdue"`
	ClientID  *uuid.UUID `json:"client_id"`
	Currency  string     `json:"currency"`
	IssueDate *string    `json:"issue_date"`
	DueDate   *string    `json:"due_date"`
	totalsDTO
	CreatedAt time.Time `json:"created_at"`
}

type lineDTO struct {
	ID                uuid.UUID   `json:"id"`
	ItemID            *uuid.UUID  `json:"item_id"`
	Name              string      `json:"name"`
	Description       string      `json:"description"`
	Quantity          json.Number `json:"quantity"`
	Unit              string      `json:"unit"`
	UnitPrice         int64       `json:"unit_price"`
	Amount            int64       `json:"amount"`
	SerialNumber      string      `json:"serial_number"`
	WarrantyMonths    *int        `json:"warranty_months"`
	WarrantyExpiresOn *string     `json:"warranty_expires_on"`
}

type paymentDTO struct {
	ID        uuid.UUID `json:"id"`
	Amount    int64     `json:"amount"`
	Method    string    `json:"method"`
	PaidOn    string    `json:"paid_on"`
	Reference string    `json:"reference"`
	CreatedBy uuid.UUID `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

type statusChangeDTO struct {
	From      *string    `json:"from"`
	To        string     `json:"to"`
	ActorID   *uuid.UUID `json:"actor_id"`
	Source    string     `json:"source"`
	Note      string     `json:"note"`
	CreatedAt time.Time  `json:"created_at"`
}

type billToDTO struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Address string `json:"address"`
}

type invoiceDTO struct {
	ID        uuid.UUID  `json:"id"`
	Number    string     `json:"number"`
	Status    string     `json:"status"`
	Overdue   bool       `json:"overdue"`
	ClientID  *uuid.UUID `json:"client_id"`
	Currency  string     `json:"currency"`
	IssueDate *string    `json:"issue_date"`
	DueDate   *string    `json:"due_date"`
	Notes     string     `json:"notes"`
	Reference string     `json:"reference"`
	BillTo    *billToDTO `json:"bill_to"`
	totalsDTO
	Lines     []lineDTO         `json:"lines"`
	Payments  []paymentDTO      `json:"payments"`
	History   []statusChangeDTO `json:"history"`
	IssuedAt  *time.Time        `json:"issued_at"`
	VoidedAt  *time.Time        `json:"voided_at"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

func (s *Server) toInvoiceDTO(inv domain.Invoice) invoiceDTO {
	t := inv.Totals()
	out := invoiceDTO{ID: inv.ID, Number: inv.Number, Status: string(inv.Status), Overdue: inv.Overdue(s.billing.Today()),
		ClientID: inv.ClientID, Currency: inv.Currency, IssueDate: formatDate(inv.IssueDate), DueDate: formatDate(inv.DueDate),
		Notes: inv.Notes, Reference: inv.Reference, totalsDTO: totalsDTO{Total: t.Total, Paid: t.Paid, Balance: t.Balance},
		Lines: make([]lineDTO, len(inv.Lines)), Payments: make([]paymentDTO, len(inv.Payments)),
		History: make([]statusChangeDTO, len(inv.History)), IssuedAt: inv.IssuedAt, VoidedAt: inv.VoidedAt,
		CreatedAt: inv.CreatedAt, UpdatedAt: inv.UpdatedAt}
	if b := inv.BillTo; b != nil {
		out.BillTo = &billToDTO{Name: b.Name, Email: b.Email, Phone: b.Phone, Address: b.Address}
	}
	for i, l := range inv.Lines {
		out.Lines[i] = lineDTO{ID: l.ID, ItemID: l.ItemID, Name: l.Name, Description: l.Description,
			Quantity: json.Number(l.Quantity.String()), Unit: l.Unit, UnitPrice: l.UnitPrice, Amount: l.Amount(), SerialNumber: l.SerialNumber,
			WarrantyMonths: l.WarrantyMonths, WarrantyExpiresOn: formatDate(l.WarrantyExpiresOn)}
	}
	for i, p := range inv.Payments {
		out.Payments[i] = paymentDTO{ID: p.ID, Amount: p.Amount, Method: p.Method, PaidOn: p.PaidOn.Format(time.DateOnly),
			Reference: p.Reference, CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt}
	}
	for i, c := range inv.History {
		var from *string
		if c.From != nil {
			f := string(*c.From)
			from = &f
		}
		out.History[i] = statusChangeDTO{From: from, To: string(c.To), ActorID: c.ActorID, Source: c.Source,
			Note: c.Note, CreatedAt: c.CreatedAt}
	}
	return out
}

type summaryDTO struct {
	Drafts       int                 `json:"drafts"`
	OverdueCount int                 `json:"overdue_count"`
	Totals       []currencyTotalsDTO `json:"totals"`
}

type currencyTotalsDTO struct {
	Currency      string `json:"currency"`
	Outstanding   int64  `json:"outstanding"`
	Overdue       int64  `json:"overdue"`
	PaidThisMonth int64  `json:"paid_this_month"`
}

func (s *Server) getSummary(w http.ResponseWriter, r *http.Request) error {
	sum, err := s.billing.Summary(r.Context())
	if err != nil {
		return err
	}
	out := summaryDTO{Drafts: sum.Drafts, OverdueCount: sum.OverdueCount, Totals: make([]currencyTotalsDTO, len(sum.Totals))}
	for i, t := range sum.Totals {
		out.Totals[i] = currencyTotalsDTO(t)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) listInvoices(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	f := billing.ListFilter{Overdue: q.Get("overdue") == "true"}
	if v := q.Get("status"); v != "" {
		st := domain.Status(v)
		f.Status = &st
	}
	if v := q.Get("client_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return errs.Validation(map[string]string{"client_id": "must be a UUID"})
		}
		f.ClientID = &id
	}
	list, err := s.billing.List(r.Context(), f)
	if err != nil {
		return err
	}
	today := s.billing.Today()
	out := listDTO[invoiceSummaryDTO]{Items: make([]invoiceSummaryDTO, len(list))}
	for i, v := range list {
		overdue := domain.Invoice{Status: v.Status, DueDate: v.DueDate}.Overdue(today)
		out.Items[i] = invoiceSummaryDTO{ID: v.ID, Number: v.Number, Status: string(v.Status), Overdue: overdue,
			ClientID: v.ClientID, Currency: v.Currency, IssueDate: formatDate(v.IssueDate), DueDate: formatDate(v.DueDate),
			totalsDTO: totalsDTO{Total: v.Total, Paid: v.Paid, Balance: v.Total - v.Paid}, CreatedAt: v.CreatedAt}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

type lineInput struct {
	ItemID         *uuid.UUID  `json:"item_id"`
	Name           string      `json:"name"`
	Description    string      `json:"description"`
	Quantity       json.Number `json:"quantity"`
	Unit           string      `json:"unit"`
	UnitPrice      *int64      `json:"unit_price"`
	SerialNumber   string      `json:"serial_number"`
	WarrantyMonths *int        `json:"warranty_months"`
}

type draftInput struct {
	ClientID  *uuid.UUID  `json:"client_id"`
	IssueDate *string     `json:"issue_date"`
	DueDate   *string     `json:"due_date"`
	Notes     string      `json:"notes"`
	Reference string      `json:"reference"`
	Lines     []lineInput `json:"lines"`
}

func (in draftInput) toApp() (billing.DraftInput, error) {
	issue, err := parseDate("issue_date", in.IssueDate)
	if err != nil {
		return billing.DraftInput{}, err
	}
	due, err := parseDate("due_date", in.DueDate)
	if err != nil {
		return billing.DraftInput{}, err
	}
	d := billing.DraftInput{ClientID: in.ClientID, IssueDate: issue, DueDate: due, Notes: in.Notes,
		Reference: in.Reference, Lines: make([]billing.LineInput, len(in.Lines))}
	for i, l := range in.Lines {
		q, err := parseQuantity("lines["+strconv.Itoa(i)+"].quantity", l.Quantity)
		if err != nil {
			return billing.DraftInput{}, err
		}
		d.Lines[i] = billing.LineInput{ItemID: l.ItemID, Name: l.Name, Description: l.Description, Quantity: q,
			Unit: l.Unit, UnitPrice: l.UnitPrice, SerialNumber: l.SerialNumber, WarrantyMonths: l.WarrantyMonths}
	}
	return d, nil
}

func (s *Server) createInvoice(w http.ResponseWriter, r *http.Request) error {
	var in draftInput
	if err := decode(r, &in); err != nil {
		return err
	}
	d, err := in.toApp()
	if err != nil {
		return err
	}
	inv, err := s.billing.CreateDraft(r.Context(), d)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, s.toInvoiceDTO(inv))
	return nil
}

func (s *Server) getInvoice(w http.ResponseWriter, r *http.Request) error {
	id, err := pathUUID(r, "invoiceId")
	if err != nil {
		return err
	}
	inv, err := s.billing.Get(r.Context(), id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, s.toInvoiceDTO(inv))
	return nil
}

func (s *Server) updateInvoice(w http.ResponseWriter, r *http.Request) error {
	id, err := pathUUID(r, "invoiceId")
	if err != nil {
		return err
	}
	var in draftInput
	if err := decode(r, &in); err != nil {
		return err
	}
	d, err := in.toApp()
	if err != nil {
		return err
	}
	inv, err := s.billing.UpdateDraft(r.Context(), id, d)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, s.toInvoiceDTO(inv))
	return nil
}

func (s *Server) deleteInvoice(w http.ResponseWriter, r *http.Request) error {
	id, err := pathUUID(r, "invoiceId")
	if err != nil {
		return err
	}
	if err := s.billing.DeleteDraft(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) issueInvoice(w http.ResponseWriter, r *http.Request) error {
	id, err := pathUUID(r, "invoiceId")
	if err != nil {
		return err
	}
	var in struct {
		IssueDate *string `json:"issue_date"`
	}
	if err := decodeOptional(r, &in); err != nil {
		return err
	}
	day, err := parseDate("issue_date", in.IssueDate)
	if err != nil {
		return err
	}
	inv, err := s.billing.Issue(r.Context(), id, day)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, s.toInvoiceDTO(inv))
	return nil
}

func (s *Server) voidInvoice(w http.ResponseWriter, r *http.Request) error {
	id, err := pathUUID(r, "invoiceId")
	if err != nil {
		return err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decodeOptional(r, &in); err != nil {
		return err
	}
	inv, err := s.billing.Void(r.Context(), id, in.Reason)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, s.toInvoiceDTO(inv))
	return nil
}

func (s *Server) recordPayment(w http.ResponseWriter, r *http.Request) error {
	id, err := pathUUID(r, "invoiceId")
	if err != nil {
		return err
	}
	var in struct {
		Amount    int64   `json:"amount"`
		Method    string  `json:"method"`
		PaidOn    *string `json:"paid_on"`
		Reference string  `json:"reference"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	paidOn, err := parseDate("paid_on", in.PaidOn)
	if err != nil {
		return err
	}
	if paidOn == nil {
		today := s.billing.Today()
		paidOn = &today
	}
	inv, err := s.billing.RecordPayment(r.Context(), id, domain.Payment{Amount: in.Amount, Method: in.Method,
		PaidOn: *paidOn, Reference: in.Reference})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, s.toInvoiceDTO(inv))
	return nil
}

func (s *Server) deletePayment(w http.ResponseWriter, r *http.Request) error {
	invoiceID, err := pathUUID(r, "invoiceId")
	if err != nil {
		return err
	}
	paymentID, err := pathUUID(r, "paymentId")
	if err != nil {
		return err
	}
	inv, err := s.billing.DeletePayment(r.Context(), invoiceID, paymentID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, s.toInvoiceDTO(inv))
	return nil
}
