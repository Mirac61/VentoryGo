BEGIN;

-- Nummerierung zurueck auf den User. Ein User mit mehreren Mandanten bekommt
-- deterministisch den Owner-Mandanten, sonst den aeltesten.
ALTER TABLE users
    ADD COLUMN number_prefix TEXT NOT NULL DEFAULT 'INV'
        CONSTRAINT users_number_prefix_not_empty CHECK (number_prefix <> ''),
    ADD COLUMN timezone TEXT NOT NULL DEFAULT 'Europe/Berlin'
        CONSTRAINT users_timezone_not_empty CHECK (timezone <> '');

UPDATE users u
SET (number_prefix, timezone) = (
    SELECT t.number_prefix, t.timezone
    FROM memberships m
    JOIN tenants t ON t.id = m.tenant_id
    WHERE m.user_id = u.id
    ORDER BY (m.role = 'owner') DESC, m.created_at, m.tenant_id
    LIMIT 1
)
WHERE EXISTS (SELECT 1 FROM memberships m WHERE m.user_id = u.id);

-- created_by ist der natuerliche Eigentuemer beim Rollback. Fehlt er, faellt
-- die Rechnung auf ein Mitglied des Mandanten zurueck.
ALTER TABLE invoices
    ADD COLUMN owner_id UUID REFERENCES users(id) ON DELETE CASCADE;

UPDATE invoices i
SET owner_id = COALESCE(
    i.created_by,
    (
        SELECT m.user_id
        FROM memberships m
        WHERE m.tenant_id = i.tenant_id
        ORDER BY (m.role = 'owner') DESC, m.created_at, m.user_id
        LIMIT 1
    )
);

-- Ohne Eigentuemer waere owner_id NOT NULL nicht setzbar, und ein willkuerlich
-- gewaehlter User wuerde den Beleg einem falschen Konto zuschreiben.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM invoices WHERE owner_id IS NULL) THEN
        RAISE EXCEPTION 'rollback blocked: an invoice has no user to own it';
    END IF;
    IF EXISTS (
        SELECT 1
        FROM invoices
        WHERE invoice_number <> ''
        GROUP BY owner_id, invoice_number
        HAVING count(*) > 1
    ) THEN
        RAISE EXCEPTION 'rollback blocked: invoice numbers are only unique per tenant, the per-owner index would reject duplicates';
    END IF;
END $$;

ALTER TABLE invoices ALTER COLUMN owner_id SET NOT NULL;

DROP INDEX invoices_tenant_id_created_at_idx;
DROP INDEX invoices_tenant_id_invoice_number_key;

ALTER TABLE invoices
    DROP COLUMN tenant_id,
    DROP COLUMN created_by;

CREATE INDEX invoices_owner_id_created_at_idx ON invoices (owner_id, created_at);

CREATE UNIQUE INDEX invoices_owner_id_invoice_number_key
    ON invoices (owner_id, invoice_number)
    WHERE invoice_number <> '';

ALTER TABLE invoice_counters
    ADD COLUMN owner_id UUID REFERENCES users(id) ON DELETE CASCADE;

UPDATE invoice_counters c
SET owner_id = (
    SELECT m.user_id
    FROM memberships m
    WHERE m.tenant_id = c.tenant_id
    ORDER BY (m.role = 'owner') DESC, m.created_at, m.user_id
    LIMIT 1
);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM invoice_counters WHERE owner_id IS NULL) THEN
        RAISE EXCEPTION 'rollback blocked: an invoice counter has no user to own it';
    END IF;
    IF EXISTS (
        SELECT 1
        FROM invoice_counters
        GROUP BY owner_id, year
        HAVING count(*) > 1
    ) THEN
        RAISE EXCEPTION 'rollback blocked: invoice counters are only unique per tenant, the per-owner primary key would reject duplicates';
    END IF;
END $$;

ALTER TABLE invoice_counters ALTER COLUMN owner_id SET NOT NULL;

ALTER TABLE invoice_counters DROP CONSTRAINT invoice_counters_pkey;
ALTER TABLE invoice_counters DROP COLUMN tenant_id;
ALTER TABLE invoice_counters ADD PRIMARY KEY (owner_id, year);

DROP TABLE memberships;
DROP TABLE tenants;

COMMIT;
