package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/blazeisclone/chamilion-platform/internal/catalog/domain"
	"github.com/blazeisclone/chamilion-platform/internal/identity"
	"github.com/blazeisclone/chamilion-platform/internal/platform/audit"
	"github.com/blazeisclone/chamilion-platform/internal/platform/errs"
)

type Store interface {
	Tenant(ctx context.Context, fn func(Repo) error) error
}

type Filter struct {
	Query           string
	IncludeArchived bool
}

type Repo interface {
	List(ctx context.Context, f Filter) ([]domain.Item, error)
	Get(ctx context.Context, id uuid.UUID) (domain.Item, error)
	GetForUpdate(ctx context.Context, id uuid.UUID) (domain.Item, error)
	Insert(ctx context.Context, it domain.Item) (domain.Item, error)
	Update(ctx context.Context, it domain.Item) (domain.Item, error)
	Audit(ctx context.Context, e audit.Entry) error
}

type Service struct{ store Store }

func NewService(store Store) *Service { return &Service{store: store} }

func (s *Service) List(ctx context.Context, f Filter) ([]domain.Item, error) {
	if err := identity.Require(ctx, identity.PermBillingRead); err != nil {
		return nil, err
	}
	var out []domain.Item
	err := s.store.Tenant(ctx, func(r Repo) error {
		var err error
		out, err = r.List(ctx, f)
		return err
	})
	return out, errs.Normalize(err)
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (domain.Item, error) {
	if err := identity.Require(ctx, identity.PermBillingRead); err != nil {
		return domain.Item{}, err
	}
	var it domain.Item
	err := s.store.Tenant(ctx, func(r Repo) error {
		var err error
		it, err = r.Get(ctx, id)
		return err
	})
	return it, errs.Normalize(err)
}

func (s *Service) Create(ctx context.Context, p domain.Patch) (domain.Item, error) {
	if err := identity.Require(ctx, identity.PermBillingWrite); err != nil {
		return domain.Item{}, err
	}
	p.Archived = nil
	it, f := domain.Item{}.Apply(p)
	if p.UnitPrice == nil {
		f["unit_price"] = "is required"
	}
	if len(f) > 0 {
		return domain.Item{}, errs.Validation(f)
	}
	err := s.store.Tenant(ctx, func(r Repo) error {
		var err error
		if it, err = r.Insert(ctx, it); err != nil {
			return err
		}
		return r.Audit(ctx, audit.Entry{Action: "item.created", TargetType: "item", TargetID: it.ID.String()})
	})
	return it, errs.Normalize(err)
}

func (s *Service) Update(ctx context.Context, id uuid.UUID, p domain.Patch) (domain.Item, error) {
	if err := identity.Require(ctx, identity.PermBillingWrite); err != nil {
		return domain.Item{}, err
	}
	var it domain.Item
	err := s.store.Tenant(ctx, func(r Repo) error {
		cur, err := r.GetForUpdate(ctx, id)
		if err != nil {
			return err
		}
		next, f := cur.Apply(p)
		if len(f) > 0 {
			return errs.Validation(f)
		}
		if it, err = r.Update(ctx, next); err != nil {
			return err
		}
		action := "item.updated"
		if next.Archived != cur.Archived {
			action = map[bool]string{true: "item.archived", false: "item.unarchived"}[next.Archived]
		}
		return r.Audit(ctx, audit.Entry{Action: action, TargetType: "item", TargetID: id.String()})
	})
	return it, errs.Normalize(err)
}
