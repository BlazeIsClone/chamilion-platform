package main

import (
	"context"

	"github.com/google/uuid"

	billing "github.com/blazeisclone/chamilion-platform/internal/billing/app"
	catalog "github.com/blazeisclone/chamilion-platform/internal/catalog/app"
	clients "github.com/blazeisclone/chamilion-platform/internal/clients/app"
	identity "github.com/blazeisclone/chamilion-platform/internal/identity/app"
)

// directory gives billing what it needs from other contexts through their services, so
// permissions and RLS apply exactly as for any other caller (decision 0004).
type directory struct {
	clients  *clients.Service
	catalog  *catalog.Service
	identity *identity.Service
}

var _ billing.Directory = directory{}

func (d directory) Client(ctx context.Context, id uuid.UUID) (billing.ClientInfo, error) {
	c, err := d.clients.Get(ctx, id)
	return billing.ClientInfo{Name: c.Name, Email: c.Email, Phone: c.Phone, Address: c.Address, Archived: c.Archived}, err
}

func (d directory) Item(ctx context.Context, id uuid.UUID) (billing.ItemInfo, error) {
	it, err := d.catalog.Get(ctx, id)
	return billing.ItemInfo{Name: it.Name, Description: it.Description, Unit: it.Unit, UnitPrice: it.UnitPrice,
		DefaultWarrantyMonths: it.DefaultWarrantyMonths, Archived: it.Archived}, err
}

func (d directory) Workspace(ctx context.Context) (billing.WorkspaceInfo, error) {
	ws, err := d.identity.GetWorkspace(ctx)
	return billing.WorkspaceInfo{Currency: ws.Currency, InvoicePrefix: ws.InvoicePrefix,
		TrackSerialsWarranties: ws.TrackSerialsWarranties}, err
}
