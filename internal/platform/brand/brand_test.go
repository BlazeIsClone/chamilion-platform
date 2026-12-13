package brand

import (
	"strings"
	"testing"
)

func TestShippedBrandFilesAreValid(t *testing.T) {
	if _, err := Load("../../../config/brands/default.json"); err != nil {
		t.Fatal(err)
	}
}

func TestRejectsIncompleteAndUnknownFields(t *testing.T) {
	if _, err := Parse([]byte(`{"product_name": "x"}`)); err == nil || !strings.Contains(err.Error(), "app_url is required") {
		t.Fatalf("want missing-field error, got %v", err)
	}
	if _, err := Parse([]byte(`{"product_nam": "typo"}`)); err == nil {
		t.Fatal("unknown field accepted")
	}
}
