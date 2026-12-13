package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

type Kind string

const (
	KindProduct Kind = "product"
	KindService Kind = "service"
)

// Billing also caps line amounts and line counts, so invoice totals cannot overflow int64.
const MaxPrice int64 = 1_000_000_000_000

type Item struct {
	ID                    uuid.UUID
	Kind                  Kind
	Name                  string
	SKU                   string
	Description           string
	Unit                  string
	UnitPrice             int64
	DefaultWarrantyMonths *int
	TracksSerial          bool
	Archived              bool
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

// ClearWarranty distinguishes "remove the default warranty" from "leave it unchanged",
// which a nil DefaultWarrantyMonths cannot express on its own.
type Patch struct {
	Kind                  *Kind
	Name                  *string
	SKU                   *string
	Description           *string
	Unit                  *string
	UnitPrice             *int64
	DefaultWarrantyMonths *int
	ClearWarranty         bool
	TracksSerial          *bool
	Archived              *bool
}

func (it Item) Apply(p Patch) (Item, map[string]string) {
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = strings.TrimSpace(*v)
		}
	}
	if p.Kind != nil {
		it.Kind = *p.Kind
	}
	set(&it.Name, p.Name)
	set(&it.SKU, p.SKU)
	set(&it.Description, p.Description)
	set(&it.Unit, p.Unit)
	if p.TracksSerial != nil {
		it.TracksSerial = *p.TracksSerial
	}
	if p.UnitPrice != nil {
		it.UnitPrice = *p.UnitPrice
	}
	if p.ClearWarranty {
		it.DefaultWarrantyMonths = nil
	} else if p.DefaultWarrantyMonths != nil {
		m := *p.DefaultWarrantyMonths
		it.DefaultWarrantyMonths = &m
	}
	if p.Archived != nil {
		it.Archived = *p.Archived
	}

	f := map[string]string{}
	if it.Kind != KindProduct && it.Kind != KindService {
		f["kind"] = "must be product or service"
	}
	if n := len(it.Name); n == 0 || n > 200 {
		f["name"] = "must be 1 to 200 characters"
	}
	if len(it.SKU) > 100 {
		f["sku"] = "must be at most 100 characters"
	}
	if len(it.Description) > 2000 {
		f["description"] = "must be at most 2000 characters"
	}
	if len(it.Unit) > 20 {
		f["unit"] = "must be at most 20 characters"
	}
	if it.UnitPrice < 0 || it.UnitPrice > MaxPrice {
		f["unit_price"] = "must be between 0 and 1000000000000 (minor units)"
	}
	if m := it.DefaultWarrantyMonths; m != nil && (*m < 0 || *m > 120) {
		f["default_warranty_months"] = "must be between 0 and 120"
	}
	return it, f
}
