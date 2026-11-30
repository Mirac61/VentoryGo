BEGIN;

-- Ein Mandant besitzt Rechnungen und Nummernkreis. Die Nummerierung zieht von
-- users hierher, damit zwei Mitarbeiter derselben Firma denselben Kreis nutzen.
CREATE TABLE tenants (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    number_prefix TEXT NOT NULL DEFAULT 'INV'
        CONSTRAINT tenants_number_prefix_not_empty CHECK (number_prefix <> ''),
    timezone TEXT NOT NULL DEFAULT 'Europe/Berlin'
        CONSTRAINT tenants_timezone_not_empty CHECK (timezone <> ''),
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE memberships (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('owner', 'member')),
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, tenant_id)
);

CREATE INDEX memberships_tenant_id_idx ON memberships (tenant_id);

-- Frische UUIDs statt der User-ID: sobald ein zweiter Mandant dazukommt,
-- waeren die beiden ID-Raeume sonst nicht mehr unterscheidbar. Die E-Mail ist
-- heute der einzige Name; das Firmenprofil (#84) ersetzt ihn spaeter.
DO $$
DECLARE
    u RECORD;
    new_tenant UUID;
BEGIN
    FOR u IN SELECT id, email, number_prefix, timezone, created_at FROM users LOOP
        new_tenant := gen_random_uuid();
        INSERT INTO tenants (id, name, number_prefix, timezone, created_at)
        VALUES (new_tenant, u.email, u.number_prefix, u.timezone, u.created_at);
        INSERT INTO memberships (user_id, tenant_id, role, created_at)
        VALUES (u.id, new_tenant, 'owner', u.created_at);
    END LOOP;
END $$;

ALTER TABLE invoices
    ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT,
    ADD COLUMN created_by UUID REFERENCES users(id) ON DELETE SET NULL;

UPDATE invoices i
SET tenant_id = m.tenant_id,
    created_by = i.owner_id
FROM memberships m
WHERE m.user_id = i.owner_id;

ALTER TABLE invoices ALTER COLUMN tenant_id SET NOT NULL;

DROP INDEX invoices_owner_id_created_at_idx;
DROP INDEX invoices_owner_id_invoice_number_key;

ALTER TABLE invoices DROP COLUMN owner_id;

CREATE INDEX invoices_tenant_id_created_at_idx ON invoices (tenant_id, created_at);

CREATE UNIQUE INDEX invoices_tenant_id_invoice_number_key
    ON invoices (tenant_id, invoice_number)
    WHERE invoice_number <> '';

ALTER TABLE invoice_counters
    ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;

UPDATE invoice_counters c
SET tenant_id = m.tenant_id
FROM memberships m
WHERE m.user_id = c.owner_id;

ALTER TABLE invoice_counters ALTER COLUMN tenant_id SET NOT NULL;

ALTER TABLE invoice_counters DROP CONSTRAINT invoice_counters_pkey;
ALTER TABLE invoice_counters DROP COLUMN owner_id;
ALTER TABLE invoice_counters ADD PRIMARY KEY (tenant_id, year);

ALTER TABLE users
    DROP COLUMN timezone,
    DROP COLUMN number_prefix;

COMMIT;
