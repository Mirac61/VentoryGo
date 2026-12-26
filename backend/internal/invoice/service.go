package invoice

import (
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Mirac61/VentoryGo/backend/internal/httperror"
	"github.com/google/uuid"
)

type invoiceRepository interface {
	Create(invoice Invoice, tenantID string) (Invoice, error)
	GetByID(id string, tenantID string) (Invoice, error)
	GetAll(tenantID string) ([]Invoice, error)
	Delete(id string, tenantID string) error
	Update(id string, fn UpdateFunc, tenantID string) (Invoice, error)
	GetTenantProfile(tenantID string) (Issuer, error)
	UpdateTenantProfile(tenantID string, profile Issuer) error
}

// CustomerLookup lives here because the customer package imports this one.
type CustomerLookup interface {
	Contact(id, tenantID string) (Contact, error)
}

type Service struct {
	repo      invoiceRepository
	customers CustomerLookup

	now func() time.Time
}

func NewService(repo invoiceRepository) *Service {
	return &Service{repo: repo, now: time.Now}
}

func (s *Service) UseCustomers(customers CustomerLookup) {
	s.customers = customers
}

func (s *Service) customerContact(id, tenantID string) (Contact, error) {
	if s.customers == nil {
		return Contact{}, errors.New("customer lookup not configured")
	}
	return s.customers.Contact(id, tenantID)
}

func (s *Service) GetTenantProfile(tenantID string) (Issuer, error) {
	return s.repo.GetTenantProfile(tenantID)
}

func (s *Service) UpdateTenantProfile(tenantID string, profile Issuer) (Issuer, error) {
	if err := s.repo.UpdateTenantProfile(tenantID, profile); err != nil {
		return Issuer{}, err
	}
	return profile, nil
}

// useProfile replaces an inherited sender with the current tenant profile.
// Drafts call it on every read so profile edits still reach them.
func (s *Service) useProfile(invoice *Invoice) error {
	if invoice.Status != StatusDraft || !invoice.SenderFromProfile {
		return nil
	}
	profile, err := s.repo.GetTenantProfile(invoice.TenantID)
	if err != nil {
		return err
	}
	invoice.Sender = profile
	return nil
}

func prepareItems(items []LineItem) error {
	for i := range items {
		if items[i].ID == "" {
			items[i].ID = uuid.NewString()
		}
		items[i].Position = i + 1
		total, err := items[i].Quantity.TotalAtPrice(items[i].UnitPrice)
		if err != nil {
			return err
		}
		items[i].Total = total
	}
	return nil
}

func addMoney(a, b Money) (Money, error) {
	if b > 0 && a > math.MaxInt64-b {
		return 0, ErrInvalidInput
	}
	if b < 0 && a < math.MinInt64-b {
		return 0, ErrInvalidInput
	}
	return a + b, nil
}

func calculateTotals(items []LineItem) (breakdown []VATBreakdownEntry, net, vat, gross Money, err error) {
	if err = prepareItems(items); err != nil {
		return nil, 0, 0, 0, err
	}
	grouped := make(map[int]Money)
	for _, item := range items {
		grouped[item.VatRate], err = addMoney(grouped[item.VatRate], item.Total)
		if err != nil {
			return nil, 0, 0, 0, err
		}
	}
	rates := make([]int, 0, len(grouped))
	for rate := range grouped {
		rates = append(rates, rate)
	}
	sort.Ints(rates)
	for _, rate := range rates {
		netAmount := grouped[rate]
		vatAmount := RoundedVAT(netAmount, int64(rate))

		breakdown = append(breakdown, VATBreakdownEntry{
			VatRate:   rate,
			NetAmount: netAmount,
			VatAmount: vatAmount,
		})
		net, err = addMoney(net, netAmount)
		if err != nil {
			return nil, 0, 0, 0, err
		}
		vat, err = addMoney(vat, vatAmount)
		if err != nil {
			return nil, 0, 0, 0, err
		}
	}
	gross, err = addMoney(net, vat)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	return
}

func validateInvoiceData(items []LineItem) error {
	if len(items) == 0 {
		return ErrInvalidInput
	}
	for _, item := range items {
		if item.Description == "" || item.Quantity <= 0 || item.UnitPrice < 0 || item.VatRate < 0 {
			return ErrInvalidInput
		}
	}
	return nil
}

func validateVatExempt(invoice Invoice) error {
	if !invoice.VatExempt {
		return nil
	}
	for _, item := range invoice.Items {
		if item.VatRate != 0 {
			return ErrInvalidInput
		}
	}
	return nil
}

func missingContactFields(prefix string, contact Contact) []string {
	required := []struct{ name, value string }{
		{"Name", contact.Name},
		{"Street", contact.Street},
		{"Zip", contact.Zip},
		{"City", contact.City},
		{"Country", contact.Country},
	}
	var missing []string
	for _, field := range required {
		if strings.TrimSpace(field.value) == "" {
			missing = append(missing, prefix+field.name)
		}
	}
	return missing
}

func validateForIssue(invoice Invoice) error {
	missing := missingContactFields("sender", invoice.Sender.Contact)
	missing = append(missing, missingContactFields("recipient", invoice.Recipient)...)

	if invoice.ServiceDate.IsZero() {
		missing = append(missing, "serviceDate")
	}

	if invoice.Currency == "" {
		missing = append(missing, "currency")
	}

	if invoice.Sender.IBAN == "" {
		missing = append(missing, "senderIban")
	}

	if invoice.Sender.VatID == "" && invoice.Sender.TaxNumber == "" {
		missing = append(missing, "senderVatId or senderTaxNumber")
	}

	if len(missing) > 0 {
		fields := make(map[string]string, len(missing))
		for _, name := range missing {
			fields[name] = "required"
		}
		return httperror.WithFields(ErrIncomplete, fields)
	}
	return nil
}

func (s *Service) Create(invoice Invoice, tenantID string) (Invoice, error) {
	if err := validateInvoiceData(invoice.Items); err != nil {
		return Invoice{}, err
	}
	if err := validateVatExempt(invoice); err != nil {
		return Invoice{}, err
	}
	if invoice.Currency == "" {
		invoice.Currency = "EUR"
	}
	if invoice.CustomerID != "" {
		recipient, err := s.customerContact(invoice.CustomerID, tenantID)
		if err != nil {
			return Invoice{}, err
		}
		invoice.Recipient = recipient
		invoice.CustomerID = ""
	}
	if invoice.Sender.isEmpty() {
		profile, err := s.repo.GetTenantProfile(tenantID)
		if err != nil {
			return Invoice{}, err
		}
		invoice.Sender = profile
		invoice.SenderFromProfile = true
	}

	invoice.ID = uuid.NewString()
	// Postgres TIMESTAMPTZ stores microsecond precision, so truncate here to
	// keep the in-memory value equal to what a later read from the DB returns.
	invoice.CreatedAt = s.now().Truncate(time.Microsecond)
	invoice.Status = StatusDraft
	invoice.InvoiceNumber = nil

	for i := range invoice.Items {
		invoice.Items[i].ID = uuid.NewString()
	}
	totals, net, vat, gross, err := calculateTotals(invoice.Items)
	if err != nil {
		return Invoice{}, err
	}
	invoice.VatBreakdown, invoice.NetTotal, invoice.VATAmount, invoice.GrossTotal = totals, net, vat, gross
	if invoice.VatExempt {
		invoice.VatBreakdown = []VATBreakdownEntry{}
	}
	invoice.LegalNotices = LegalNotices(invoice)

	return s.repo.Create(invoice, tenantID)
}

func fillBreakdown(inv *Invoice) error {
	var err error
	inv.VatBreakdown, inv.NetTotal, inv.VATAmount, inv.GrossTotal, err = calculateTotals(inv.Items)
	if err != nil {
		return err
	}
	if inv.VatExempt {
		inv.VatBreakdown = []VATBreakdownEntry{}
	}
	return nil
}

func (s *Service) GetByID(id string, tenantID string) (Invoice, error) {
	invoice, err := s.repo.GetByID(id, tenantID)
	if err != nil {
		return Invoice{}, err
	}
	if err := s.useProfile(&invoice); err != nil {
		return Invoice{}, err
	}
	if err := fillBreakdown(&invoice); err != nil {
		return Invoice{}, err
	}
	invoice.LegalNotices = LegalNotices(invoice)
	return invoice, nil
}

func (s *Service) GetAll(tenantID string) ([]Invoice, error) {
	invoices, err := s.repo.GetAll(tenantID)
	if err != nil {
		return nil, err
	}
	for i := range invoices {
		if err := s.useProfile(&invoices[i]); err != nil {
			return nil, err
		}
		if err := fillBreakdown(&invoices[i]); err != nil {
			return nil, err
		}
		invoices[i].LegalNotices = LegalNotices(invoices[i])
	}
	return invoices, nil
}

func (s *Service) Delete(id string, tenantID string) error {
	invoice, err := s.repo.GetByID(id, tenantID)
	if err != nil {
		return err
	}
	if invoice.Status != StatusDraft {
		return ErrNotDeletable
	}
	return s.repo.Delete(id, tenantID)
}

func (s *Service) Update(id string, replacement Invoice, tenantID string) (Invoice, error) {
	if replacement.CustomerID != "" {
		recipient, err := s.customerContact(replacement.CustomerID, tenantID)
		if err != nil {
			return Invoice{}, err
		}
		replacement.Recipient = recipient
	}
	mutate := func(invoice Invoice, _ NumberingLoader, loadProfile ProfileLoader) (Invoice, error) {
		if invoice.Status != StatusDraft {
			return Invoice{}, ErrNotUpdatable
		}

		replacement.ID = invoice.ID
		replacement.CustomerID = ""
		replacement.InvoiceNumber = invoice.InvoiceNumber
		replacement.Status = invoice.Status
		replacement.CreatedAt = invoice.CreatedAt
		replacement.IssuedAt = invoice.IssuedAt
		replacement.TenantID = invoice.TenantID
		replacement.CreatedBy = invoice.CreatedBy
		replacement.SenderFromProfile = replacement.Sender.isEmpty()
		if replacement.SenderFromProfile {
			profile, err := loadProfile()
			if err != nil {
				return Invoice{}, err
			}
			replacement.Sender = profile
		}

		if replacement.Currency == "" {
			replacement.Currency = invoice.Currency
		}

		if err := validateInvoiceData(replacement.Items); err != nil {
			return Invoice{}, err
		}
		if err := validateVatExempt(replacement); err != nil {
			return Invoice{}, err
		}
		totals, net, vat, gross, err := calculateTotals(replacement.Items)
		if err != nil {
			return Invoice{}, err
		}
		replacement.VatBreakdown, replacement.NetTotal, replacement.VATAmount, replacement.GrossTotal = totals, net, vat, gross
		if replacement.VatExempt {
			replacement.VatBreakdown = []VATBreakdownEntry{}
		}
		replacement.LegalNotices = LegalNotices(replacement)
		return replacement, nil
	}
	return s.repo.Update(id, mutate, tenantID)
}

func (s *Service) PartialUpdate(id string, patch InvoicePatch, tenantID string) (Invoice, error) {
	if patch.CustomerID != nil && *patch.CustomerID != "" {
		recipient, err := s.customerContact(*patch.CustomerID, tenantID)
		if err != nil {
			return Invoice{}, err
		}
		patch.Recipient = &recipient
	}
	mutate := func(invoice Invoice, _ NumberingLoader, _ ProfileLoader) (Invoice, error) {
		if invoice.Status != StatusDraft {
			return Invoice{}, ErrNotUpdatable
		}

		if patch.Items != nil {
			invoice.Items = *patch.Items
		}
		if patch.Notes != nil {
			invoice.Notes = *patch.Notes
		}
		if patch.PaymentDueAt != nil {
			invoice.PaymentDueAt = *patch.PaymentDueAt
		}
		if patch.Recipient != nil {
			invoice.Recipient = *patch.Recipient
		}
		if patch.VatExempt != nil {
			invoice.VatExempt = *patch.VatExempt
		}

		if patch.Title != nil {
			invoice.Title = *patch.Title
		}
		if patch.ServiceDate != nil {
			invoice.ServiceDate = *patch.ServiceDate
		}
		if patch.Currency != nil && *patch.Currency != "" {
			invoice.Currency = *patch.Currency
		}
		if patch.Sender != nil {
			sender := *patch.Sender

			sender.Logo = invoice.Sender.Logo
			sender.AccentColor = invoice.Sender.AccentColor
			invoice.Sender = sender
			invoice.SenderFromProfile = false
		}

		if err := validateInvoiceData(invoice.Items); err != nil {
			return Invoice{}, err
		}
		if err := validateVatExempt(invoice); err != nil {
			return Invoice{}, err
		}
		totals, net, vat, gross, err := calculateTotals(invoice.Items)
		if err != nil {
			return Invoice{}, err
		}
		invoice.VatBreakdown, invoice.NetTotal, invoice.VATAmount, invoice.GrossTotal = totals, net, vat, gross
		if invoice.VatExempt {
			invoice.VatBreakdown = []VATBreakdownEntry{}
		}
		invoice.LegalNotices = LegalNotices(invoice)
		return invoice, nil
	}
	updated, err := s.repo.Update(id, mutate, tenantID)
	if err != nil {
		return Invoice{}, err
	}
	if err := s.useProfile(&updated); err != nil {
		return Invoice{}, err
	}
	return updated, nil
}

func (s *Service) Issue(id string, tenantID string) (Invoice, error) {
	return s.repo.Update(id, func(invoice Invoice, loadNumbering NumberingLoader, loadProfile ProfileLoader) (Invoice, error) {
		if invoice.Status != StatusDraft {
			return Invoice{}, ErrInvalidTransition
		}
		if invoice.SenderFromProfile {
			profile, err := loadProfile()
			if err != nil {
				return Invoice{}, err
			}
			invoice.Sender = profile
		}
		invoice.SenderFromProfile = false
		if err := validateForIssue(invoice); err != nil {
			return Invoice{}, err
		}

		numbering, nextCounter, err := loadNumbering()
		if err != nil {
			return Invoice{}, err
		}
		// Nummer und issuedAt kommen aus demselben Zeitpunkt, sonst kann das
		// Jahr in der Nummer am Silvesterabend vom Jahr in issuedAt abweichen.
		now := s.now().In(numbering.Location).Truncate(time.Microsecond)
		counter, err := nextCounter(now)
		if err != nil {
			return Invoice{}, err
		}
		number := numbering.Format(now.Year(), counter)

		invoice.Status = StatusIssued
		invoice.IssuedAt = now
		invoice.InvoiceNumber = &number
		invoice.LegalNotices = LegalNotices(invoice)
		return invoice, nil
	}, tenantID)
}
