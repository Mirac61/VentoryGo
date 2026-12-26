package customer

// Repository scopes every method to one tenant. A customer of another tenant
// must behave like a missing one (ErrNotFound).
type Repository interface {
	Create(c Customer) (Customer, error)
	GetByID(id, tenantID string) (Customer, error)
	List(tenantID string, query ListQuery) ([]Customer, int, error)
	Update(c Customer) (Customer, error)
	Delete(id, tenantID string) error
}
