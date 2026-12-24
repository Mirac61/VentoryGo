package invoice

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubCustomers map[string]Contact

func (s stubCustomers) Contact(id, tenantID string) (Contact, error) {
	c, ok := s[tenantID+"/"+id]
	if !ok {
		return Contact{}, ErrNotFound
	}
	return c, nil
}

func TestCreate_CopiesCustomerIntoRecipient(t *testing.T) {
	s := newTestService()
	want := Contact{Name: "Kunde AG", City: "Ulm"}
	s.UseCustomers(stubCustomers{testTenant + "/c1": want})
	draft := draftInvoice()
	draft.CustomerID = "c1"

	created, err := s.Create(draft, testTenant)

	require.NoError(t, err)
	assert.Equal(t, want, created.Recipient)
	assert.Empty(t, created.CustomerID)
}

func TestCreate_UnknownCustomerCreatesNothing(t *testing.T) {
	s := newTestService()
	s.UseCustomers(stubCustomers{})
	draft := draftInvoice()
	draft.CustomerID = "missing"

	_, err := s.Create(draft, testTenant)

	assert.ErrorIs(t, err, ErrNotFound)
	all, err := s.GetAll(testTenant)
	require.NoError(t, err)
	assert.Empty(t, all)
}

func TestUpdate_CustomerIDReplacesRecipient(t *testing.T) {
	s := newTestService()
	want := Contact{Name: "Kunde AG"}
	s.UseCustomers(stubCustomers{testTenant + "/c1": want})
	draft := seedDraftInvoice(t, s)

	patched, err := s.PartialUpdate(draft.ID, InvoicePatch{CustomerID: new("c1")}, testTenant)
	require.NoError(t, err)
	assert.Equal(t, want, patched.Recipient)

	replacement := draftInvoice()
	replacement.CustomerID = "c1"
	replaced, err := s.Update(draft.ID, replacement, testTenant)
	require.NoError(t, err)
	assert.Equal(t, want, replaced.Recipient)

	_, err = s.PartialUpdate(draft.ID, InvoicePatch{CustomerID: new("missing")}, testTenant)
	assert.ErrorIs(t, err, ErrNotFound)
}
