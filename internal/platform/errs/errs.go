// Package errs defines the single application error type. Transport adapters map it to
// HTTP status codes (and, from M4, MCP tool errors). Never leak internal details to clients.
package errs

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Kind int

const (
	KindInternal Kind = iota
	KindNotFound
	KindForbidden
	KindUnauthenticated
	KindValidation
	KindConflict
)

// Error is the one error type that crosses layer boundaries.
type Error struct {
	Kind    Kind
	Code    string            // stable, machine readable, e.g. "last_owner"
	Message string            // safe to show to end users
	Fields  map[string]string // per-field validation messages
	Err     error             // wrapped cause, never exposed
}

func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
	}
	return e.Code + ": " + e.Message
}

func (e *Error) Unwrap() error { return e.Err }

func NotFound(what string) *Error {
	return &Error{Kind: KindNotFound, Code: "not_found", Message: what + " not found"}
}

func Forbidden(code, msg string) *Error {
	return &Error{Kind: KindForbidden, Code: code, Message: msg}
}

func Unauthenticated(msg string) *Error {
	return &Error{Kind: KindUnauthenticated, Code: "unauthenticated", Message: msg}
}

func Conflict(code, msg string) *Error {
	return &Error{Kind: KindConflict, Code: code, Message: msg}
}

func Validation(fields map[string]string) *Error {
	return &Error{Kind: KindValidation, Code: "validation_failed", Message: "some fields are invalid", Fields: fields}
}

func Internal(err error) *Error {
	return &Error{Kind: KindInternal, Code: "internal", Message: "something went wrong", Err: err}
}

// Normalize is From for return statements: it returns an untyped nil for a nil err.
// Returning From(err) directly as an error would turn a nil *Error into a non-nil
// interface value, so successful calls would look like failures.
func Normalize(err error) error {
	if err == nil {
		return nil
	}
	return From(err)
}

// From converts any error into *Error, translating well-known database errors.
// Use it to inspect an error (e.g. its Kind); use Normalize to return one.
func From(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return NotFound("record")
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "U0001":
			return &Error{Kind: KindNotFound, Code: "not_found", Message: pgErr.Message, Err: err}
		case "U0002":
			return &Error{Kind: KindConflict, Code: "conflict", Message: pgErr.Message, Err: err}
		case "U0003":
			return &Error{Kind: KindForbidden, Code: "forbidden", Message: pgErr.Message, Err: err}
		case "U0005", "23514", "22P02", "22001":
			return &Error{Kind: KindValidation, Code: "validation_failed", Message: "invalid input", Err: err}
		case "23505":
			return &Error{Kind: KindConflict, Code: "already_exists", Message: "already exists", Err: err}
		case "42501":
			// RLS WITH CHECK violation or missing grant: treat as not found so we
			// never confirm the existence of another tenant's data.
			return &Error{Kind: KindNotFound, Code: "not_found", Message: "record not found", Err: err}
		}
	}
	return Internal(err)
}

// HTTPStatus maps an error kind to an HTTP status code.
func HTTPStatus(e *Error) int {
	switch e.Kind {
	case KindNotFound:
		return http.StatusNotFound
	case KindForbidden:
		return http.StatusForbidden
	case KindUnauthenticated:
		return http.StatusUnauthorized
	case KindValidation:
		return http.StatusUnprocessableEntity
	case KindConflict:
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}
