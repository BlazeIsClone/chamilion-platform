package domain

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func date(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func ptr[T any](v T) *T { return &v }

func draft() Invoice {
	return Invoice{Status: StatusDraft, ClientID: ptr(uuid.New()), Lines: []Line{
		{Name: "SSD", Quantity: Whole(2), UnitPrice: 25_000_00, WarrantyMonths: ptr(12)},
		{Name: "Labour", Quantity: Whole(1), UnitPrice: 5_000_00},
	}}
}

func TestTotals(t *testing.T) {
	inv := draft()
	inv.Payments = []Payment{{Amount: 10_000_00}}
	if got := inv.Totals(); got != (Totals{Total: 55_000_00, Paid: 10_000_00, Balance: 45_000_00}) {
		t.Fatalf("totals = %+v", got)
	}
}

func TestIssue(t *testing.T) {
	issued, err := draft().Issue(date("2026-01-31"), BillTo{Name: "Kamal"})
	if err != nil {
		t.Fatal(err)
	}
	if issued.Status != StatusSent || issued.BillTo.Name != "Kamal" || !issued.IssueDate.Equal(date("2026-01-31")) {
		t.Fatalf("issued = %+v", issued)
	}
	if got := issued.Lines[0].WarrantyExpiresOn; got == nil || !got.Equal(date("2027-01-31")) {
		t.Fatalf("warranty expiry = %v", got)
	}
	if issued.Lines[1].WarrantyExpiresOn != nil {
		t.Fatal("line without warranty got an expiry")
	}

	if _, err := issued.Issue(date("2026-02-01"), BillTo{}); !errors.Is(err, ErrNotDraft) {
		t.Fatalf("re-issue: %v", err)
	}
	noClient := draft()
	noClient.ClientID = nil
	if _, err := noClient.Issue(date("2026-02-01"), BillTo{}); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("no client: %v", err)
	}
	noLines := draft()
	noLines.Lines = nil
	if _, err := noLines.Issue(date("2026-02-01"), BillTo{}); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("no lines: %v", err)
	}
	early := draft()
	early.DueDate = ptr(date("2026-01-01"))
	if _, err := early.Issue(date("2026-02-01"), BillTo{}); !errors.Is(err, ErrDueBeforeIssue) {
		t.Fatalf("due before issue: %v", err)
	}
}

func TestAddMonthsClampsToMonthEnd(t *testing.T) {
	for _, c := range []struct {
		from   string
		months int
		want   string
	}{
		{"2026-01-31", 1, "2026-02-28"},
		{"2028-01-31", 1, "2028-02-29"},
		{"2026-03-31", 6, "2026-09-30"},
		{"2026-05-15", 24, "2028-05-15"},
		{"2026-12-31", 2, "2027-02-28"},
	} {
		if got := AddMonths(date(c.from), c.months); !got.Equal(date(c.want)) {
			t.Errorf("%s + %d months = %s, want %s", c.from, c.months, got.Format(time.DateOnly), c.want)
		}
	}
}

func TestPaymentsDriveStatus(t *testing.T) {
	inv, _ := draft().Issue(date("2026-03-01"), BillTo{Name: "x"})
	if err := inv.CheckPayment(55_000_01); !errors.Is(err, ErrOverpayment) {
		t.Fatalf("overpayment: %v", err)
	}
	inv.Payments = []Payment{{Amount: 20_000_00}}
	if s := inv.StatusAfterPayments(); s != StatusPartiallyPaid {
		t.Fatalf("partial: %s", s)
	}
	inv.Payments = append(inv.Payments, Payment{Amount: 35_000_00})
	if s := inv.StatusAfterPayments(); s != StatusPaid {
		t.Fatalf("paid: %s", s)
	}
	inv.Payments = nil
	if s := inv.StatusAfterPayments(); s != StatusSent {
		t.Fatalf("no payments: %s", s)
	}
	if err := draft().CheckPayment(1); !errors.Is(err, ErrNotIssued) {
		t.Fatalf("payment on draft: %v", err)
	}
}

func TestVoid(t *testing.T) {
	inv, _ := draft().Issue(date("2026-03-01"), BillTo{Name: "x"})
	if err := inv.CheckVoid(); err != nil {
		t.Fatal(err)
	}
	inv.Payments = []Payment{{Amount: 1}}
	if err := inv.CheckVoid(); !errors.Is(err, ErrHasPayments) {
		t.Fatalf("void with payments: %v", err)
	}
	if err := draft().CheckVoid(); !errors.Is(err, ErrNotIssued) {
		t.Fatalf("void draft: %v", err)
	}
}

func TestOverdue(t *testing.T) {
	inv, _ := draft().Issue(date("2026-03-01"), BillTo{Name: "x"})
	inv.DueDate = ptr(date("2026-03-10"))
	if inv.Overdue(date("2026-03-10")) || !inv.Overdue(date("2026-03-11")) {
		t.Fatal("overdue boundary")
	}
	inv.Status = StatusPaid
	if inv.Overdue(date("2026-04-01")) {
		t.Fatal("paid invoice is never overdue")
	}
}

func TestDraftValidation(t *testing.T) {
	d := Draft{IssueDate: ptr(date("2026-03-10")), DueDate: ptr(date("2026-03-01")), Lines: []Line{
		{Name: "", Quantity: Whole(0), UnitPrice: -1},
		{Name: "big", Quantity: MaxQuantity, UnitPrice: MaxUnitPrice},
	}}
	f := d.Validate()
	for _, k := range []string{"due_date", "lines[0].name", "lines[0].quantity", "lines[0].unit_price", "lines[1].unit_price"} {
		if f[k] == "" {
			t.Errorf("want error for %s, got %v", k, f)
		}
	}
	if f := (Draft{Lines: []Line{{Name: "ok", Quantity: Whole(3), UnitPrice: 100}}}).Validate(); len(f) != 0 {
		t.Fatalf("valid draft rejected: %v", f)
	}
}

func TestParseQuantity(t *testing.T) {
	for in, want := range map[string]Quantity{"1": 1000, "1.5": 1500, "0.125": 125, "2.50": 2500, "1000000": MaxQuantity, "0": 0} {
		if got, ok := ParseQuantity(in); !ok || got != want {
			t.Errorf("ParseQuantity(%q) = %d, %v; want %d", in, got, ok, want)
		}
	}
	for _, in := range []string{"", ".5", "1.2345", "-1", "+1", "1e3", "1,5", " 1", "abc", "99999999999999999999", "1000001"} {
		if _, ok := ParseQuantity(in); ok {
			t.Errorf("ParseQuantity(%q) accepted", in)
		}
	}
}

func TestQuantityString(t *testing.T) {
	for q, want := range map[Quantity]string{1000: "1", 1500: "1.5", 125: "0.125", 2050: "2.05", MaxQuantity: "1000000"} {
		if got := q.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", q, got, want)
		}
	}
}

func TestAmountRoundsHalfUp(t *testing.T) {
	for _, c := range []struct {
		q     Quantity
		price int64
		want  int64
	}{
		{1500, 333, 500},                  // 499.5 -> 500
		{1500, 331, 497},                  // 496.5 -> 497
		{1250, 100, 125},                  // exact
		{333, 1, 0},                       // 0.333 -> 0
		{500, 1, 1},                       // 0.5 -> 1
		{MaxQuantity, MaxUnitPrice, 1e18}, // the caps still fit in int64
		{Quantity(1e13), MaxUnitPrice, math.MaxInt64}, // uncapped input past int64: reported as too large
	} {
		if got := (Line{Quantity: c.q, UnitPrice: c.price}).Amount(); got != c.want {
			t.Errorf("%s x %d = %d, want %d", c.q, c.price, got, c.want)
		}
	}
}

func TestDraftValidatesUnitAndReference(t *testing.T) {
	d := Draft{Reference: strings.Repeat("r", 101), Lines: []Line{{Name: "x", Quantity: 500, Unit: strings.Repeat("u", 21), UnitPrice: 1}}}
	f := d.Validate()
	if f["reference"] == "" || f["lines[0].unit"] == "" {
		t.Fatalf("want reference and unit errors, got %v", f)
	}
}
