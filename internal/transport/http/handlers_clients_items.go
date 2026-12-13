package http

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	catalog "github.com/blazeisclone/chamilion-platform/internal/catalog/app"
	itemdomain "github.com/blazeisclone/chamilion-platform/internal/catalog/domain"
	clients "github.com/blazeisclone/chamilion-platform/internal/clients/app"
	clientdomain "github.com/blazeisclone/chamilion-platform/internal/clients/domain"
)

type clientDTO struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	Address   string    `json:"address"`
	Notes     string    `json:"notes"`
	Archived  bool      `json:"archived"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toClientDTO(c clientdomain.Client) clientDTO {
	return clientDTO{ID: c.ID, Name: c.Name, Email: c.Email, Phone: c.Phone, Address: c.Address,
		Notes: c.Notes, Archived: c.Archived, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

type clientInput struct {
	Name     *string `json:"name"`
	Email    *string `json:"email"`
	Phone    *string `json:"phone"`
	Address  *string `json:"address"`
	Notes    *string `json:"notes"`
	Archived *bool   `json:"archived"`
}

func (in clientInput) patch() clientdomain.Patch {
	return clientdomain.Patch{Name: in.Name, Email: in.Email, Phone: in.Phone, Address: in.Address,
		Notes: in.Notes, Archived: in.Archived}
}

func (s *Server) listClients(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	cs, err := s.clients.List(r.Context(), clients.Filter{Query: q.Get("q"), IncludeArchived: q.Get("archived") == "true"})
	if err != nil {
		return err
	}
	out := listDTO[clientDTO]{Items: make([]clientDTO, len(cs))}
	for i, c := range cs {
		out.Items[i] = toClientDTO(c)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) createClient(w http.ResponseWriter, r *http.Request) error {
	var in clientInput
	if err := decode(r, &in); err != nil {
		return err
	}
	c, err := s.clients.Create(r.Context(), in.patch())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, toClientDTO(c))
	return nil
}

func (s *Server) getClient(w http.ResponseWriter, r *http.Request) error {
	id, err := pathUUID(r, "clientId")
	if err != nil {
		return err
	}
	c, err := s.clients.Get(r.Context(), id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, toClientDTO(c))
	return nil
}

func (s *Server) updateClient(w http.ResponseWriter, r *http.Request) error {
	id, err := pathUUID(r, "clientId")
	if err != nil {
		return err
	}
	var in clientInput
	if err := decode(r, &in); err != nil {
		return err
	}
	c, err := s.clients.Update(r.Context(), id, in.patch())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, toClientDTO(c))
	return nil
}

type itemDTO struct {
	ID                    uuid.UUID `json:"id"`
	Kind                  string    `json:"kind"`
	Name                  string    `json:"name"`
	SKU                   string    `json:"sku"`
	Description           string    `json:"description"`
	Unit                  string    `json:"unit"`
	UnitPrice             int64     `json:"unit_price"`
	DefaultWarrantyMonths *int      `json:"default_warranty_months"`
	TracksSerial          bool      `json:"tracks_serial"`
	Archived              bool      `json:"archived"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

func toItemDTO(it itemdomain.Item) itemDTO {
	return itemDTO{ID: it.ID, Kind: string(it.Kind), Name: it.Name, SKU: it.SKU, Description: it.Description,
		Unit: it.Unit, UnitPrice: it.UnitPrice, DefaultWarrantyMonths: it.DefaultWarrantyMonths,
		TracksSerial: it.TracksSerial, Archived: it.Archived,
		CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt}
}

// default_warranty_months uses optionalInt so an explicit null (remove the default) differs
// from leaving the field out (keep it).
type itemInput struct {
	Kind                  *string     `json:"kind"`
	Name                  *string     `json:"name"`
	SKU                   *string     `json:"sku"`
	Description           *string     `json:"description"`
	Unit                  *string     `json:"unit"`
	UnitPrice             *int64      `json:"unit_price"`
	DefaultWarrantyMonths optionalInt `json:"default_warranty_months"`
	TracksSerial          *bool       `json:"tracks_serial"`
	Archived              *bool       `json:"archived"`
}

func (in itemInput) patch() itemdomain.Patch {
	p := itemdomain.Patch{Name: in.Name, SKU: in.SKU, Description: in.Description, Unit: in.Unit,
		UnitPrice: in.UnitPrice, TracksSerial: in.TracksSerial, Archived: in.Archived, DefaultWarrantyMonths: in.DefaultWarrantyMonths.Value,
		ClearWarranty: in.DefaultWarrantyMonths.Set && in.DefaultWarrantyMonths.Value == nil}
	if in.Kind != nil {
		k := itemdomain.Kind(*in.Kind)
		p.Kind = &k
	}
	return p
}

func (s *Server) listItems(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	items, err := s.catalog.List(r.Context(), catalog.Filter{Query: q.Get("q"), IncludeArchived: q.Get("archived") == "true"})
	if err != nil {
		return err
	}
	out := listDTO[itemDTO]{Items: make([]itemDTO, len(items))}
	for i, it := range items {
		out.Items[i] = toItemDTO(it)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) createItem(w http.ResponseWriter, r *http.Request) error {
	var in itemInput
	if err := decode(r, &in); err != nil {
		return err
	}
	it, err := s.catalog.Create(r.Context(), in.patch())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, toItemDTO(it))
	return nil
}

func (s *Server) getItem(w http.ResponseWriter, r *http.Request) error {
	id, err := pathUUID(r, "itemId")
	if err != nil {
		return err
	}
	it, err := s.catalog.Get(r.Context(), id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, toItemDTO(it))
	return nil
}

func (s *Server) updateItem(w http.ResponseWriter, r *http.Request) error {
	id, err := pathUUID(r, "itemId")
	if err != nil {
		return err
	}
	var in itemInput
	if err := decode(r, &in); err != nil {
		return err
	}
	it, err := s.catalog.Update(r.Context(), id, in.patch())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, toItemDTO(it))
	return nil
}
