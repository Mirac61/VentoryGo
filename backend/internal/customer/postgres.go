package customer

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const customerColumns = `id, tenant_id, COALESCE(created_by::text, ''), name, street, zip, city, country,
	email, phone, tax_id, vat_id, payment_term_days, created_at`

func scanCustomer(row pgx.Row) (Customer, error) {
	var c Customer
	err := row.Scan(&c.ID, &c.TenantID, &c.CreatedBy, &c.Name, &c.Street, &c.Zip, &c.City, &c.Country,
		&c.Email, &c.Phone, &c.TaxID, &c.VatID, &c.PaymentTermDays, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Customer{}, ErrNotFound
	}
	if err != nil {
		return Customer{}, err
	}
	return c, nil
}

// A malformed ID would fail the uuid cast and surface as a 500 instead of a 404.
func validID(id string) bool {
	_, err := uuid.Parse(id)
	return err == nil
}

func (r *PostgresRepository) Create(c Customer) (Customer, error) {
	_, err := r.pool.Exec(context.Background(), `
		INSERT INTO customers (id, tenant_id, created_by, name, street, zip, city, country,
			email, phone, tax_id, vat_id, payment_term_days, created_at)
		VALUES ($1, $2, NULLIF($3, '')::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		c.ID, c.TenantID, c.CreatedBy, c.Name, c.Street, c.Zip, c.City, c.Country,
		c.Email, c.Phone, c.TaxID, c.VatID, c.PaymentTermDays, c.CreatedAt)
	if err != nil {
		return Customer{}, err
	}
	return c, nil
}

func (r *PostgresRepository) GetByID(id, tenantID string) (Customer, error) {
	if !validID(id) {
		return Customer{}, ErrNotFound
	}
	return scanCustomer(r.pool.QueryRow(context.Background(),
		`SELECT `+customerColumns+` FROM customers WHERE id = $1 AND tenant_id = $2`, id, tenantID))
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// List expects Page and PageSize to be at least 1; the service applies the defaults.
func (r *PostgresRepository) List(tenantID string, query ListQuery) ([]Customer, int, error) {
	ctx := context.Background()
	const where = ` FROM customers WHERE tenant_id = $1 AND name ILIKE $2`
	pattern := "%" + likeEscaper.Replace(query.Search) + "%"

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*)`+where, tenantID, pattern).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.pool.Query(ctx,
		`SELECT `+customerColumns+where+` ORDER BY name, id LIMIT $3 OFFSET $4`,
		tenantID, pattern, query.PageSize, (query.Page-1)*query.PageSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	customers := []Customer{}
	for rows.Next() {
		c, err := scanCustomer(rows)
		if err != nil {
			return nil, 0, err
		}
		customers = append(customers, c)
	}
	return customers, total, rows.Err()
}

func (r *PostgresRepository) Update(c Customer) (Customer, error) {
	if !validID(c.ID) {
		return Customer{}, ErrNotFound
	}
	return scanCustomer(r.pool.QueryRow(context.Background(), `
		UPDATE customers SET name = $3, street = $4, zip = $5, city = $6, country = $7,
			email = $8, phone = $9, tax_id = $10, vat_id = $11, payment_term_days = $12
		WHERE id = $1 AND tenant_id = $2
		RETURNING `+customerColumns,
		c.ID, c.TenantID, c.Name, c.Street, c.Zip, c.City, c.Country,
		c.Email, c.Phone, c.TaxID, c.VatID, c.PaymentTermDays))
}

func (r *PostgresRepository) Delete(id, tenantID string) error {
	if !validID(id) {
		return ErrNotFound
	}
	tag, err := r.pool.Exec(context.Background(),
		`DELETE FROM customers WHERE id = $1 AND tenant_id = $2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
