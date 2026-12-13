package domain

import (
	"regexp"
	"slices"
	"strings"
)

var (
	slugRe     = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	prefixRe   = regexp.MustCompile(`^[A-Z0-9-]{1,10}$`)
	currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)
	emailRe    = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

// WorkspaceInput is validated before it reaches the database.
type WorkspaceInput struct {
	Name     string
	Slug     string
	Currency string
}

func (in WorkspaceInput) Validate() map[string]string {
	f := map[string]string{}
	if n := strings.TrimSpace(in.Name); n == "" || len(n) > 200 {
		f["name"] = "must be 1 to 200 characters"
	}
	if !slugRe.MatchString(in.Slug) {
		f["slug"] = "lowercase letters, digits and dashes, 1 to 63 characters"
	}
	if in.Currency != "" && !currencyRe.MatchString(in.Currency) {
		f["currency"] = "must be a 3-letter ISO code"
	}
	return f
}

// WorkspacePatch holds optional updates. Nil means unchanged.
type WorkspacePatch struct {
	Name               *string
	Currency           *string
	InvoicePrefix      *string
	QuotePrefix        *string
	PaymentDetailsText *string
}

func (p WorkspacePatch) Validate() map[string]string {
	f := map[string]string{}
	if p.Name != nil {
		if n := strings.TrimSpace(*p.Name); n == "" || len(n) > 200 {
			f["name"] = "must be 1 to 200 characters"
		}
	}
	if p.Currency != nil && !currencyRe.MatchString(*p.Currency) {
		f["currency"] = "must be a 3-letter ISO code"
	}
	if p.InvoicePrefix != nil && !prefixRe.MatchString(*p.InvoicePrefix) {
		f["invoice_prefix"] = "uppercase letters, digits and dashes, 1 to 10 characters"
	}
	if p.QuotePrefix != nil && !prefixRe.MatchString(*p.QuotePrefix) {
		f["quote_prefix"] = "uppercase letters, digits and dashes, 1 to 10 characters"
	}
	if p.PaymentDetailsText != nil && len(*p.PaymentDetailsText) > 2000 {
		f["payment_details_text"] = "must be at most 2000 characters"
	}
	return f
}

// RequiredPermissions returns what the patch needs: payment details are separately gated.
func (p WorkspacePatch) RequiredPermissions() []Permission {
	var ps []Permission
	if p.Name != nil || p.Currency != nil || p.InvoicePrefix != nil || p.QuotePrefix != nil {
		ps = append(ps, PermWorkspaceUpdate)
	}
	if p.PaymentDetailsText != nil {
		ps = append(ps, PermPaymentDetailsWrite)
	}
	return ps
}

func NormalizeEmail(s string) (string, bool) {
	e := strings.ToLower(strings.TrimSpace(s))
	return e, len(e) <= 320 && emailRe.MatchString(e)
}

// ChangedFields lists the field names present in the patch (for audit metadata).
func (p WorkspacePatch) ChangedFields() []string {
	var fs []string
	for name, set := range map[string]bool{
		"name": p.Name != nil, "currency": p.Currency != nil, "invoice_prefix": p.InvoicePrefix != nil,
		"quote_prefix": p.QuotePrefix != nil, "payment_details_text": p.PaymentDetailsText != nil,
	} {
		if set {
			fs = append(fs, name)
		}
	}
	slices.Sort(fs)
	return fs
}
