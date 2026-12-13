package infra

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/blazeisclone/chamilion-platform/internal/catalog/app"
	"github.com/blazeisclone/chamilion-platform/internal/catalog/domain"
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

// Must stay in the order scanItem scans.
const itemColumns = `id, kind, name, sku, description, unit, unit_price, default_warranty_months,
  tracks_serial, archived_at, created_at, updated_at`

func scanItem(row pgx.Row) (domain.Item, error) {
	var (
		it         domain.Item
		archivedAt *time.Time
	)
	err := row.Scan(&it.ID, &it.Kind, &it.Name, &it.SKU, &it.Description, &it.Unit, &it.UnitPrice,
		&it.DefaultWarrantyMonths, &it.TracksSerial, &archivedAt, &it.CreatedAt, &it.UpdatedAt)
	it.Archived = archivedAt != nil
	return it, err
}

// Capped so a list request stays cheap; the UI searches rather than pages for now.
const listItemsSQL = `
SELECT ` + itemColumns + ` FROM items
WHERE tenant_id = app_current_tenant()
  AND (@include_archived OR archived_at IS NULL)
  AND (@query = '' OR name ILIKE '%' || @query || '%' OR sku ILIKE '%' || @query || '%')
ORDER BY lower(name), id
LIMIT 500`

func (r *repo) List(ctx context.Context, f app.Filter) ([]domain.Item, error) {
	rows, _ := r.tx.Query(ctx, listItemsSQL, pgx.NamedArgs{"include_archived": f.IncludeArchived, "query": f.Query})
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Item, error) { return scanItem(row) })
}

const getItemSQL = `SELECT ` + itemColumns + ` FROM items WHERE tenant_id = app_current_tenant() AND id = $1`

func (r *repo) Get(ctx context.Context, id uuid.UUID) (domain.Item, error) {
	return scanItem(r.tx.QueryRow(ctx, getItemSQL, id))
}

func (r *repo) GetForUpdate(ctx context.Context, id uuid.UUID) (domain.Item, error) {
	return scanItem(r.tx.QueryRow(ctx, getItemSQL+` FOR UPDATE`, id))
}

const insertItemSQL = `
INSERT INTO items (tenant_id, kind, name, sku, description, unit, unit_price, default_warranty_months, tracks_serial)
VALUES (app_current_tenant(), @kind, @name, @sku, @description, @unit, @unit_price, @default_warranty_months, @tracks_serial)
RETURNING ` + itemColumns

func (r *repo) Insert(ctx context.Context, it domain.Item) (domain.Item, error) {
	return scanItem(r.tx.QueryRow(ctx, insertItemSQL, pgx.NamedArgs{
		"kind": it.Kind, "name": it.Name, "sku": it.SKU, "description": it.Description, "unit": it.Unit,
		"unit_price": it.UnitPrice, "default_warranty_months": it.DefaultWarrantyMonths, "tracks_serial": it.TracksSerial,
	}))
}

// archived_at keeps its original timestamp while the item stays archived.
const updateItemSQL = `
UPDATE items SET kind = @kind, name = @name, sku = @sku, description = @description, unit = @unit,
  unit_price = @unit_price, default_warranty_months = @default_warranty_months, tracks_serial = @tracks_serial,
  archived_at = CASE WHEN @archived THEN coalesce(archived_at, now()) END
WHERE tenant_id = app_current_tenant() AND id = @id
RETURNING ` + itemColumns

func (r *repo) Update(ctx context.Context, it domain.Item) (domain.Item, error) {
	return scanItem(r.tx.QueryRow(ctx, updateItemSQL, pgx.NamedArgs{
		"id": it.ID, "kind": it.Kind, "name": it.Name, "sku": it.SKU, "description": it.Description, "unit": it.Unit,
		"unit_price": it.UnitPrice, "default_warranty_months": it.DefaultWarrantyMonths, "tracks_serial": it.TracksSerial,
		"archived": it.Archived,
	}))
}

func (r *repo) Audit(ctx context.Context, e audit.Entry) error { return audit.Write(ctx, r.tx, e) }
