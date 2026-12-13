// Package db owns the connection pool and the transaction helpers that set the RLS context.
// Every repository call in the API must run inside WithTenantTx or WithUserTx.
package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/blazeisclone/chamilion-platform/internal/platform/reqctx"
)

var (
	ErrNoTenant = errors.New("db: no tenant in context")
	ErrNoUser   = errors.New("db: no user in context")
)

type DB struct {
	Pool *pgxpool.Pool
}

func Open(ctx context.Context, url string) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &DB{Pool: pool}, nil
}

func (d *DB) Close() { d.Pool.Close() }

// WithTenantTx runs fn in a transaction scoped to the active workspace from ctx.
// app.tenant_id and app.user_id are transaction-local, so they never leak to the next
// user of the pooled connection.
func (d *DB) WithTenantTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tenant := reqctx.WorkspaceID(ctx)
	if tenant == uuid.Nil {
		return ErrNoTenant
	}
	return d.inTx(ctx, tenant, reqctx.UserID(ctx), fn)
}

// WithUserTx runs fn with only app.user_id set: the caller can see their own user row and
// memberships, and nothing tenant-scoped.
func (d *DB) WithUserTx(ctx context.Context, fn func(pgx.Tx) error) error {
	user := reqctx.UserID(ctx)
	if user == uuid.Nil {
		return ErrNoUser
	}
	return d.inTx(ctx, uuid.Nil, user, fn)
}

// WithAnonTx runs fn with no tenant and no user. Only SECURITY DEFINER lookups
// (e.g. resolving an auth subject to a user id) do anything useful here.
func (d *DB) WithAnonTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return d.inTx(ctx, uuid.Nil, uuid.Nil, fn)
}

func (d *DB) inTx(ctx context.Context, tenant, user uuid.UUID, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			"SELECT set_config('app.tenant_id', $1, true), set_config('app.user_id', $2, true)",
			nilToEmpty(tenant), nilToEmpty(user)); err != nil {
			return fmt.Errorf("set rls context: %w", err)
		}
		return fn(tx)
	})
}

func nilToEmpty(id uuid.UUID) string {
	if id == uuid.Nil {
		return ""
	}
	return id.String()
}
