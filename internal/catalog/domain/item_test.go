package domain

import "testing"

func ptr[T any](v T) *T { return &v }

func TestApply(t *testing.T) {
	it, f := Item{}.Apply(Patch{Kind: ptr(KindProduct), Name: ptr(" SSD 1TB "), UnitPrice: ptr(int64(2500000)), DefaultWarrantyMonths: ptr(36)})
	if len(f) != 0 || it.Name != "SSD 1TB" || *it.DefaultWarrantyMonths != 36 {
		t.Fatalf("got %+v %v", it, f)
	}
	it, f = it.Apply(Patch{ClearWarranty: true})
	if len(f) != 0 || it.DefaultWarrantyMonths != nil || it.UnitPrice != 2500000 {
		t.Fatalf("clear warranty: %+v %v", it, f)
	}
	_, f = Item{}.Apply(Patch{Kind: ptr(Kind("rental")), Name: ptr("x"), UnitPrice: ptr(int64(-1)), DefaultWarrantyMonths: ptr(121)})
	for _, k := range []string{"kind", "unit_price", "default_warranty_months"} {
		if f[k] == "" {
			t.Errorf("want error for %s, got %v", k, f)
		}
	}
}
