-- +goose Up
CREATE TABLE clients (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id   uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  email       text NOT NULL DEFAULT '' CHECK (email = lower(email) AND length(email) <= 320),
  phone       text NOT NULL DEFAULT '' CHECK (length(phone) <= 50),
  address     text NOT NULL DEFAULT '' CHECK (length(address) <= 1000),
  notes       text NOT NULL DEFAULT '' CHECK (length(notes) <= 2000),
  archived_at timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, id)
);
CREATE INDEX clients_tenant_name_idx ON clients (tenant_id, lower(name));
CREATE TRIGGER clients_updated_at BEFORE UPDATE ON clients FOR EACH ROW EXECUTE FUNCTION app_set_updated_at();

CREATE TABLE items (
  id                      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id               uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  kind                    text NOT NULL CHECK (kind IN ('product', 'service')),
  name                    text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  sku                     text NOT NULL DEFAULT '' CHECK (length(sku) <= 100),
  description             text NOT NULL DEFAULT '' CHECK (length(description) <= 2000),
  unit                    text NOT NULL DEFAULT '' CHECK (length(unit) <= 20),
  unit_price              bigint NOT NULL CHECK (unit_price BETWEEN 0 AND 1000000000000),
  default_warranty_months int CHECK (default_warranty_months BETWEEN 0 AND 120),
  tracks_serial           boolean NOT NULL DEFAULT false,
  archived_at             timestamptz,
  created_at              timestamptz NOT NULL DEFAULT now(),
  updated_at              timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, id)
);
CREATE INDEX items_tenant_name_idx ON items (tenant_id, lower(name));
CREATE TRIGGER items_updated_at BEFORE UPDATE ON items FOR EACH ROW EXECUTE FUNCTION app_set_updated_at();

CREATE TABLE invoices (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id       uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  number          text,
  number_seq      bigint,
  client_id       uuid,
  status          text NOT NULL DEFAULT 'draft'
                  CHECK (status IN ('draft', 'sent', 'partially_paid', 'paid', 'void')),
  currency        char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
  issue_date      date,
  due_date        date,
  notes           text NOT NULL DEFAULT '' CHECK (length(notes) <= 2000),
  reference       text NOT NULL DEFAULT '' CHECK (length(reference) <= 100),
  bill_to_name    text,
  bill_to_email   text,
  bill_to_phone   text,
  bill_to_address text,
  issued_at       timestamptz,
  voided_at       timestamptz,
  created_by      uuid NOT NULL REFERENCES users (id),
  updated_by      uuid NOT NULL REFERENCES users (id),
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, id),
  UNIQUE (tenant_id, number),
  FOREIGN KEY (tenant_id, client_id) REFERENCES clients (tenant_id, id),
  CHECK ((status = 'draft') = (number IS NULL)),
  CHECK ((number IS NULL) = (number_seq IS NULL)),
  CHECK (status = 'draft' OR (client_id IS NOT NULL AND issue_date IS NOT NULL AND bill_to_name IS NOT NULL)),
  CHECK (due_date IS NULL OR issue_date IS NULL OR due_date >= issue_date)
);
CREATE INDEX invoices_tenant_status_due_idx ON invoices (tenant_id, status, due_date);
CREATE INDEX invoices_tenant_client_idx ON invoices (tenant_id, client_id);
CREATE INDEX invoices_tenant_created_idx ON invoices (tenant_id, created_at DESC);
CREATE TRIGGER invoices_updated_at BEFORE UPDATE ON invoices FOR EACH ROW EXECUTE FUNCTION app_set_updated_at();

CREATE TABLE invoice_lines (
  id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id           uuid NOT NULL,
  invoice_id          uuid NOT NULL,
  position            int NOT NULL CHECK (position >= 0),
  item_id             uuid,
  name                text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  description         text NOT NULL DEFAULT '' CHECK (length(description) <= 2000),
  -- Up to three decimals (1.5 hours, 2.25 kg); Go holds thousandths (decision 0007).
  quantity            numeric(10,3) NOT NULL CHECK (quantity > 0 AND quantity <= 1000000),
  unit                text NOT NULL DEFAULT '' CHECK (length(unit) <= 20),
  unit_price          bigint NOT NULL CHECK (unit_price BETWEEN 0 AND 1000000000000),
  serial_number       text NOT NULL DEFAULT '' CHECK (length(serial_number) <= 100),
  warranty_months     int CHECK (warranty_months BETWEEN 0 AND 120),
  warranty_expires_on date,
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  UNIQUE (invoice_id, position),
  FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoices (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, item_id) REFERENCES items (tenant_id, id)
);
CREATE INDEX invoice_lines_tenant_invoice_idx ON invoice_lines (tenant_id, invoice_id, position);
CREATE TRIGGER invoice_lines_updated_at BEFORE UPDATE ON invoice_lines FOR EACH ROW EXECUTE FUNCTION app_set_updated_at();

CREATE TABLE payments (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id  uuid NOT NULL,
  invoice_id uuid NOT NULL,
  amount     bigint NOT NULL CHECK (amount > 0),
  method     text NOT NULL CHECK (method IN ('cash', 'bank_transfer', 'card', 'other')),
  paid_on    date NOT NULL,
  reference  text NOT NULL DEFAULT '' CHECK (length(reference) <= 200),
  created_by uuid NOT NULL REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoices (tenant_id, id)
);
CREATE INDEX payments_tenant_invoice_idx ON payments (tenant_id, invoice_id, paid_on);
CREATE TRIGGER payments_updated_at BEFORE UPDATE ON payments FOR EACH ROW EXECUTE FUNCTION app_set_updated_at();

-- Backstops for decisions 0001 and 0005, in case application code ever gets them wrong:
-- issued invoices are never deleted and never renumbered.
-- +goose StatementBegin
CREATE FUNCTION app_guard_invoice() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    IF OLD.status <> 'draft' THEN
      RAISE EXCEPTION 'issued invoices cannot be deleted; void them instead' USING ERRCODE = 'U0002';
    END IF;
    RETURN OLD;
  END IF;
  IF OLD.number IS NOT NULL AND NEW.number IS DISTINCT FROM OLD.number THEN
    RAISE EXCEPTION 'an invoice number never changes' USING ERRCODE = 'U0002';
  END IF;
  IF OLD.status <> 'draft' AND (NEW.client_id IS DISTINCT FROM OLD.client_id
      OR NEW.issue_date IS DISTINCT FROM OLD.issue_date OR NEW.due_date IS DISTINCT FROM OLD.due_date
      OR NEW.currency IS DISTINCT FROM OLD.currency OR NEW.bill_to_name IS DISTINCT FROM OLD.bill_to_name
      OR NEW.reference IS DISTINCT FROM OLD.reference) THEN
    RAISE EXCEPTION 'issued invoices are immutable' USING ERRCODE = 'U0002';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER invoices_guard BEFORE UPDATE OR DELETE ON invoices
  FOR EACH ROW EXECUTE FUNCTION app_guard_invoice();

-- Lines may change only while their invoice is a draft. Deleting a draft cascades to its
-- lines while the invoice row still reads as draft, so that path passes.
-- +goose StatementBegin
CREATE FUNCTION app_guard_invoice_line() RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  v_status text;
BEGIN
  SELECT status INTO v_status FROM invoices
  WHERE tenant_id = coalesce(NEW.tenant_id, OLD.tenant_id) AND id = coalesce(NEW.invoice_id, OLD.invoice_id);
  IF v_status IS DISTINCT FROM 'draft' AND NOT (TG_OP = 'DELETE' AND v_status IS NULL) THEN
    RAISE EXCEPTION 'lines of an issued invoice are immutable' USING ERRCODE = 'U0002';
  END IF;
  RETURN coalesce(NEW, OLD);
END
$$;
-- +goose StatementEnd
CREATE TRIGGER invoice_lines_guard BEFORE INSERT OR UPDATE OR DELETE ON invoice_lines
  FOR EACH ROW EXECUTE FUNCTION app_guard_invoice_line();

GRANT SELECT, INSERT, UPDATE ON clients, items TO app_rw;
GRANT SELECT, INSERT, UPDATE, DELETE ON invoices, invoice_lines TO app_rw;
GRANT SELECT, INSERT, DELETE ON payments TO app_rw;

ALTER TABLE clients ENABLE ROW LEVEL SECURITY;
ALTER TABLE clients FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON clients
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

ALTER TABLE items ENABLE ROW LEVEL SECURITY;
ALTER TABLE items FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON items
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

ALTER TABLE invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoices FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON invoices
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

ALTER TABLE invoice_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_lines FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON invoice_lines
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

ALTER TABLE payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON payments
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- +goose Down
DROP TABLE payments;
DROP TABLE invoice_lines;
DROP TABLE invoices;
DROP FUNCTION app_guard_invoice_line();
DROP FUNCTION app_guard_invoice();
DROP TABLE items;
DROP TABLE clients;
