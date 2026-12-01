package invoice

import (
	"sync"
	"time"
)

type counterKey struct {
	tenantID string
	year     int
}

type Repository struct {
	invoices  map[string]Invoice
	numbering map[string]Numbering
	profiles  map[string]Issuer
	counters  map[counterKey]int
	mu        sync.RWMutex
	counterMu sync.Mutex
}

func NewRepository() *Repository {
	return &Repository{
		invoices:  make(map[string]Invoice),
		numbering: make(map[string]Numbering),
		profiles:  make(map[string]Issuer),
		counters:  make(map[counterKey]int),
	}
}

func (r *Repository) GetTenantProfile(tenantID string) (Issuer, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.profiles[tenantID], nil
}

func (r *Repository) UpdateTenantProfile(tenantID string, profile Issuer) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.profiles[tenantID] = profile
	return nil
}

func (r *Repository) SetNumbering(tenantID string, numbering Numbering) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.numbering[tenantID] = numbering
}

func cloneInvoice(invoice Invoice) Invoice {
	invoice.Items = append([]LineItem(nil), invoice.Items...)
	return invoice
}

func (r *Repository) nextCounter(tenantID string, now time.Time) (int, error) {
	r.counterMu.Lock()
	defer r.counterMu.Unlock()

	key := counterKey{tenantID: tenantID, year: now.Year()}
	r.counters[key]++
	return r.counters[key], nil
}

// Ein leerer Mandant wird abgewiesen: tenant_id ist in Postgres NOT NULL mit
// Foreign Key, das In-Memory-Repo waere sonst nachsichtiger als die Datenbank,
// die es in Tests vertritt.
func (r *Repository) Create(invoice Invoice, tenantID string) (Invoice, error) {
	if tenantID == "" {
		return Invoice{}, ErrMissingTenant
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	invoice.TenantID = tenantID
	stored := cloneInvoice(invoice)
	r.invoices[stored.ID] = stored
	return cloneInvoice(stored), nil
}

// Fremder Mandant liefert ErrNotFound wie eine unbekannte ID: sonst waere an der
// Antwort ablesbar, dass die Rechnung existiert.
func (r *Repository) GetByID(id string, tenantID string) (Invoice, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	invoice, ok := r.invoices[id]
	if !ok || invoice.TenantID != tenantID {
		return Invoice{}, ErrNotFound
	}
	return cloneInvoice(invoice), nil
}

func (r *Repository) GetAll(tenantID string) ([]Invoice, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]Invoice, 0, len(r.invoices))
	for _, invoice := range r.invoices {
		if invoice.TenantID != tenantID {
			continue
		}
		result = append(result, cloneInvoice(invoice))
	}
	return result, nil
}

func (r *Repository) Delete(id string, tenantID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if invoice, ok := r.invoices[id]; !ok || invoice.TenantID != tenantID {
		return ErrNotFound
	}
	delete(r.invoices, id)
	return nil
}

// NumberingLoader resolves numbering and the counter inside the repository
// transaction. Update callbacks that never issue an invoice must not call it,
// so Postgres can keep the tenants query out of plain updates.
type NumberingLoader func() (Numbering, func(now time.Time) (int, error), error)

// ProfileLoader reads the tenant profile inside the repository transaction, so
// an invoice issued from an inherited sender uses the profile at issue time.
type ProfileLoader func() (Issuer, error)

// UpdateFunc mutates an invoice. It runs inside the repository transaction so
// that read, modify and write happen atomically.
type UpdateFunc func(existing Invoice, loadNumbering NumberingLoader, loadProfile ProfileLoader) (Invoice, error)

func (r *Repository) Update(id string, fn UpdateFunc, tenantID string) (Invoice, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	existing, ok := r.invoices[id]
	if !ok || existing.TenantID != tenantID {
		return Invoice{}, ErrNotFound
	}

	loadNumbering := func() (Numbering, func(now time.Time) (int, error), error) {
		numbering, found := r.numbering[existing.TenantID]
		if !found {
			numbering = DefaultNumbering()
		}
		return numbering, func(now time.Time) (int, error) {
			return r.nextCounter(existing.TenantID, now)
		}, nil
	}

	loadProfile := func() (Issuer, error) {
		return r.profiles[existing.TenantID], nil
	}

	updated, err := fn(cloneInvoice(existing), loadNumbering, loadProfile)
	if err != nil {
		return Invoice{}, err
	}
	updated.ID = existing.ID
	updated.TenantID = existing.TenantID
	updated.CreatedBy = existing.CreatedBy

	stored := cloneInvoice(updated)
	r.invoices[id] = stored
	return cloneInvoice(stored), nil
}
