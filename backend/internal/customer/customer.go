package customer

import (
	"time"

	"github.com/Mirac61/VentoryGo/backend/internal/invoice"
)

type Customer struct {
	ID string `json:"id"`
	invoice.Contact
	VatID           string    `json:"vatId"`
	PaymentTermDays *int      `json:"paymentTermDays" binding:"omitempty,gte=0,lte=365"` // nil: not set
	CreatedAt       time.Time `json:"createdAt"`
	TenantID        string    `json:"-"`
	CreatedBy       string    `json:"-"`
}

type ListQuery struct {
	Search   string `form:"search"`
	Page     int    `form:"page,default=1" binding:"gte=1,lte=1000000"`
	PageSize int    `form:"pageSize,default=25" binding:"gte=1"`
}

type ListResult struct {
	Data       []Customer `json:"data"`
	Page       int        `json:"page"`
	PageSize   int        `json:"pageSize"`
	TotalCount int        `json:"totalCount"`
}
