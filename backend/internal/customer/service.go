package customer

import (
	"github.com/Mirac61/VentoryGo/backend/internal/invoice"
	"github.com/google/uuid"
	"strings"
	"time"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(c Customer) (Customer, error) {
	if strings.TrimSpace(c.Name) == "" {
		return Customer{}, ErrInvalidInput
	}
	c.ID = uuid.NewString()
	c.CreatedAt = time.Now().Truncate(time.Microsecond)

	return s.repo.Create(c)
}

func (s *Service) GetByID(id, tenantID string) (Customer, error) {
	return s.repo.GetByID(id, tenantID)
}

// Contact implements invoice.CustomerLookup.
func (s *Service) Contact(id, tenantID string) (invoice.Contact, error) {
	c, err := s.repo.GetByID(id, tenantID)
	return c.Contact, err
}

func (s *Service) Update(c Customer) (Customer, error) {
	if strings.TrimSpace(c.Name) == "" {
		return Customer{}, ErrInvalidInput
	}
	return s.repo.Update(c)
}

func (s *Service) Delete(id, tenantID string) error {
	return s.repo.Delete(id, tenantID)
}

func (s *Service) List(tenantID string, query ListQuery) (ListResult, error) {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PageSize < 1 {
		query.PageSize = 25
	}
	if query.PageSize > 100 {
		query.PageSize = 100
	}
	customers, total, err := s.repo.List(tenantID, query)
	if err != nil {
		return ListResult{}, err
	}
	return ListResult{
		Data:       customers,
		Page:       query.Page,
		PageSize:   query.PageSize,
		TotalCount: total,
	}, nil
}
