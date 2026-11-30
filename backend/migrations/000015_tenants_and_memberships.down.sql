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

-- Ein Mandant hat genau eine Zaehlerzeile pro Jahr. Nach dem Rollback zaehlt
-- aber pro Aussteller: ohne eigene Zeile faengt der naechste Beleg eines
-- Mitarbeiters wieder bei 1 an und kollidiert mit der Nummer des Owners.
-- Die Nummer selbst traegt Jahr und Zaehlerstand, deshalb werden sie daraus
-- gelesen statt aus issued_at umgerechnet.
CREATE TEMP TABLE issued_counters ON COMMIT DROP AS
SELECT i.created_by AS user_id,
       i.tenant_id,
       (regexp_match(i.invoice_number, '-([0-9]{4})-([0-9]+)$'))[1]::int AS year,
       (regexp_match(i.invoice_number, '-([0-9]{4})-([0-9]+)$'))[2]::int AS counter
FROM invoices i
WHERE i.created_by IS NOT NULL
  AND i.invoice_number <> '';

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM issued_counters WHERE year IS NULL OR counter IS NULL) THEN
        RAISE EXCEPTION 'rollback blocked: an issued invoice number does not end in -YYYY-NNNN';
    END IF;
END $$;

-- Der alte Zaehler bleibt massgeblich, wenn er durch geloeschte Belege hoeher
-- steht als die hoechste noch vorhandene Nummer.
UPDATE invoice_counters c
SET counter = GREATEST(c.counter, s.counter)
FROM (
    SELECT user_id, tenant_id, year, max(counter) AS counter
    FROM issued_counters
    GROUP BY user_id, tenant_id, year
) s
WHERE c.owner_id = s.user_id
  AND c.tenant_id = s.tenant_id
  AND c.year = s.year;

-- Erst nach dem Drop des alten Primary Keys passen mehrere Zeilen pro Jahr in
-- einen Mandanten; der Zaehler pro User braucht genau das.
ALTER TABLE invoice_counters DROP CONSTRAINT invoice_counters_pkey;

INSERT INTO invoice_counters (owner_id, tenant_id, year, counter)
SELECT s.user_id, s.tenant_id, s.year, s.counter
FROM (
    SELECT user_id, tenant_id, year, max(counter) AS counter
    FROM issued_counters
    GROUP BY user_id, tenant_id, year
) s
WHERE NOT EXISTS (
    SELECT 1
    FROM invoice_counters c
    WHERE c.owner_id = s.user_id
      AND c.tenant_id = s.tenant_id
      AND c.year = s.year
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

ALTER TABLE invoice_counters DROP COLUMN tenant_id;
ALTER TABLE invoice_counters ADD PRIMARY KEY (owner_id, year);

-- Erst hier: invoice_counters liest invoices.created_by fuer die Zaehler.
DROP INDEX invoices_tenant_id_created_at_idx;
DROP INDEX invoices_tenant_id_invoice_number_key;

ALTER TABLE invoices
    DROP COLUMN tenant_id,
    DROP COLUMN created_by;

CREATE INDEX invoices_owner_id_created_at_idx ON invoices (owner_id, created_at);

CREATE UNIQUE INDEX invoices_owner_id_invoice_number_key
    ON invoices (owner_id, invoice_number)
    WHERE invoice_number <> '';

DROP TABLE memberships;
DROP TABLE tenants;

COMMIT;
