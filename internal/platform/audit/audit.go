// Entries are append-only (enforced by DB triggers and grants) and written in the same
// transaction as the change they describe, so an audit row exists exactly when the change does.
package audit

// Actor, tenant, source and request id are deliberately not fields: the writer takes them
// from the request context so callers cannot spoof them.
type Entry struct {
	Action     string // "<entity>.<verb>", e.g. "member.role_changed"
	TargetType string
	TargetID   string
	Metadata   map[string]any
}
