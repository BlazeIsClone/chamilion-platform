package errs

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestNormalizeNilIsUntypedNil(t *testing.T) {
	if err := Normalize(nil); err != nil {
		t.Fatalf("Normalize(nil) = %#v, want untyped nil", err)
	}
}

func TestNormalizeTranslates(t *testing.T) {
	var e *Error
	if !errors.As(Normalize(pgx.ErrNoRows), &e) || e.Kind != KindNotFound {
		t.Fatalf("Normalize(ErrNoRows) = %v, want not found", e)
	}
}
