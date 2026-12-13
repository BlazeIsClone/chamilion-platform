package infra

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/blazeisclone/chamilion-platform/internal/clients/app"
	"github.com/blazeisclone/chamilion-platform/internal/clients/domain"
	"github.com/blazeisclone/chamilion-platform/internal/platform/audit"
	"github.com/blazeisclone/chamilion-platform/internal/platform/db"
)

type Store struct{ db *db.DB }

func NewStore(d *db.DB) *Store { return &Store{db: d} }

var _ app.Store = (*Store)(nil)

func (s *Store) Tenant(ctx context.Context, fn func(app.Repo) error) error {
	return s.db.WithTenantTx(ctx, func(tx pgx.Tx) error { return fn(&repo{tx: tx}) })
}

type repo struct{ tx pgx.Tx }

// Must stay in the order scanClient scans.
const clientColumns = `id, name, email, phone, address, notes, archived_at, created_at, updated_at`

func scanClient(row pgx.Row) (domain.Client, error) {
	var (
		c          domain.Client
		archivedAt *time.Time
	)
	err := row.Scan(&c.ID, &c.Name, &c.Email, &c.Phone, &c.Address, &c.Notes, &archivedAt, &c.CreatedAt, &c.UpdatedAt)
	c.Archived = archivedAt != nil
	return c, err
}

// Capped so a list request stays cheap; the UI searches rather than pages for now.
const listClientsSQL = `
SELECT ` + clientColumns + ` FROM clients
WHERE tenant_id = app_current_tenant()
  AND (@include_archived OR archived_at IS NULL)
  AND (@query = '' OR name ILIKE '%' || @query || '%' OR email ILIKE '%' || @query || '%' OR phone ILIKE '%' || @query || '%')
ORDER BY lower(name), id
LIMIT 500`

func (r *repo) List(ctx context.Context, f app.Filter) ([]domain.Client, error) {
	rows, _ := r.tx.Query(ctx, listClientsSQL, pgx.NamedArgs{"include_archived": f.IncludeArchived, "query": f.Query})
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Client, error) { return scanClient(row) })
}

const getClientSQL = `SELECT ` + clientColumns + ` FROM clients WHERE tenant_id = app_current_tenant() AND id = $1`

func (r *repo) Get(ctx context.Context, id uuid.UUID) (domain.Client, error) {
	return scanClient(r.tx.QueryRow(ctx, getClientSQL, id))
}

func (r *repo) GetForUpdate(ctx context.Context, id uuid.UUID) (domain.Client, error) {
	return scanClient(r.tx.QueryRow(ctx, getClientSQL+` FOR UPDATE`, id))
}

const insertClientSQL = `
INSERT INTO clients (tenant_id, name, email, phone, address, notes)
VALUES (app_current_tenant(), @name, @email, @phone, @address, @notes)
RETURNING ` + clientColumns

func (r *repo) Insert(ctx context.Context, c domain.Client) (domain.Client, error) {
	return scanClient(r.tx.QueryRow(ctx, insertClientSQL, pgx.NamedArgs{
		"name": c.Name, "email": c.Email, "phone": c.Phone, "address": c.Address, "notes": c.Notes,
	}))
}

// archived_at keeps its original timestamp while the client stays archived.
const updateClientSQL = `
UPDATE clients SET name = @name, email = @email, phone = @phone, address = @address, notes = @notes,
  archived_at = CASE WHEN @archived THEN coalesce(archived_at, now()) END
WHERE tenant_id = app_current_tenant() AND id = @id
RETURNING ` + clientColumns

func (r *repo) Update(ctx context.Context, c domain.Client) (domain.Client, error) {
	return scanClient(r.tx.QueryRow(ctx, updateClientSQL, pgx.NamedArgs{
		"id": c.ID, "name": c.Name, "email": c.Email, "phone": c.Phone, "address": c.Address,
		"notes": c.Notes, "archived": c.Archived,
	}))
}

func (r *repo) Audit(ctx context.Context, e audit.Entry) error { return audit.Write(ctx, r.tx, e) }
