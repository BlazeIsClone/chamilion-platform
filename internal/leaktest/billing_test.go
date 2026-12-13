package leaktest

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

type lineResp struct {
	ItemID            *uuid.UUID  `json:"item_id"`
	Name              string      `json:"name"`
	Quantity          json.Number `json:"quantity"`
	Unit              string      `json:"unit"`
	UnitPrice         int64       `json:"unit_price"`
	Amount            int64       `json:"amount"`
	WarrantyMonths    *int        `json:"warranty_months"`
	WarrantyExpiresOn *string     `json:"warranty_expires_on"`
}

type invoiceDetail struct {
	ID        uuid.UUID `json:"id"`
	Number    string    `json:"number"`
	Status    string    `json:"status"`
	Overdue   bool      `json:"overdue"`
	Currency  string    `json:"currency"`
	Reference string    `json:"reference"`
	IssueDate *string   `json:"issue_date"`
	BillTo    *struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"bill_to"`
	Total    int64      `json:"total"`
	Paid     int64      `json:"paid"`
	Balance  int64      `json:"balance"`
	Lines    []lineResp `json:"lines"`
	Payments []idResp   `json:"payments"`
	History  []struct {
		From *string `json:"from"`
		To   string  `json:"to"`
	} `json:"history"`
}

type billingShop struct {
	owner, staff, viewer *client
	clientID, itemID     uuid.UUID
}

func newBillingShop(t *testing.T) billingShop {
	t.Helper()
	s := randSuffix()
	owner := as(t, "owner-"+s)
	ws := owner.createWorkspace("Shop " + s)
	owner = owner.in(ws.ID)
	owner.must("PATCH", "/v1/workspace", map[string]any{"invoice_prefix": "PC", "currency": "LKR",
		"track_serials_warranties": true}, 200, nil)
	staff, viewer := as(t, "staff-"+s), as(t, "viewer-"+s)
	join(t, owner, staff, "staff")
	join(t, owner, viewer, "viewer")

	b := billingShop{owner: owner, staff: staff.in(ws.ID), viewer: viewer.in(ws.ID)}
	var r idResp
	b.staff.must("POST", "/v1/clients", map[string]any{"name": "Nimal Perera", "email": "Nimal@Example.test"}, 201, &r)
	b.clientID = r.ID
	b.staff.must("POST", "/v1/items", map[string]any{"kind": "product", "name": "1TB SSD",
		"unit_price": 25_000_00, "default_warranty_months": 12}, 201, &r)
	b.itemID = r.ID
	return b
}

func (b billingShop) draft(t *testing.T, lines ...map[string]any) invoiceDetail {
	t.Helper()
	var inv invoiceDetail
	b.staff.must("POST", "/v1/invoices", map[string]any{"client_id": b.clientID, "lines": lines}, 201, &inv)
	return inv
}

func invPath(id uuid.UUID, rest string) string { return "/v1/invoices/" + id.String() + rest }

func TestInvoiceLifecycle(t *testing.T) {
	needDB(t)
	b := newBillingShop(t)

	b.viewer.must("POST", "/v1/clients", map[string]any{"name": "x"}, 403, nil)
	b.viewer.must("GET", "/v1/clients", nil, 200, nil)
	b.staff.must("POST", "/v1/invoices", map[string]any{"lines": []map[string]any{{"name": "Labour", "quantity": 1}}}, 422, nil)

	inv := b.draft(t,
		map[string]any{"item_id": b.itemID, "quantity": 2, "serial_number": "SN1"},
		map[string]any{"name": "Labour", "quantity": 1, "unit_price": 5_000_00},
	)
	if inv.Status != "draft" || inv.Number != "" || inv.Currency != "LKR" || inv.Total != 55_000_00 || inv.Balance != 55_000_00 {
		t.Fatalf("draft: %+v", inv)
	}
	if l := inv.Lines[0]; l.Name != "1TB SSD" || l.UnitPrice != 25_000_00 || l.WarrantyMonths == nil || *l.WarrantyMonths != 12 || l.WarrantyExpiresOn != nil {
		t.Fatalf("item defaults not copied: %+v", l)
	}

	b.staff.must("PUT", invPath(inv.ID, ""), map[string]any{"client_id": b.clientID, "issue_date": "2026-01-31",
		"due_date": "2026-03-01", "lines": []map[string]any{
			{"item_id": b.itemID, "quantity": 2, "unit_price": 24_000_00},
			{"name": "Labour", "quantity": 1, "unit_price": 5_000_00},
		}}, 200, &inv)
	if inv.Total != 53_000_00 {
		t.Fatalf("total after edit: %d", inv.Total)
	}

	b.viewer.must("POST", invPath(inv.ID, "/issue"), nil, 403, nil)
	b.staff.must("POST", invPath(inv.ID, "/issue"), nil, 200, &inv)
	if inv.Status != "sent" || inv.Number != "PC-00001" || *inv.IssueDate != "2026-01-31" {
		t.Fatalf("issued: %+v", inv)
	}
	if inv.BillTo == nil || inv.BillTo.Name != "Nimal Perera" || inv.BillTo.Email != "nimal@example.test" {
		t.Fatalf("bill-to snapshot: %+v", inv.BillTo)
	}
	if got := inv.Lines[0].WarrantyExpiresOn; got == nil || *got != "2027-01-31" {
		t.Fatalf("warranty expiry: %v", got)
	}
	if !inv.Overdue {
		t.Fatal("due 2026-03-01 should be overdue on the test date 2026-03-15")
	}

	b.staff.must("PATCH", "/v1/clients/"+b.clientID.String(), map[string]any{"name": "Renamed"}, 200, nil)
	b.staff.must("GET", invPath(inv.ID, ""), nil, 200, &inv)
	if inv.BillTo.Name != "Nimal Perera" {
		t.Fatal("issued invoice changed when the client was edited")
	}

	b.staff.must("PUT", invPath(inv.ID, ""), map[string]any{"notes": "x"}, 409, nil)
	b.staff.must("DELETE", invPath(inv.ID, ""), nil, 409, nil)
	b.staff.must("POST", invPath(inv.ID, "/issue"), nil, 409, nil)
	if _, err := env.Super.Exec(context.Background(),
		"UPDATE invoice_lines SET unit_price = 1 WHERE invoice_id = $1", inv.ID); err == nil {
		t.Fatal("database allowed changing a line of an issued invoice")
	}

	pay := func(amount int64, want int) {
		t.Helper()
		b.staff.must("POST", invPath(inv.ID, "/payments"), map[string]any{"amount": amount, "method": "cash"}, want, &inv)
	}
	pay(53_000_01, 409)
	b.viewer.must("POST", invPath(inv.ID, "/payments"), map[string]any{"amount": 1, "method": "cash"}, 403, nil)
	pay(20_000_00, 201)
	if inv.Status != "partially_paid" || inv.Balance != 33_000_00 {
		t.Fatalf("after partial payment: %+v", inv)
	}
	var list struct{ Items []invoiceDetail }
	b.viewer.must("GET", "/v1/invoices?overdue=true", nil, 200, &list)
	if len(list.Items) != 1 || list.Items[0].ID != inv.ID || list.Items[0].Paid != 20_000_00 {
		t.Fatalf("overdue list: %+v", list.Items)
	}
	var sum struct {
		Drafts       int `json:"drafts"`
		OverdueCount int `json:"overdue_count"`
		Totals       []struct {
			Currency      string `json:"currency"`
			Outstanding   int64  `json:"outstanding"`
			Overdue       int64  `json:"overdue"`
			PaidThisMonth int64  `json:"paid_this_month"`
		} `json:"totals"`
	}
	b.viewer.must("GET", "/v1/summary", nil, 200, &sum)
	if sum.OverdueCount != 1 || len(sum.Totals) != 1 {
		t.Fatalf("summary: %+v", sum)
	}
	if got := sum.Totals[0]; got.Currency != "LKR" || got.Outstanding != 33_000_00 || got.Overdue != 33_000_00 || got.PaidThisMonth != 20_000_00 {
		t.Fatalf("summary totals: %+v", got)
	}
	pay(33_000_00, 201)
	if inv.Status != "paid" || inv.Balance != 0 || inv.Overdue {
		t.Fatalf("after full payment: %+v", inv)
	}
	b.staff.must("POST", invPath(inv.ID, "/void"), nil, 409, nil)

	b.staff.must("DELETE", invPath(inv.ID, "/payments/"+inv.Payments[1].ID.String()), nil, 200, &inv)
	if inv.Status != "partially_paid" {
		t.Fatalf("after deleting a payment: %s", inv.Status)
	}
	b.staff.must("DELETE", invPath(inv.ID, "/payments/"+inv.Payments[0].ID.String()), nil, 200, &inv)
	b.staff.must("POST", invPath(inv.ID, "/void"), map[string]any{"reason": "wrong customer"}, 200, &inv)
	if inv.Status != "void" {
		t.Fatalf("void: %s", inv.Status)
	}
	pay(1, 409)

	var statuses []string
	for _, h := range inv.History {
		statuses = append(statuses, h.To)
	}
	want := []string{"draft", "sent", "partially_paid", "paid", "partially_paid", "sent", "void"}
	if !slices.Equal(statuses, want) {
		t.Fatalf("history %v, want %v", statuses, want)
	}

	next := b.draft(t, map[string]any{"name": "Labour", "quantity": 1, "unit_price": 100})
	b.staff.must("POST", invPath(next.ID, "/issue"), map[string]any{"issue_date": "2026-03-15"}, 200, &next)
	if next.Number != "PC-00002" {
		t.Fatalf("second number: %s", next.Number)
	}

	gone := b.draft(t)
	b.staff.must("POST", invPath(gone.ID, "/issue"), nil, 409, nil)
	b.staff.must("DELETE", invPath(gone.ID, ""), nil, 204, nil)
	b.staff.must("GET", invPath(gone.ID, ""), nil, 404, nil)

	b.staff.must("PATCH", "/v1/clients/"+b.clientID.String(), map[string]any{"archived": true}, 200, nil)
	b.staff.must("POST", "/v1/invoices", map[string]any{"client_id": b.clientID}, 422, nil)
}

func TestConcurrentIssueNumbersHaveNoGaps(t *testing.T) {
	needDB(t)
	b := newBillingShop(t)
	const n = 10
	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = b.draft(t, map[string]any{"item_id": b.itemID, "quantity": 1}).ID
	}

	numbers := make([]string, n)
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() {
			c := *b.staff
			status, raw := c.do("POST", invPath(id, "/issue"), nil)
			if status != 200 {
				t.Errorf("issue %d: status %d: %s", i, status, raw)
				return
			}
			var inv invoiceDetail
			if err := json.Unmarshal(raw, &inv); err != nil {
				t.Error(err)
			}
			numbers[i] = inv.Number
		})
	}
	wg.Wait()

	slices.Sort(numbers)
	for i, got := range numbers {
		if want := fmt.Sprintf("PC-%05d", i+1); got != want {
			t.Fatalf("numbers %v: position %d is %q, want %q", numbers, i, got, want)
		}
	}
}

// A business that sells by the hour or by weight, with serial numbers and warranties off.
func TestLinesForAnyTrade(t *testing.T) {
	needDB(t)
	b := newBillingShop(t)
	b.owner.must("PATCH", "/v1/workspace", map[string]any{"track_serials_warranties": false}, 200, nil)
	b.staff.must("PATCH", "/v1/workspace", map[string]any{"track_serials_warranties": true}, 403, nil)
	var r idResp
	b.staff.must("POST", "/v1/items", map[string]any{"kind": "service", "name": "Design work",
		"unit": "hrs", "unit_price": 3_333, "default_warranty_months": 6}, 201, &r)
	design := r.ID

	b.staff.must("POST", "/v1/invoices", map[string]any{"lines": []map[string]any{
		{"item_id": design, "quantity": 1, "serial_number": "SN1"}}}, 422, nil)
	b.staff.must("POST", "/v1/invoices", map[string]any{"lines": []map[string]any{
		{"name": "x", "quantity": 1, "unit_price": 1, "warranty_months": 3}}}, 422, nil)
	for _, q := range []any{0, -1, 1.2345, 1e7, "abc"} {
		b.staff.must("POST", "/v1/invoices", map[string]any{"lines": []map[string]any{
			{"name": "x", "quantity": q, "unit_price": 1}}}, 422, nil)
	}
	b.staff.must("POST", "/v1/invoices", map[string]any{"reference": strings.Repeat("r", 101)}, 422, nil)

	var inv invoiceDetail
	b.staff.must("POST", "/v1/invoices", map[string]any{"client_id": b.clientID, "reference": " PO-7781 ",
		"lines": []map[string]any{
			{"item_id": design, "quantity": 1.5},
			{"name": "Rice", "quantity": 2.25, "unit": "kg", "unit_price": 33_333},
			{"name": "Labour", "quantity": 0.1, "unit_price": 5},
		}}, 201, &inv)
	l := inv.Lines
	if inv.Reference != "PO-7781" || l[0].Unit != "hrs" || l[0].Quantity != "1.5" || l[0].WarrantyMonths != nil {
		t.Fatalf("reference, unit or warranty default: %+v", inv)
	}
	// 1.5 x 33.33 = 49.995 -> 50.00; 2.25 x 333.33 = 749.9925 -> 749.99; 0.1 x 0.05 = 0.005 -> 0.01
	if l[0].Amount != 5_000 || l[1].Amount != 74_999 || l[2].Amount != 1 || l[1].Quantity != "2.25" || l[2].Quantity != "0.1" {
		t.Fatalf("line amounts: %+v", l)
	}
	if inv.Total != 80_000 {
		t.Fatalf("total: %d", inv.Total)
	}
	var list struct{ Items []invoiceDetail }
	b.staff.must("GET", "/v1/invoices", nil, 200, &list)
	if len(list.Items) != 1 || list.Items[0].Total != inv.Total {
		t.Fatalf("list total differs from the invoice: %+v", list.Items)
	}

	b.staff.must("POST", invPath(inv.ID, "/issue"), nil, 200, &inv)
	if _, err := env.Super.Exec(context.Background(),
		"UPDATE invoices SET reference = 'changed' WHERE id = $1", inv.ID); err == nil {
		t.Fatal("database allowed changing the reference of an issued invoice")
	}
}
