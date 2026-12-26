package invoice

import "time"

type InvoicePatch struct {
	Title        *string     `json:"title" binding:"omitempty,max=200"`
	PaymentDueAt *time.Time  `json:"paymentDueAt" binding:"omitempty,notzero"`
	ServiceDate  *time.Time  `json:"serviceDate" binding:"omitempty,notzero"`
	Currency     *string     `json:"currency" binding:"omitempty,len=3,currency"`
	Sender       *Issuer     `json:"sender"`
	Recipient    *Contact    `json:"recipient"`
	Items        *[]LineItem `json:"items" binding:"omitempty,min=1,dive"`
	Notes        *string     `json:"notes"`
	VatExempt    *bool       `json:"vatExempt"`
	CustomerID   *string     `json:"customerId"`
}

type InvoiceStatus string

const (
	StatusDraft     InvoiceStatus = "draft"
	StatusIssued    InvoiceStatus = "issued"
	StatusPaid      InvoiceStatus = "paid"
	StatusCancelled InvoiceStatus = "cancelled"
)

type Invoice struct {
	ID            string              `json:"id"`
	InvoiceNumber *string             `json:"invoiceNumber"`
	Title         string              `json:"title" binding:"max=200"`
	Status        InvoiceStatus       `json:"status"`
	VatExempt     bool                `json:"vatExempt"`
	CreatedAt     time.Time           `json:"createdAt"`
	IssuedAt      time.Time           `json:"issuedAt"`
	ServiceDate   time.Time           `json:"serviceDate"`
	Currency      string              `json:"currency" binding:"omitempty,len=3,currency"`
	PaymentDueAt  time.Time           `json:"paymentDueAt" binding:"required"`
	Sender        Issuer              `json:"sender"`
	Recipient     Contact             `json:"recipient"`
	Items         []LineItem          `json:"items" binding:"required,min=1,dive"`
	VatBreakdown  []VATBreakdownEntry `json:"vatBreakdown"`
	NetTotal      Money               `json:"netTotal"`
	VATAmount     Money               `json:"vatAmount"`
	GrossTotal    Money               `json:"grossTotal"`
	LegalNotices  []string            `json:"legalNotices"`
	// CustomerID is input only: Create and Update copy the customer into Recipient, so later
	// customer edits or deletions leave the invoice alone.
	CustomerID        string `json:"customerId,omitempty"`
	Notes             string `json:"notes"`
	TenantID          string `json:"-"`
	CreatedBy         string `json:"-"`
	SenderFromProfile bool   `json:"-"`
}

// isEmpty reports whether every sender field is zero, so callers fall back
// to the tenant profile. It cannot distinguish an omitted sender from an
// explicitly empty one.
func (i Issuer) isEmpty() bool {
	return i.Contact == (Contact{}) &&
		i.VatID == "" && i.TaxNumber == "" && i.IBAN == "" && i.BIC == "" &&
		i.BankName == "" && len(i.Logo) == 0 && i.AccentColor == ""
}

type Contact struct {
	Name    string `json:"name"`
	Street  string `json:"street"`
	Zip     string `json:"zip"`
	City    string `json:"city"`
	Country string `json:"country"`
	Email   string `json:"email" binding:"omitempty,email"`
	Phone   string `json:"phone"`
	TaxID   string `json:"taxId"`
}

type Issuer struct {
	Contact
	VatID       string `json:"vatId"`
	TaxNumber   string `json:"taxNumber"`
	IBAN        string `json:"iban" binding:"omitempty,iban"`
	BIC         string `json:"bic"`
	BankName    string `json:"bankName"`
	Logo        []byte `json:"-"`
	AccentColor string `json:"-"`
}

type LineItem struct {
	ID          string   `json:"id"`
	InvoiceID   string   `json:"invoiceId"`
	Position    int      `json:"position"`
	Description string   `json:"description" binding:"required"`
	Quantity    Quantity `json:"quantity" binding:"gt=0"`
	UnitPrice   Money    `json:"unitPrice" binding:"gte=0"`
	Unit        string   `json:"unit"`
	Total       Money    `json:"total"`
	VatRate     int      `json:"vatRate" binding:"gte=0"`
}

type VATBreakdownEntry struct {
	VatRate   int   `json:"vatRate"`
	NetAmount Money `json:"netAmount"`
	VatAmount Money `json:"vatAmount"`
}
