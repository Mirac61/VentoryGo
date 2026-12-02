package invoice

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func profileFixture() Issuer {
	return Issuer{
		Contact: Contact{
			Name: "Profil GmbH", Street: "Profilweg 1", Zip: "70173",
			City: "Stuttgart", Country: "DE", Email: "buchhaltung@example.test",
		},
		VatID: "DE123456789",
		IBAN:  "DE89370400440532013000",
	}
}

func TestCreateWithoutSenderInheritsTenantProfile(t *testing.T) {
	repo := NewRepository()
	profile := profileFixture()
	require.NoError(t, repo.UpdateTenantProfile(testTenant, profile))
	s := NewService(repo)

	invoice := draftInvoice()
	invoice.Sender = Issuer{}

	created, err := s.Create(invoice, testTenant)
	require.NoError(t, err)

	assert.Equal(t, profile, created.Sender)
	assert.True(t, created.SenderFromProfile)
}

func TestCreateWithSenderIgnoresTenantProfile(t *testing.T) {
	repo := NewRepository()
	require.NoError(t, repo.UpdateTenantProfile(testTenant, profileFixture()))
	s := NewService(repo)

	created, err := s.Create(draftInvoice(), testTenant)
	require.NoError(t, err)

	assert.Equal(t, "Sender GmbH", created.Sender.Name)
	assert.False(t, created.SenderFromProfile)
}

func TestDraftFollowsProfileChanges(t *testing.T) {
	repo := NewRepository()
	require.NoError(t, repo.UpdateTenantProfile(testTenant, profileFixture()))
	s := NewService(repo)

	invoice := draftInvoice()
	invoice.Sender = Issuer{}
	created, err := s.Create(invoice, testTenant)
	require.NoError(t, err)

	changed := profileFixture()
	changed.Name = "Neue Firma GmbH"
	require.NoError(t, repo.UpdateTenantProfile(testTenant, changed))

	fetched, err := s.GetByID(created.ID, testTenant)
	require.NoError(t, err)
	assert.Equal(t, "Neue Firma GmbH", fetched.Sender.Name)

	all, err := s.GetAll(testTenant)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, "Neue Firma GmbH", all[0].Sender.Name)
}

func TestIssuedInvoiceKeepsSenderSnapshot(t *testing.T) {
	repo := NewRepository()
	require.NoError(t, repo.UpdateTenantProfile(testTenant, profileFixture()))
	s := NewService(repo)

	invoice := draftInvoice()
	invoice.Sender = Issuer{}
	created, err := s.Create(invoice, testTenant)
	require.NoError(t, err)

	issued, err := s.Issue(created.ID, testTenant)
	require.NoError(t, err)
	require.NotNil(t, issued.InvoiceNumber)

	changed := profileFixture()
	changed.Name = "Neue Firma GmbH"
	changed.IBAN = "GB33BUKB20201555555555"
	require.NoError(t, repo.UpdateTenantProfile(testTenant, changed))

	fetched, err := s.GetByID(created.ID, testTenant)
	require.NoError(t, err)
	assert.Equal(t, "Profil GmbH", fetched.Sender.Name)
	assert.Equal(t, "DE89370400440532013000", fetched.Sender.IBAN)

	stored, err := repo.GetByID(created.ID, testTenant)
	require.NoError(t, err)
	assert.Equal(t, "Profil GmbH", stored.Sender.Name, "the row itself must be frozen, not just the read path")
}

func TestIssueIncompleteProfileFailsWithoutConsumingNumber(t *testing.T) {
	pool := testPool(t)
	repo := NewPostgresRepository(pool)
	s := NewService(repo)
	tenant := seedTenant(t, pool)

	profile := profileFixture()
	profile.IBAN = ""
	require.NoError(t, repo.UpdateTenantProfile(tenant, profile))

	invoice := draftInvoice()
	invoice.Sender = Issuer{}
	created, err := s.Create(invoice, tenant)
	require.NoError(t, err)
	t.Cleanup(func() { _ = repo.Delete(created.ID, tenant) })

	_, err = s.Issue(created.ID, tenant)
	require.ErrorIs(t, err, ErrIncomplete)

	var status string
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT status FROM invoices WHERE id = $1`, created.ID).Scan(&status))
	assert.Equal(t, string(StatusDraft), status)

	var counters int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT count(*) FROM invoice_counters WHERE tenant_id = $1`, tenant).Scan(&counters))
	assert.Zero(t, counters, "a failed issue must not consume a number")
}

func TestUpdateWithoutSenderInheritsTenantProfile(t *testing.T) {
	repo := NewRepository()
	profile := profileFixture()
	require.NoError(t, repo.UpdateTenantProfile(testTenant, profile))
	s := NewService(repo)

	created := seedDraftInvoice(t, s)
	require.False(t, created.SenderFromProfile)

	replacement := created
	replacement.Sender = Issuer{} // PUT that omits the sender inherits the profile

	updated, err := s.Update(created.ID, replacement, testTenant)
	require.NoError(t, err)
	assert.Equal(t, profile, updated.Sender)
	assert.True(t, updated.SenderFromProfile)
}

func TestPartialUpdateSenderStopsInheritingProfile(t *testing.T) {
	repo := NewRepository()
	require.NoError(t, repo.UpdateTenantProfile(testTenant, profileFixture()))
	s := NewService(repo)

	invoice := draftInvoice()
	invoice.Sender = Issuer{}
	created, err := s.Create(invoice, testTenant)
	require.NoError(t, err)
	require.True(t, created.SenderFromProfile)

	patched := Issuer{
		Contact: Contact{Name: "Eigene Firma", Street: "Eigenweg 2", Zip: "10115", City: "Berlin", Country: "DE"},
		VatID:   "DE999999999",
		IBAN:    "DE89370400440532013000",
	}
	updated, err := s.PartialUpdate(created.ID, InvoicePatch{Sender: &patched}, testTenant)
	require.NoError(t, err)
	require.False(t, updated.SenderFromProfile)

	changed := profileFixture()
	changed.Name = "Neue Firma GmbH"
	changed.IBAN = "GB33BUKB20201555555555"
	require.NoError(t, repo.UpdateTenantProfile(testTenant, changed))

	fetched, err := s.GetByID(created.ID, testTenant)
	require.NoError(t, err)
	assert.Equal(t, "Eigene Firma", fetched.Sender.Name, "a patched sender must not fall back to the profile")

	issued, err := s.Issue(created.ID, testTenant)
	require.NoError(t, err)
	assert.Equal(t, "Eigene Firma", issued.Sender.Name)
	assert.Equal(t, "DE89370400440532013000", issued.Sender.IBAN)
}

func TestPartialUpdateRefreshesInheritedSender(t *testing.T) {
	repo := NewRepository()
	require.NoError(t, repo.UpdateTenantProfile(testTenant, profileFixture()))
	s := NewService(repo)

	invoice := draftInvoice()
	invoice.Sender = Issuer{}
	created, err := s.Create(invoice, testTenant)
	require.NoError(t, err)
	require.Equal(t, "Profil GmbH", created.Sender.Name)

	changed := profileFixture()
	changed.Name = "Neue Firma GmbH"
	require.NoError(t, repo.UpdateTenantProfile(testTenant, changed))

	notes := "Aktuell"
	updated, err := s.PartialUpdate(created.ID, InvoicePatch{Notes: &notes}, testTenant)
	require.NoError(t, err)
	assert.Equal(t, "Neue Firma GmbH", updated.Sender.Name, "the PATCH response must reflect the current profile")
}

// profileChangingRepo changes the profile just before the update runs, which is
// the window in which Issue used to capture a stale profile.
type profileChangingRepo struct {
	*Repository
	beforeUpdate func()
}

func (r *profileChangingRepo) Update(id string, fn UpdateFunc, tenantID string) (Invoice, error) {
	if r.beforeUpdate != nil {
		r.beforeUpdate()
		r.beforeUpdate = nil
	}
	return r.Repository.Update(id, fn, tenantID)
}

func TestIssueReadsProfileInsideTheUpdate(t *testing.T) {
	repo := NewRepository()
	require.NoError(t, repo.UpdateTenantProfile(testTenant, profileFixture()))
	s := NewService(repo)

	invoice := draftInvoice()
	invoice.Sender = Issuer{}
	created, err := s.Create(invoice, testTenant)
	require.NoError(t, err)

	changed := profileFixture()
	changed.Name = "Neue Firma GmbH"
	changed.IBAN = "GB33BUKB20201555555555"

	raced := &profileChangingRepo{Repository: repo}
	raced.beforeUpdate = func() {
		require.NoError(t, repo.UpdateTenantProfile(testTenant, changed))
	}
	s.repo = raced

	issued, err := s.Issue(created.ID, testTenant)
	require.NoError(t, err)
	assert.Equal(t, "Neue Firma GmbH", issued.Sender.Name)
	assert.Equal(t, "GB33BUKB20201555555555", issued.Sender.IBAN)
}

func TestTenantProfileHandler(t *testing.T) {
	body := map[string]any{
		"name": "Profil GmbH", "street": "Profilweg 1", "zip": "70173",
		"city": "Stuttgart", "country": "DE", "email": "buchhaltung@example.test",
		"vatId": "DE123456789", "iban": "DE89370400440532013000",
	}

	t.Run("PUT stores and GET reads the profile", func(t *testing.T) {
		r, _ := setupRouter()

		w := doRequest(r, http.MethodPut, "/api/tenant", body)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		w = doRequest(r, http.MethodGet, "/api/tenant", nil)
		require.Equal(t, http.StatusOK, w.Code)
		var profile Issuer
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &profile))
		assert.Equal(t, "Profil GmbH", profile.Name)
		assert.Equal(t, "DE89370400440532013000", profile.IBAN)
	})

	t.Run("malformed IBAN returns 422", func(t *testing.T) {
		r, _ := setupRouter()
		invalid := map[string]any{"name": "Profil GmbH", "iban": "NOT-AN-IBAN"}

		w := doRequest(r, http.MethodPut, "/api/tenant", invalid)

		assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	})

	t.Run("malformed email returns 422", func(t *testing.T) {
		r, _ := setupRouter()
		invalid := map[string]any{"name": "Profil GmbH", "email": "keine-mail"}

		w := doRequest(r, http.MethodPut, "/api/tenant", invalid)

		assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	})
}
