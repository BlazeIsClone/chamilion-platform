package http

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/blazeisclone/chamilion-platform/internal/platform/errs"
)

const maxBody = 1 << 20

type errorBody struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	RequestID string            `json:"request_id,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	e := errs.From(err)
	status := errs.HTTPStatus(e)
	if status >= 500 {
		slog.ErrorContext(r.Context(), "request failed", "err", err)
	} else if e.Err != nil {
		slog.DebugContext(r.Context(), "request rejected", "err", err)
	}
	writeJSON(w, status, errorBody{Error: errorPayload{
		Code: e.Code, Message: e.Message, Fields: e.Fields, RequestID: w.Header().Get("X-Request-ID"),
	}})
}

func decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errs.Validation(map[string]string{"body": "invalid JSON: " + err.Error()})
	}
	if dec.More() {
		return errs.Validation(map[string]string{"body": "unexpected trailing data"})
	}
	return nil
}

// decodeOptional is decode for endpoints whose body may be left out entirely. The length
// is not checked up front because chunked requests do not declare one.
func decodeOptional(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return errs.Validation(map[string]string{"body": "invalid JSON: " + err.Error()})
	}
	if dec.More() {
		return errs.Validation(map[string]string{"body": "unexpected trailing data"})
	}
	return nil
}

var errBadID = errors.New("bad id")

type optionalInt struct {
	Set   bool
	Value *int
}

func (o *optionalInt) UnmarshalJSON(b []byte) error {
	o.Set = true
	return json.Unmarshal(b, &o.Value)
}
