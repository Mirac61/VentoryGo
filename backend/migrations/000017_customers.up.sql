BEGIN;

CREATE TABLE customers (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    name TEXT NOT NULL CONSTRAINT customers_name_not_empty CHECK (name <> ''),
    street TEXT NOT NULL DEFAULT '',
    zip TEXT NOT NULL DEFAULT '',
    city TEXT NOT NULL DEFAULT '',
    country TEXT NOT NULL DEFAULT '',
    email TEXT NOT NULL DEFAULT '',
    phone TEXT NOT NULL DEFAULT '',
    tax_id TEXT NOT NULL DEFAULT '',
    vat_id TEXT NOT NULL DEFAULT '',
    payment_term_days INTEGER NOT NULL
        CONSTRAINT customers_payment_term_not_negative CHECK (payment_term_days >= 0),
    created_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX customers_tenant_id_name_idx ON customers (tenant_id, name, id);

COMMIT;
