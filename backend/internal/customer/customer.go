package customer

import (
	"time"

	"github.com/Mirac61/VentoryGo/backend/internal/invoice"
)

type Customer struct {
	ID string `json:"id"`
	invoice.Contact
	VatID           string    `json:"vatId"`
	PaymentTermDays int       `json:"paymentTermDays" binding:"gte=0"`
	CreatedAt       time.Time `json:"createdAt"`
	TenantID        string    `json:"-"`
	CreatedBy       string    `json:"-"`
}

type ListQuery struct {
	Search   string `form:"search"`
	Page     int    `form:"page"`
	PageSize int    `form:"pageSize"`
}

type ListResult struct {
	Data       []Customer `json:"data"`
	Page       int        `json:"page"`
	PageSize   int        `json:"pageSize"`
	TotalCount int        `json:"totalCount"`
}
