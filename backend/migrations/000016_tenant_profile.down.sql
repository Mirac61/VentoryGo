BEGIN;

ALTER TABLE invoices DROP COLUMN sender_from_profile;

ALTER TABLE tenants
    DROP COLUMN sender_name,
    DROP COLUMN sender_street,
    DROP COLUMN sender_zip,
    DROP COLUMN sender_city,
    DROP COLUMN sender_country,
    DROP COLUMN sender_email,
    DROP COLUMN sender_phone,
    DROP COLUMN sender_tax_id,
    DROP COLUMN sender_vat_id,
    DROP COLUMN sender_tax_number,
    DROP COLUMN sender_iban,
    DROP COLUMN sender_bic,
    DROP COLUMN sender_bank_name;

COMMIT;
