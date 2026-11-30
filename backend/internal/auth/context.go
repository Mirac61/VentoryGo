package auth

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type contextKey string

const (
	userIDKey   contextKey = "user_id"
	tenantIDKey contextKey = "tenant_id"
	roleKey     contextKey = "role"
)

// UserID returns the user stored by RequireAuth.
func UserID(c *gin.Context) (uuid.UUID, bool) {
	value, ok := c.Get(string(userIDKey))
	if !ok {
		return uuid.Nil, false
	}
	id, ok := value.(uuid.UUID)
	return id, ok
}

// TenantID returns the active tenant stored by RequireAuth.
func TenantID(c *gin.Context) (string, bool) {
	value, ok := c.Get(string(tenantIDKey))
	if !ok {
		return "", false
	}
	id, ok := value.(string)
	return id, ok && id != ""
}

// RoleFrom returns the user's role in the active tenant stored by RequireAuth.
func RoleFrom(c *gin.Context) (Role, bool) {
	value, ok := c.Get(string(roleKey))
	if !ok {
		return "", false
	}
	role, ok := value.(Role)
	return role, ok
}
