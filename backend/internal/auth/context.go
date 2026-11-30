package auth

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	userIDKey   = "user_id"
	tenantIDKey = "tenant_id"
	roleKey     = "role"
)

func SetUserID(c *gin.Context, id uuid.UUID) { c.Set(userIDKey, id) }
func SetTenantID(c *gin.Context, id string)  { c.Set(tenantIDKey, id) }
func SetRole(c *gin.Context, role Role)      { c.Set(roleKey, role) }

// UserID returns the user stored by RequireAuth.
func UserID(c *gin.Context) (uuid.UUID, bool) {
	return get[uuid.UUID](c, userIDKey)
}

// TenantID returns the active tenant stored by RequireAuth.
func TenantID(c *gin.Context) (string, bool) {
	return get[string](c, tenantIDKey)
}

// RoleOf returns the user's role in the active tenant stored by RequireAuth.
func RoleOf(c *gin.Context) (Role, bool) {
	return get[Role](c, roleKey)
}

func get[T any](c *gin.Context, key string) (T, bool) {
	value, ok := c.Get(key)
	if !ok {
		var zero T
		return zero, false
	}
	typed, ok := value.(T)
	return typed, ok
}
