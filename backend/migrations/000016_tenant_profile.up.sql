BEGIN;

-- Das Firmenprofil sind Spalten auf tenants, keine eigene Tabelle: dieselben
-- Angaben erscheinen auf jeder Rechnung des Mandanten.
ALTER TABLE tenants
    ADD COLUMN sender_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN sender_street TEXT NOT NULL DEFAULT '',
    ADD COLUMN sender_zip TEXT NOT NULL DEFAULT '',
    ADD COLUMN sender_city TEXT NOT NULL DEFAULT '',
    ADD COLUMN sender_country TEXT NOT NULL DEFAULT '',
    ADD COLUMN sender_email TEXT NOT NULL DEFAULT '',
    ADD COLUMN sender_phone TEXT NOT NULL DEFAULT '',
    ADD COLUMN sender_tax_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN sender_vat_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN sender_tax_number TEXT NOT NULL DEFAULT '',
    ADD COLUMN sender_iban TEXT NOT NULL DEFAULT '',
    ADD COLUMN sender_bic TEXT NOT NULL DEFAULT '',
    ADD COLUMN sender_bank_name TEXT NOT NULL DEFAULT '';

-- Die letzte Rechnung mit Absenderdaten ist die beste vorhandene Vorlage.
-- Leere Drafts sollen die Daten nicht ueberschreiben; ausgestellte Rechnungen
-- haben Vorrang vor Drafts, sonst gewinnt ein neuer halb ausgefuellter Entwurf
-- gegen eine aeltere vollstaendige Rechnung.
UPDATE tenants t
SET sender_name = i.sender_name,
    sender_street = i.sender_street,
    sender_zip = i.sender_zip,
    sender_city = i.sender_city,
    sender_country = i.sender_country,
    sender_email = i.sender_email,
    sender_phone = i.sender_phone,
    sender_tax_id = i.sender_tax_id,
    sender_vat_id = i.sender_vat_id,
    sender_tax_number = i.sender_tax_number,
    sender_iban = i.sender_iban,
    sender_bic = i.sender_bic,
    sender_bank_name = i.sender_bank_name
FROM (
    SELECT DISTINCT ON (tenant_id)
        tenant_id, sender_name, sender_street, sender_zip, sender_city, sender_country,
        sender_email, sender_phone, sender_tax_id, sender_vat_id, sender_tax_number,
        sender_iban, sender_bic, sender_bank_name
    FROM invoices
    WHERE sender_name <> '' OR sender_iban <> ''
    ORDER BY tenant_id, (status <> 'draft') DESC, created_at DESC
) i
WHERE i.tenant_id = t.id;

-- Ein Draft, der den Absender vom Profil geerbt hat, folgt spaeteren
-- Profilaenderungen bis zum Ausstellen; ausgestellte Rechnungen nicht mehr.
ALTER TABLE invoices ADD COLUMN sender_from_profile BOOLEAN NOT NULL DEFAULT false;

COMMIT;
