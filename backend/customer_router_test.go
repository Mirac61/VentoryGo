package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Mirac61/VentoryGo/backend/internal/auth"
	"github.com/Mirac61/VentoryGo/backend/internal/customer"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memCustomers map[string]customer.Customer

func (m memCustomers) Create(c customer.Customer) (customer.Customer, error) {
	m[c.ID] = c
	return c, nil
}

func (m memCustomers) GetByID(id, tenantID string) (customer.Customer, error) {
	c, ok := m[id]
	if !ok || c.TenantID != tenantID {
		return customer.Customer{}, customer.ErrNotFound
	}
	return c, nil
}

func (m memCustomers) List(tenantID string, _ customer.ListQuery) ([]customer.Customer, int, error) {
	found := []customer.Customer{}
	for _, c := range m {
		if c.TenantID == tenantID {
			found = append(found, c)
		}
	}
	return found, len(found), nil
}

func (m memCustomers) Update(c customer.Customer) (customer.Customer, error) {
	if _, err := m.GetByID(c.ID, c.TenantID); err != nil {
		return customer.Customer{}, err
	}
	m[c.ID] = c
	return c, nil
}

func (m memCustomers) Delete(id, tenantID string) error {
	if _, err := m.GetByID(id, tenantID); err != nil {
		return err
	}
	delete(m, id)
	return nil
}

// customerRouter has token-a and token-b as users, in one tenant or in two.
func customerRouter(sameTenant bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	userA, userB := uuid.New(), uuid.New()
	sessions := tenantSessionStore{users: map[string]uuid.UUID{tokenKey(tokenA): userA, tokenKey(tokenB): userB}}
	tenantA, tenantB := uuid.NewString(), uuid.NewString()
	if sameTenant {
		tenantB = tenantA
	}
	memberships := tenantMembershipStore{tenants: map[uuid.UUID]string{userA: tenantA, userB: tenantB}}
	customers := customer.NewHandler(customer.NewService(memCustomers{}))
	return newRouter(nil, customers, auth.NewHandler(nil, true, nil), sessions, memberships, time.Hour, true)
}

func createCustomer(t *testing.T, r *gin.Engine) string {
	t.Helper()
	rec := asUser(r, tokenA, http.MethodPost, "/api/customers", `{"name": "Kunde AG"}`)
	assert.Equal(t, http.StatusCreated, rec.Code)
	var created customer.Customer
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	return created.ID
}

func TestCustomerRoutesRequireLogin(t *testing.T) {
	r := customerRouter(false)

	for _, route := range [][2]string{
		{"GET", "/api/customers"}, {"POST", "/api/customers"}, {"GET", "/api/customers/x"},
		{"PUT", "/api/customers/x"}, {"DELETE", "/api/customers/x"},
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(route[0], route[1], nil))
		assert.Equal(t, http.StatusUnauthorized, rec.Code, route)
	}
}

func TestForeignCustomerIs404(t *testing.T) {
	r := customerRouter(false)
	path := "/api/customers/" + createCustomer(t, r)

	assert.Equal(t, http.StatusNotFound, asUser(r, tokenB, http.MethodGet, path, "").Code)
	assert.Equal(t, http.StatusNotFound, asUser(r, tokenB, http.MethodPut, path, `{"name": "x"}`).Code)
	assert.Equal(t, http.StatusNotFound, asUser(r, tokenB, http.MethodDelete, path, "").Code)
}

func TestMembersOfOneTenantShareCustomers(t *testing.T) {
	r := customerRouter(true)
	path := "/api/customers/" + createCustomer(t, r)

	assert.Equal(t, http.StatusOK, asUser(r, tokenB, http.MethodGet, path, "").Code)
}

func TestCustomerInputLimits(t *testing.T) {
	r := customerRouter(false)

	for _, query := range []string{"page=-5", "page=0", "page=9223372036854775807", "pageSize=-1"} {
		assert.Equal(t, http.StatusBadRequest, asUser(r, tokenA, http.MethodGet, "/api/customers?"+query, "").Code, query)
	}
	for _, query := range []string{"", "page=2", "pageSize=500"} {
		assert.Equal(t, http.StatusOK, asUser(r, tokenA, http.MethodGet, "/api/customers?"+query, "").Code, query)
	}
	rec := asUser(r, tokenA, http.MethodPost, "/api/customers", `{"name": "x", "paymentTermDays": 3000000000}`)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}
