package domain

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusDraft         Status = "draft"
	StatusSent          Status = "sent"
	StatusPartiallyPaid Status = "partially_paid"
	StatusPaid          Status = "paid"
	StatusVoid          Status = "void"
)

// With at most MaxLines lines of at most MaxLineAmount each, a total stays far below the
// int64 limit, so totals never need overflow checks.
const (
	MaxLines        = 200
	MaxQuantity     = 1_000_000 * QuantityScale
	MaxUnitPrice    = 1_000_000_000_000
	MaxLineAmount   = 1_000_000_000_000_000
	MaxWarrantyMths = 120
	MaxUnitLen      = 20
	MaxReferenceLen = 100
)

// Quantity counts thousandths, so 1.5 hours is 1500: exact like money, never a float.
// The database stores the same value as numeric(10,3).
type Quantity int64

const QuantityScale = 1000

// ParseQuantity accepts plain decimals with at most three decimal places ("2", "1.5",
// "0.125"). Anything else, including exponents and signs, is rejected.
func ParseQuantity(s string) (Quantity, bool) {
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(frac) > 3 || strings.ContainsAny(whole+frac, "+-eE") {
		return 0, false
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w > MaxQuantity/QuantityScale {
		return 0, false
	}
	var f int64
	if frac != "" {
		if f, err = strconv.ParseInt(frac+strings.Repeat("0", 3-len(frac)), 10, 64); err != nil {
			return 0, false
		}
	}
	return Quantity(w*QuantityScale + f), true
}

func (q Quantity) String() string {
	whole, frac := int64(q)/QuantityScale, int64(q)%QuantityScale
	if frac == 0 {
		return strconv.FormatInt(whole, 10)
	}
	return strings.TrimRight(fmt.Sprintf("%d.%03d", whole, frac), "0")
}

func Whole(n int64) Quantity { return Quantity(n * QuantityScale) }

var (
	ErrNotDraft       = errors.New("only draft invoices can be changed")
	ErrNotIssued      = errors.New("the invoice has not been issued or is void")
	ErrIncomplete     = errors.New("an invoice needs a client and at least one line before it is issued")
	ErrHasPayments    = errors.New("an invoice with payments cannot be voided; delete the payments first")
	ErrOverpayment    = errors.New("the payment is larger than the balance")
	ErrDueBeforeIssue = errors.New("due date is before the issue date")
)

type Line struct {
	ID                uuid.UUID
	ItemID            *uuid.UUID
	Name              string
	Description       string
	Quantity          Quantity
	Unit              string
	UnitPrice         int64
	SerialNumber      string
	WarrantyMonths    *int
	WarrantyExpiresOn *time.Time
}

// Amount rounds half-up to the minor unit, the same as Postgres round() on these
// non-negative values, so stored-data totals in lists match the domain's. big.Int because
// quantity x price can pass int64 before validation has capped it; such a line reports
// MaxInt64 and fails validation.
func (l Line) Amount() int64 {
	p := new(big.Int).Mul(big.NewInt(int64(l.Quantity)), big.NewInt(l.UnitPrice))
	p.Add(p, big.NewInt(QuantityScale/2))
	p.Quo(p, big.NewInt(QuantityScale))
	if !p.IsInt64() {
		return math.MaxInt64
	}
	return p.Int64()
}

func (l Line) HasSerialOrWarranty() bool { return l.SerialNumber != "" || l.WarrantyMonths != nil }

type BillTo struct {
	Name, Email, Phone, Address string
}

type Payment struct {
	ID        uuid.UUID
	Amount    int64
	Method    string
	PaidOn    time.Time
	Reference string
	CreatedBy uuid.UUID
	CreatedAt time.Time
}

type StatusChange struct {
	From      *Status
	To        Status
	ActorID   *uuid.UUID
	Source    string
	Note      string
	CreatedAt time.Time
}

type Invoice struct {
	ID        uuid.UUID
	Number    string
	Status    Status
	ClientID  *uuid.UUID
	Currency  string
	IssueDate *time.Time
	DueDate   *time.Time
	Notes     string
	Reference string
	BillTo    *BillTo
	IssuedAt  *time.Time
	VoidedAt  *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time

	Lines    []Line
	Payments []Payment
	History  []StatusChange
}

type Totals struct {
	Total, Paid, Balance int64
}

// Totals are always derived from lines and payments, never stored or taken from input.
func (inv Invoice) Totals() Totals {
	var t Totals
	for _, l := range inv.Lines {
		t.Total += l.Amount()
	}
	for _, p := range inv.Payments {
		t.Paid += p.Amount
	}
	t.Balance = t.Total - t.Paid
	return t
}

// Overdue is derived, never stored (spec 9).
func (inv Invoice) Overdue(today time.Time) bool {
	return inv.DueDate != nil && inv.DueDate.Before(today) &&
		(inv.Status == StatusSent || inv.Status == StatusPartiallyPaid)
}

func (inv Invoice) IsIssued() bool {
	return inv.Status == StatusSent || inv.Status == StatusPartiallyPaid || inv.Status == StatusPaid
}

func FormatNumber(prefix string, seq int64) string { return fmt.Sprintf("%s-%05d", prefix, seq) }

// Draft is the complete editable state of a draft invoice. Saving a draft replaces all of
// it, lines included, so the UI submits the whole form rather than patching pieces.
type Draft struct {
	ClientID  *uuid.UUID
	IssueDate *time.Time
	DueDate   *time.Time
	Notes     string
	Reference string
	Lines     []Line
}

func (d *Draft) Normalize() {
	d.Notes = strings.TrimSpace(d.Notes)
	d.Reference = strings.TrimSpace(d.Reference)
	for i := range d.Lines {
		l := &d.Lines[i]
		l.Name = strings.TrimSpace(l.Name)
		l.Description = strings.TrimSpace(l.Description)
		l.Unit = strings.TrimSpace(l.Unit)
		l.SerialNumber = strings.TrimSpace(l.SerialNumber)
	}
}

func (d Draft) Validate() map[string]string {
	f := map[string]string{}
	if len(d.Notes) > 2000 {
		f["notes"] = "must be at most 2000 characters"
	}
	if len(d.Reference) > MaxReferenceLen {
		f["reference"] = fmt.Sprintf("must be at most %d characters", MaxReferenceLen)
	}
	if d.IssueDate != nil && d.DueDate != nil && d.DueDate.Before(*d.IssueDate) {
		f["due_date"] = "must not be before the issue date"
	}
	if len(d.Lines) > MaxLines {
		f["lines"] = fmt.Sprintf("at most %d lines", MaxLines)
		return f
	}
	for i, l := range d.Lines {
		k := fmt.Sprintf("lines[%d].", i)
		if n := len(l.Name); n == 0 || n > 200 {
			f[k+"name"] = "must be 1 to 200 characters"
		}
		if len(l.Description) > 2000 {
			f[k+"description"] = "must be at most 2000 characters"
		}
		if l.Quantity <= 0 || l.Quantity > MaxQuantity {
			f[k+"quantity"] = fmt.Sprintf("must be more than 0 and at most %d, with up to 3 decimals", MaxQuantity/QuantityScale)
		}
		if len(l.Unit) > MaxUnitLen {
			f[k+"unit"] = fmt.Sprintf("must be at most %d characters", MaxUnitLen)
		}
		if l.UnitPrice < 0 || l.UnitPrice > MaxUnitPrice {
			f[k+"unit_price"] = fmt.Sprintf("must be between 0 and %d (minor units)", int64(MaxUnitPrice))
		} else if l.Quantity > 0 && l.Quantity <= MaxQuantity && l.Amount() > MaxLineAmount {
			f[k+"unit_price"] = "quantity x unit price is too large"
		}
		if len(l.SerialNumber) > 100 {
			f[k+"serial_number"] = "must be at most 100 characters"
		}
		if m := l.WarrantyMonths; m != nil && (*m < 0 || *m > MaxWarrantyMths) {
			f[k+"warranty_months"] = fmt.Sprintf("must be between 0 and %d", MaxWarrantyMths)
		}
	}
	return f
}

// Issue returns the invoice as issued on issueDate: warranty expiries are fixed from the
// issue date, and the caller assigns the number in the same transaction.
func (inv Invoice) Issue(issueDate time.Time, billTo BillTo) (Invoice, error) {
	if inv.Status != StatusDraft {
		return inv, ErrNotDraft
	}
	if inv.ClientID == nil || len(inv.Lines) == 0 {
		return inv, ErrIncomplete
	}
	if inv.DueDate != nil && inv.DueDate.Before(issueDate) {
		return inv, ErrDueBeforeIssue
	}
	inv.IssueDate = &issueDate
	inv.BillTo = &billTo
	inv.Status = StatusSent
	lines := make([]Line, len(inv.Lines))
	for i, l := range inv.Lines {
		if l.WarrantyMonths != nil && *l.WarrantyMonths > 0 {
			exp := AddMonths(issueDate, *l.WarrantyMonths)
			l.WarrantyExpiresOn = &exp
		} else {
			l.WarrantyExpiresOn = nil
		}
		lines[i] = l
	}
	inv.Lines = lines
	return inv, nil
}

func (inv Invoice) CheckPayment(amount int64) error {
	if !inv.IsIssued() {
		return ErrNotIssued
	}
	if amount > inv.Totals().Balance {
		return ErrOverpayment
	}
	return nil
}

// StatusAfterPayments is the status an issued invoice must have for its current payments.
func (inv Invoice) StatusAfterPayments() Status {
	switch t := inv.Totals(); {
	case t.Paid == 0:
		return StatusSent
	case t.Balance <= 0:
		return StatusPaid
	default:
		return StatusPartiallyPaid
	}
}

func (inv Invoice) CheckVoid() error {
	if !inv.IsIssued() {
		return ErrNotIssued
	}
	if len(inv.Payments) > 0 {
		return ErrHasPayments
	}
	return nil
}

// AddMonths clamps to the last day of the target month. time.AddDate would carry the
// overflow instead (Jan 31 + 1 month = Mar 3), silently lengthening warranties.
func AddMonths(d time.Time, months int) time.Time {
	y, m, day := d.Date()
	first := time.Date(y, m+time.Month(months), 1, 0, 0, 0, 0, d.Location())
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(day, last), 0, 0, 0, 0, d.Location())
}

var PaymentMethods = []string{"cash", "bank_transfer", "card", "other"}

func (p *Payment) Normalize() { p.Reference = strings.TrimSpace(p.Reference) }

func (p Payment) Validate() map[string]string {
	f := map[string]string{}
	if p.Amount <= 0 || p.Amount > MaxLineAmount*MaxLines {
		f["amount"] = "must be a positive amount in minor units"
	}
	if !slices.Contains(PaymentMethods, p.Method) {
		f["method"] = "must be one of " + strings.Join(PaymentMethods, ", ")
	}
	if p.PaidOn.IsZero() {
		f["paid_on"] = "is required"
	}
	if len(p.Reference) > 200 {
		f["reference"] = "must be at most 200 characters"
	}
	return f
}
