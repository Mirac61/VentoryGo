package invoice

import (
	"fmt"
	"net/http"
	"time"

	"github.com/Mirac61/VentoryGo/backend/internal/auth"
	"github.com/Mirac61/VentoryGo/backend/internal/httperror"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

func init() {
	v, ok := binding.Validator.Engine().(*validator.Validate)
	if !ok {
		return
	}
	register := func(tag string, fn validator.Func) {
		if err := v.RegisterValidation(tag, fn); err != nil {
			panic(fmt.Sprintf("invoice: RegisterValidation %q fehlgeschlagen: %v", tag, err))
		}
	}
	register("notzero", func(fl validator.FieldLevel) bool {
		t, ok := fl.Field().Interface().(time.Time)
		if !ok {
			return false
		}
		return !t.IsZero()
	})
	register("iban", func(fl validator.FieldLevel) bool {
		return validateIban(fl.Field().String())
	})
	register("currency", func(fl validator.FieldLevel) bool {
		return validateCurrency(fl.Field().String())
	})
}

func tenantFromContext(c *gin.Context) (string, error) {
	tenantID, ok := auth.TenantID(c)
	if !ok || tenantID == "" {
		return "", ErrMissingTenant
	}
	return tenantID, nil
}

func userFromContext(c *gin.Context) (string, error) {
	userID, ok := auth.UserID(c)
	if !ok || userID == uuid.Nil {
		return "", ErrMissingUser
	}
	return userID.String(), nil
}

// PDFRenderer is injected because pdf imports this package; calling it
// directly from here would be an import cycle.
type PDFRenderer func(Invoice) ([]byte, error)

type Handler struct {
	service   *Service
	renderPDF PDFRenderer
}

func NewHandler(service *Service, renderPDF PDFRenderer) *Handler {
	return &Handler{
		service:   service,
		renderPDF: renderPDF,
	}
}

func (h *Handler) Create(c *gin.Context) {
	tenantID, err := tenantFromContext(c)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	userID, err := userFromContext(c)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	var invoice Invoice
	if !httperror.Bind(c, &invoice) {
		return
	}
	invoice.CreatedBy = userID
	created, err := h.service.Create(invoice, tenantID)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (h *Handler) GetByID(c *gin.Context) {
	tenantID, err := tenantFromContext(c)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	id := c.Param("id")
	invoice, err := h.service.GetByID(id, tenantID)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, invoice)
}

func (h *Handler) GetAll(c *gin.Context) {
	tenantID, err := tenantFromContext(c)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	invoices, err := h.service.GetAll(tenantID)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, invoices)
}

func (h *Handler) Delete(c *gin.Context) {
	tenantID, err := tenantFromContext(c)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	id := c.Param("id")
	err = h.service.Delete(id, tenantID)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) Update(c *gin.Context) {
	tenantID, err := tenantFromContext(c)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	id := c.Param("id")
	var input Invoice

	if !httperror.Bind(c, &input) {
		return
	}
	updated, err := h.service.Update(id, input, tenantID)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *Handler) PartialUpdate(c *gin.Context) {
	tenantID, err := tenantFromContext(c)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	id := c.Param("id")
	var input InvoicePatch

	if !httperror.Bind(c, &input) {
		return
	}
	updated, err := h.service.PartialUpdate(id, input, tenantID)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *Handler) DownloadPDF(c *gin.Context) {
	tenantID, err := tenantFromContext(c)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	if h.renderPDF == nil {
		httperror.WriteError(c, ErrNoPDFRenderer)
		return
	}
	id := c.Param("id")
	inv, err := h.service.GetByID(id, tenantID)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	pdfBytes, err := h.renderPDF(inv)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	filename := id
	if inv.InvoiceNumber != nil {
		filename = *inv.InvoiceNumber
	}
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename+".pdf"))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

func (h *Handler) Issue(c *gin.Context) {
	tenantID, err := tenantFromContext(c)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	id := c.Param("id")
	issued, err := h.service.Issue(id, tenantID)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, issued)
}

func (h *Handler) GetTenantProfile(c *gin.Context) {
	tenantID, err := tenantFromContext(c)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	profile, err := h.service.GetTenantProfile(tenantID)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, profile)
}

func (h *Handler) UpdateTenantProfile(c *gin.Context) {
	tenantID, err := tenantFromContext(c)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	var profile Issuer
	if !httperror.Bind(c, &profile) {
		return
	}
	updated, err := h.service.UpdateTenantProfile(tenantID, profile)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, updated)
}
