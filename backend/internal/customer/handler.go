package customer

import (
	"net/http"

	"github.com/Mirac61/VentoryGo/backend/internal/auth"
	"github.com/Mirac61/VentoryGo/backend/internal/httperror"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func tenantFromContext(c *gin.Context) (string, bool) {
	tenantID, ok := auth.TenantID(c)
	if !ok || tenantID == "" {
		httperror.WriteError(c, errMissingTenant)
		return "", false
	}
	return tenantID, true
}

func (h *Handler) Create(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		return
	}
	userID, ok := auth.UserID(c)
	if !ok || userID == uuid.Nil {
		httperror.WriteError(c, errMissingUser)
		return
	}
	var req Customer
	if !httperror.Bind(c, &req) {
		return
	}
	req.TenantID = tenantID
	req.CreatedBy = userID.String()
	created, err := h.service.Create(req)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (h *Handler) GetByID(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		return
	}
	found, err := h.service.GetByID(c.Param("id"), tenantID)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, found)
}

func (h *Handler) List(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		return
	}
	var query ListQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		httperror.WriteError(c, ErrInvalidQuery)
		return
	}
	result, err := h.service.List(tenantID, query)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) Update(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		return
	}
	var req Customer
	if !httperror.Bind(c, &req) {
		return
	}
	req.ID = c.Param("id")
	req.TenantID = tenantID
	updated, err := h.service.Update(req)
	if err != nil {
		httperror.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *Handler) Delete(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		return
	}
	if err := h.service.Delete(c.Param("id"), tenantID); err != nil {
		httperror.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
