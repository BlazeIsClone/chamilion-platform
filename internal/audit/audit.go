// Package audit records who did what. Entries are append-only (enforced by DB triggers
// and grants) and written in the same transaction as the change they describe.
package audit

// Entry describes one auditable action. The actor, tenant, source and request id are
// taken from the request context by the writer.
type Entry struct {
	Action     string // "<entity>.<verb>", e.g. "member.role_changed"
	TargetType string
	TargetID   string
	Metadata   map[string]any
}
