package domain

import "testing"

func ptr[T any](v T) *T { return &v }

func TestApplyNormalizesAndValidates(t *testing.T) {
	c, f := Client{}.Apply(Patch{Name: ptr("  Kamal Perera "), Email: ptr(" Kamal@Example.COM ")})
	if len(f) != 0 || c.Name != "Kamal Perera" || c.Email != "kamal@example.com" {
		t.Fatalf("got %+v %v", c, f)
	}
	if _, f := (Client{}).Apply(Patch{Name: ptr(" "), Email: ptr("not-an-email")}); f["name"] == "" || f["email"] == "" {
		t.Fatalf("want name and email errors, got %v", f)
	}
	c, f = c.Apply(Patch{Archived: ptr(true)})
	if len(f) != 0 || !c.Archived || c.Name != "Kamal Perera" {
		t.Fatalf("archive kept other fields: %+v %v", c, f)
	}
}
